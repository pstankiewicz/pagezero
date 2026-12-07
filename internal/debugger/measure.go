package debugger

import (
	"context"
	"errors"
	"fmt"
)

// Measuring a function: how many CPU cycles it takes from its first
// instruction through its RTS. The session sets temporary breakpoints at the
// entry and at every RTS in the function's range, runs to them and subtracts
// the stopwatch of the two stops. When the size of the function is unknown (or
// no RTS is found in it) the exit is found by StepOut from the entry stop.
// Interrupts that happen inside the function count: this is elapsed time.

// Limits of a measurement.
const (
	MaxMeasureCalls = 10000
	maxMeasureSpan  = 8192 // bytes of a function scanned for RTS
	maxMeasureExits = 64
)

// Errors of a measurement.
var (
	ErrMeasuring = errors.New("debugger: a measurement is running")
	ErrNoCycles  = errors.New("debugger: no cycle count at the stop")
)

// MeasureSpec says what to measure.
type MeasureSpec struct {
	Entry uint16
	// Size is the length of the function in bytes; 0 when unknown.
	Size int
	// Calls is how many calls to measure; 0 means 1.
	Calls int
}

// MeasureResult is what a measurement found. Samples holds the cycles of each
// call measured; after a cancelled or interrupted run it has the calls that
// finished.
type MeasureResult struct {
	Samples  []uint64
	Min, Max uint64
	Total    uint64
}

// Avg is the mean cycles per call, 0 without samples.
func (r MeasureResult) Avg() float64 {
	if len(r.Samples) == 0 {
		return 0
	}
	return float64(r.Total) / float64(len(r.Samples))
}

func (r *MeasureResult) add(v uint64) {
	if len(r.Samples) == 0 || v < r.Min {
		r.Min = v
	}
	if v > r.Max {
		r.Max = v
	}
	r.Total += v
	r.Samples = append(r.Samples, v)
}

// MeasureFunction measures the calls of the function at spec.Entry. It needs
// a clock (Options.Clock). The program may be running or stopped; if it is
// stopped at the entry that stop counts as the start of the first call. The
// user's breakpoints, watchpoints and logpoints are switched off while it
// runs and back on at the end, and the session's own breakpoints are removed.
// It blocks until the calls are measured, ctx is cancelled (the program is
// then paused) or something else stops the program (an error). The program
// is stopped when it returns.
func (s *Session) MeasureFunction(ctx context.Context, spec MeasureSpec) (MeasureResult, error) {
	var res MeasureResult
	if s.opt.Clock == nil {
		return res, ErrUnsupported
	}
	if spec.Calls == 0 {
		spec.Calls = 1
	}
	if spec.Calls < 0 || spec.Calls > MaxMeasureCalls || spec.Size < 0 {
		return res, fmt.Errorf("debugger: cannot measure %d calls of %d bytes", spec.Calls, spec.Size)
	}
	if !s.measuring.CompareAndSwap(false, true) {
		return res, ErrMeasuring
	}
	defer s.measuring.Store(false)

	if err := s.Pause(ctx); err != nil {
		return res, err
	}
	var temps []int
	var disabled []int
	defer func() {
		// Back to how the user had it, whatever happened.
		bg, cancel := context.WithTimeout(context.Background(), 4*s.opt.CallTimeout)
		defer cancel()
		if s.State() == Running {
			_ = s.Pause(bg)
		}
		for _, id := range temps {
			_ = s.RemovePoint(bg, id)
		}
		for _, id := range disabled {
			_ = s.SetPointEnabled(bg, id, true)
		}
	}()
	for _, p := range s.Points() {
		if p.Enabled {
			if err := s.SetPointEnabled(ctx, p.ID, false); err != nil {
				return res, err
			}
			disabled = append(disabled, p.ID)
		}
	}
	exits, err := s.findExits(ctx, spec)
	if err != nil {
		return res, err
	}
	for _, a := range append([]uint16{spec.Entry}, exits...) {
		p, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: a})
		if err != nil {
			return res, err
		}
		temps = append(temps, p.ID)
	}
	isExit := map[uint16]bool{}
	for _, a := range exits {
		isExit[a] = true
	}

	for i := 0; i < spec.Calls; i++ {
		start, err := s.measureEntry(ctx, spec.Entry, isExit, i == 0)
		if err != nil {
			return res, err
		}
		var end *Stop
		switch {
		case len(exits) == 0:
			end, err = s.measureStep(ctx, s.StepOut)
		default:
			if _, err = s.measureRunTo(ctx, func(st *Stop) bool { return isExit[st.PC] }, nil); err == nil {
				end, err = s.measureStep(ctx, s.StepInto) // the RTS itself
			}
		}
		if err != nil {
			return res, err
		}
		if !start.HasCycles || !end.HasCycles || end.Cycles < start.Cycles {
			return res, fmt.Errorf("%w (%s)", ErrNoCycles, hex4(end.PC))
		}
		res.add(end.Cycles - start.Cycles)
	}
	return res, nil
}

// findExits returns the addresses of the RTS instructions in the function,
// found by decoding it from its entry; none when the size is unknown or no
// RTS is found (the caller then steps out).
func (s *Session) findExits(ctx context.Context, spec MeasureSpec) ([]uint16, error) {
	if spec.Size == 0 || spec.Size > maxMeasureSpan {
		return nil, nil
	}
	n := min(spec.Size, 0x10000-int(spec.Entry))
	v, err := s.ReadMemory(ctx, BankCPU, spec.Entry, n)
	if err != nil {
		return nil, err
	}
	var exits []uint16
	for off := 0; off < len(v.Data); {
		op := v.Data[off]
		if op == 0x60 && off > 0 { // an RTS at the entry itself is measured by stepping
			exits = append(exits, spec.Entry+uint16(off))
		}
		l := s.opt.Decoder.Len(op)
		if l < 1 || l > 3 {
			l = 1
		}
		off += l
	}
	if len(exits) > maxMeasureExits {
		return nil, nil
	}
	if len(v.Data) > 0 && v.Data[0] == 0x60 && len(exits) == 0 {
		return nil, nil // the whole function is one RTS: step out
	}
	return exits, nil
}

// measureEntry brings the program to the entry of the function and returns
// that stop. A stop already there counts when first is set. Returns of a call
// that was under way (stops at an exit) are passed over.
func (s *Session) measureEntry(ctx context.Context, entry uint16, exits map[uint16]bool, first bool) (*Stop, error) {
	if st := s.LastStop(); first && s.State() == Stopped && st != nil && st.PC == entry {
		return st, nil
	}
	return s.measureRunTo(ctx, func(st *Stop) bool { return st.PC == entry }, func(st *Stop) bool { return exits[st.PC] })
}

// measureRunTo continues and waits for the next stop, which must satisfy ok;
// stops that satisfy skip (when set) are continued over.
func (s *Session) measureRunTo(ctx context.Context, ok, skip func(*Stop) bool) (*Stop, error) {
	for {
		st, err := s.measureStep(ctx, s.Continue)
		if err != nil {
			return nil, err
		}
		switch {
		case ok(st):
			return st, nil
		case skip != nil && skip(st):
		default:
			return nil, fmt.Errorf("debugger: the measurement was interrupted by a stop (%v) at %s", st.Reason, hex4(st.PC))
		}
	}
}

// measureStep runs a command that resumes the program and waits for the stop
// that follows it. If ctx ends first the program is paused.
func (s *Session) measureStep(ctx context.Context, cmd func(context.Context) error) (*Stop, error) {
	seq := uint64(0)
	if l := s.LastStop(); l != nil {
		seq = l.Seq
	}
	cctx, cancel := context.WithTimeout(ctx, 4*s.opt.CallTimeout)
	err := cmd(cctx)
	cancel()
	if err != nil {
		return nil, err
	}
	for {
		s.mu.Lock()
		state, last, ch, exitErr := s.state, s.last, s.changed, s.exitErr
		s.mu.Unlock()
		switch {
		case state == Stopped && last != nil && last.Seq > seq:
			return last, nil
		case state == Exited:
			if exitErr == nil {
				exitErr = ErrExited
			}
			return nil, exitErr
		}
		select {
		case <-ch:
		case <-ctx.Done():
			bg, cancel := context.WithTimeout(context.Background(), 4*s.opt.CallTimeout)
			_ = s.Pause(bg)
			cancel()
			return nil, ctx.Err()
		case <-s.done:
			return nil, ErrExited
		}
	}
}
