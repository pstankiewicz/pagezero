package ide

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/machine"
)

// The cycle stopwatch and the one-click function measurement, as the UI sees
// them. The counting is the debugger's ([debugger.Session.MeasureFunction]);
// this file names the target, runs the measurement in the background, keeps
// its outcome and converts cycles to raster lines and frames.

// Cost is an amount of CPU time in the units a C64 programmer thinks in.
type Cost struct {
	Cycles uint64
	Lines  float64 // raster lines
	Frames float64 // video frames
}

// CostOf converts cycles with the video timing of the machine.
func CostOf(t machine.Timing, cycles uint64) Cost {
	return Cost{Cycles: cycles, Lines: t.ToLines(cycles), Frames: t.ToFrames(cycles)}
}

// StopCost returns the cycles since the previous stop, when the stop has them.
func (s DebugStatus) StopCost() (Cost, bool) {
	if s.Stop == nil || !s.Stop.HasSince {
		return Cost{}, false
	}
	return CostOf(s.Timing, s.Stop.CyclesSince), true
}

// MeasureTarget is what to measure: the function or routine at Entry. Size is
// its length in bytes when known (0: the exit is found by stepping out).
type MeasureTarget struct {
	Name  string
	Entry uint16
	Size  int
}

// MeasureState is the state of the function measurement, part of
// [DebugStatus].
type MeasureState struct {
	Running   bool
	Target    MeasureTarget
	Calls     int // calls asked for
	Done      bool
	Cancelled bool
	Err       string
	Result    debugger.MeasureResult
	// Seq is the stop the measurement ended at; Fresh is set while that is
	// still the current stop, so a status line about it does not go stale.
	Seq   uint64
	Fresh bool
}

// Min, Avg and Max of the result as costs.
func (m MeasureState) Min(t machine.Timing) Cost { return CostOf(t, m.Result.Min) }
func (m MeasureState) Max(t machine.Timing) Cost { return CostOf(t, m.Result.Max) }

// Avg is the mean cost; the cycles are rounded to whole cycles.
func (m MeasureState) Avg(t machine.Timing) Cost {
	a := m.Result.Avg()
	return Cost{Cycles: uint64(a + 0.5), Lines: a / float64(max(t.CyclesPerLine, 1)), Frames: a / float64(max(t.CyclesPerFrame(), 1))}
}

// MeasureCalls is how many calls a measurement takes.
func (d *Debug) MeasureCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return clampCalls(d.measN)
}

// SetMeasureCalls sets how many calls a measurement takes (the setting
// debug.measure_calls); 0 means one.
func (d *Debug) SetMeasureCalls(n int) {
	d.mu.Lock()
	d.measN = n
	d.mu.Unlock()
}

func clampCalls(n int) int {
	if n <= 0 {
		return 1
	}
	return min(n, debugger.MaxMeasureCalls)
}

// ResetStopwatch zeroes VICE's stopwatch; the next stop's delta counts from
// the current stop.
func (d *Debug) ResetStopwatch() {
	d.do(func(ctx context.Context) error {
		err := d.sess.ResetStopwatch(ctx)
		if errors.Is(err, debugger.ErrUnsupported) {
			return errors.New("the emulator was started without its text monitor: no stopwatch")
		}
		return err
	})
}

// Measure measures the target in the background: it runs the program to the
// target's entry and exit for as many calls as the setting says. The outcome
// is in Status().Measure; Pause or CancelMeasure end it early. It does
// nothing while a measurement runs.
func (d *Debug) Measure(t MeasureTarget) {
	d.mu.Lock()
	if d.closed || d.meas.Running {
		d.mu.Unlock()
		return
	}
	calls := clampCalls(d.measN)
	ctx, cancel := context.WithCancel(context.Background())
	d.measCancel = cancel
	d.meas = MeasureState{Running: true, Target: t, Calls: calls}
	d.wg.Add(1)
	d.mu.Unlock()
	d.notify()
	go func() {
		defer d.wg.Done()
		gctx, gcancel := context.WithTimeout(context.Background(), callTimeout)
		d.gate.wait(gctx) // breakpoint changes first (syncgate.go)
		gcancel()
		var res debugger.MeasureResult
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			res, err = d.sess.MeasureFunction(ctx, debugger.MeasureSpec{Entry: t.Entry, Size: t.Size, Calls: calls})
		}()
		cancelled := ctx.Err() != nil
		cancel()
		st := MeasureState{Target: t, Calls: calls, Done: true, Result: res, Cancelled: cancelled}
		if l := d.sess.LastStop(); l != nil {
			st.Seq = l.Seq
		}
		if err != nil && !cancelled {
			st.Err = clip(err.Error())
			if errors.Is(err, debugger.ErrUnsupported) {
				st.Err = "the emulator was started without its text monitor: no stopwatch"
			}
		}
		d.mu.Lock()
		d.meas, d.measCancel = st, nil
		d.gen++ // the panels read the stop again
		d.mu.Unlock()
		d.notify()
	}()
}

// CancelMeasure ends a running measurement; the program stops. It reports
// whether there was one.
func (d *Debug) CancelMeasure() bool {
	d.mu.Lock()
	cancel := d.measCancel
	d.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

// TargetAt names the function or routine that holds addr, for measuring: the
// C function from the debug file, else the nearest label at or before addr
// (its size when the assembler says it).
func TargetAt(info *debuginfo.Info, addr uint16) (MeasureTarget, bool) {
	if info == nil {
		return MeasureTarget{}, false
	}
	if f, ok := info.FunctionAt(addr); ok {
		end := int(f.End)
		if end == 0 {
			end = 0x10000
		}
		return MeasureTarget{Name: f.Name, Entry: f.Start, Size: end - int(f.Start)}, true
	}
	if s, _, ok := info.Symbol(addr); ok {
		return symbolTarget(s), true
	}
	return MeasureTarget{}, false
}

func symbolTarget(s debuginfo.Symbol) MeasureTarget {
	return MeasureTarget{Name: s.Name, Entry: s.Addr, Size: max(s.Size, 0)}
}

// TargetNamed finds the label or function called name.
func TargetNamed(info *debuginfo.Info, name string) (MeasureTarget, bool) {
	if info == nil || name == "" {
		return MeasureTarget{}, false
	}
	s, ok := info.Lookup(name)
	if !ok {
		return MeasureTarget{}, false
	}
	t := symbolTarget(s)
	if f, ok := info.FunctionAt(s.Addr); ok && f.Start == s.Addr {
		if t.Size == 0 {
			t.Size = max(int(f.End)-int(f.Start), 0)
			if f.End == 0 {
				t.Size = 0x10000 - int(f.Start)
			}
		}
	}
	return t, true
}

// TargetAtLine names what a source line belongs to: the function or label
// that holds the code of the line.
func TargetAtLine(info *debuginfo.Info, file string, line int) (MeasureTarget, bool) {
	if info == nil {
		return MeasureTarget{}, false
	}
	for _, r := range info.AddrsOf(file, line) {
		if r.Start < 0x10000 {
			if t, ok := TargetAt(info, uint16(r.Start)); ok {
				return t, true
			}
		}
	}
	return MeasureTarget{}, false
}
