package debugger

import "testing"

// realOntoCallBreakpoint stops at the breakpoint on the JSR at $080F, then
// steps once around the loop so that a step (not the breakpoint) arrives at
// $080F with X=1.
func realOntoCallBreakpoint(t *testing.T) *realEnv {
	t.Helper()
	e := startReal(t, Options{})
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrCall})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(addrCall, ReasonBreakpoint)
	e.must(e.dbg.StepOver(ctx))
	e.stop(addrAfter, ReasonStep)
	e.must(e.dbg.StepInto(ctx))
	e.stop(addrJump, ReasonStep)
	e.must(e.dbg.StepInto(ctx))
	if st := e.stop(addrCall, ReasonStep); st.Registers.X != 1 {
		t.Fatalf("X=%d", st.Registers.X)
	}
	return e
}

func realHits(e *realEnv, addr uint16) int {
	for _, p := range e.dbg.Points() {
		if len(p.Addrs) > 0 && p.Addrs[0] == addr {
			return p.Hits
		}
	}
	return -1
}

// Continue from a breakpoint a step arrived at runs the loop once
// (R67B-B2): VICE reports the checkpoint again before anything ran.
func TestRealContinueFromAStepOntoABreakpoint(t *testing.T) {
	e := realOntoCallBreakpoint(t)
	e.must(e.dbg.Continue(e.ctx()))
	if st := e.stop(addrCall, ReasonBreakpoint); st.Registers.X != 2 {
		t.Fatalf("X=%d, want 2: the loop did not run", st.Registers.X)
	}
	if h := realHits(e, addrCall); h != 2 {
		t.Fatalf("hits %d, want 2", h)
	}
}

// Step Over a JSR from a breakpoint a step arrived at (R67B-B2).
func TestRealStepOverFromAStepOntoABreakpoint(t *testing.T) {
	e := realOntoCallBreakpoint(t)
	e.must(e.dbg.StepOver(e.ctx()))
	if st := e.stop(addrAfter, ReasonStep); st.Registers.X != 2 {
		t.Fatalf("X=%d", st.Registers.X)
	}
	if h := realHits(e, addrCall); h != 1 {
		t.Fatalf("hits %d, want 1", h)
	}
}

// Step Out from a breakpointed RTS a step arrived at (R67B-B2).
func TestRealStepOutFromAStepOntoABreakpoint(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrCall})
	e.must(err)
	_, err = e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrReturn})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(addrCall, ReasonBreakpoint)
	e.must(e.dbg.StepInto(ctx))
	e.stop(addrSub, ReasonStep)
	e.must(e.dbg.StepInto(ctx))
	e.stop(addrReturn, ReasonStep)
	e.must(e.dbg.StepOut(ctx))
	if st := e.stop(addrAfter, ReasonStep); st.Registers.X != 1 {
		t.Fatalf("X=%d", st.Registers.X)
	}
	if h := realHits(e, addrReturn); h != 0 {
		t.Fatalf("RTS hits %d, want 0", h)
	}
}
