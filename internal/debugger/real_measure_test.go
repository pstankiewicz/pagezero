package debugger

import "testing"

// TestRealMeasureFunction measures the routine at $0830, with its size known
// (breakpoints at its RTS) and unknown (step out).
func TestRealMeasureFunction(t *testing.T) {
	addr := freeAddr(t)
	tm, err := NewTextMonitor(addr)
	if err != nil {
		t.Fatal(err)
	}
	e := startReal(t, Options{Clock: tm, History: tm}, "-remotemonitor", "-remotemonitoraddress", "ip4://"+addr)
	e.prg = writePRG(t, cyclePRG)
	ctx := e.ctx()
	// A user breakpoint inside the routine must not get in the way.
	user, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0832})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(0x0832, ReasonBreakpoint)

	res, err := e.dbg.MeasureFunction(ctx, MeasureSpec{Entry: cycSub, Size: 6, Calls: 3})
	e.must(err)
	t.Logf("with RTS breakpoints: %+v avg %v", res, res.Avg())
	if len(res.Samples) != 3 || res.Min != 32 || res.Max != 32 || res.Avg() != 32 {
		t.Fatalf("%+v", res)
	}
	if e.dbg.State() != Stopped {
		t.Fatalf("state %v", e.dbg.State())
	}
	res, err = e.dbg.MeasureFunction(ctx, MeasureSpec{Entry: cycSub})
	e.must(err)
	t.Logf("with step out: %+v", res)
	if len(res.Samples) != 1 || res.Samples[0] != 32 {
		t.Fatalf("%+v", res)
	}
	// The user's breakpoint is back and works; nothing else is left.
	pts := e.dbg.Points()
	if len(pts) != 1 || pts[0].ID != user.ID || !pts[0].Enabled {
		t.Fatalf("%+v", pts)
	}
	e.must(e.dbg.Continue(ctx))
	e.stop(0x0832, ReasonBreakpoint)
}
