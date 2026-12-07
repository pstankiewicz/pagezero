package debugger

import (
	"context"

	"pagezero/internal/vice/binmon"
)

// ResetStopwatch zeroes VICE's stopwatch ("stopwatch reset") while the
// program is stopped. The current stop is replaced by a copy that carries the
// new count and no delta, and reported again as an EventStopped; the deltas of
// the following stops are measured from it. Needs [Options.Clock].
func (s *Session) ResetStopwatch(ctx context.Context) error {
	clk := s.opt.Clock
	if clk == nil {
		return ErrUnsupported
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	st, err := s.stoppedStop()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	v, err := clk.ResetClock(cctx)
	if err != nil {
		return err
	}
	// The CPU must not have moved while the monitor was asked.
	s.mu.Lock()
	b := s.b
	s.mu.Unlock()
	vals, err := b.c.Registers(cctx, binmon.MemMain)
	if err != nil {
		return err
	}
	regs, err := b.regs.convert(vals)
	if err != nil {
		return err
	}
	if regs != st.Registers {
		return ErrHistoryMoved
	}
	s.mu.Lock()
	if s.state != Stopped || s.last != st {
		s.mu.Unlock()
		return ErrNotStopped
	}
	cp := *st
	cp.Cycles, cp.HasCycles, cp.CyclesSince, cp.HasSince = v, true, 0, false
	s.last = &cp
	s.prevCycles, s.havePrev, s.clockReset = v, true, true
	s.mu.Unlock()
	s.broadcast()
	s.emit(Event{Kind: EventStopped, State: Stopped, Stop: &cp})
	return nil
}
