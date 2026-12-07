package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

func TestWordAt(t *testing.T) {
	line := []byte("  jsr .loop_2 ; x")
	for i, want := range map[int]string{
		0: "", 2: "jsr", 5: "jsr", 6: ".loop_2", 8: ".loop_2", 13: ".loop_2", 14: "", 99: "", -1: "",
	} {
		if got := wordAt(line, i); got != want {
			t.Errorf("wordAt(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestStatusBarShowsTheDeltaBetweenStops(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.StopCycles(0xA7D8, 5000, 0)
	r.waitFor("first stop", func() bool { return r.s.dbgStatus.Stopped() && r.s.dbg.have })
	if strings.Contains(r.s.status, "cycles") {
		t.Fatalf("a delta at the first stop: %q", r.s.status)
	}
	r.fake.StopCycles(0xA7DB, 5630, 630)
	r.waitFor("delta in the status bar", func() bool { return strings.Contains(r.s.status, "+630 cycles, 10.0 lines") })
	// The registers pane has the same figures: a frame draws them without
	// reading anything from the emulator.
	r.waitFor("snapshot of the second stop", func() bool {
		return r.s.dbg.have && r.s.dbg.snap.Stop != nil && r.s.dbg.snap.Stop.CyclesSince == 630
	})
	r.frame()
	if c, ok := r.s.dbgStatus.StopCost(); !ok || c.Cycles != 630 || c.Lines != 10 {
		t.Fatalf("%+v %v", c, ok)
	}
}

func TestStopwatchResetCommandAndButton(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.StopCycles(0xA7D8, 5000, 0)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() && r.s.dbg.have })
	r.frame()
	if !r.s.disp.Do(ide.CmdStopwatchReset) {
		t.Fatal("no handler for stopwatch.reset")
	}
	waitFake(t, "ResetStopwatch", func() bool { return r.fake.Count("ResetStopwatch") == 1 })

	// The reset button sits at the right of the row below the cycle count.
	d := r.s.dbg
	var act func()
	for _, z := range d.zones {
		if z.r.Min.Y == d.rowH+2+10*d.rowH && z.r.Min.X > 0 && z.r.Max.X <= 30*d.cw {
			act = z.act
		}
	}
	if act == nil {
		t.Fatalf("no reset button among %d zones", len(d.zones))
	}
	act()
	waitFake(t, "second ResetStopwatch", func() bool { return r.fake.Count("ResetStopwatch") == 2 })
	_ = image.Point{}
}

func TestMeasureCommandsWithoutATargetOrSession(t *testing.T) {
	r := newDebugRig(t)
	// No session.
	r.s.disp.Do(ide.CmdMeasureFunction)
	if r.s.status != r.s.tr.T("status_measure_no_session") {
		t.Fatalf("%q", r.s.status)
	}
	// A BASIC program has no symbols: nothing to measure at the caret.
	r.startDebugging()
	r.stopAt(1)
	r.s.disp.Do(ide.CmdMeasureFunction)
	if r.s.status != r.s.tr.T("status_measure_no_target") {
		t.Fatalf("%q", r.s.status)
	}
	if r.fake.Count("MeasureFunction") != 0 {
		t.Fatal("measured without a target")
	}
}

func TestMeasureShowsItsResult(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.MeasureRes = debugger.MeasureResult{Samples: []uint64{630}, Min: 630, Max: 630, Total: 630}
	r.s.startMeasure(ide.MeasureTarget{Name: "sub", Entry: 0x0830, Size: 6})
	r.waitFor("result in the status bar", func() bool { return strings.Contains(r.s.status, "sub: 630 cycles, 10.0 raster lines") })

	// Several calls: min, average and maximum.
	r.fake.MeasureRes = debugger.MeasureResult{Samples: []uint64{630, 693}, Min: 630, Max: 693, Total: 1323}
	r.s.ctl.Debug().SetMeasureCalls(2)
	r.stopAt(2) // a new stop: the old result no longer applies
	r.s.startMeasure(ide.MeasureTarget{Name: "sub", Entry: 0x0830})
	r.waitFor("statistics", func() bool { return strings.Contains(r.s.status, "min 630 / avg 662 / max 693 cycles") })
	if m := r.s.dbgMessage(); !strings.Contains(m, "avg 662") {
		t.Fatalf("the dock does not show it: %q", m)
	}
	// The next stop moves the status bar on, the dock keeps the last result.
	r.stopAt(3)
	r.waitFor("status without the result", func() bool { return !strings.Contains(r.s.status, "avg 662") })
	if m := r.s.dbgMessage(); !strings.Contains(m, "avg 662") {
		t.Fatalf("the dock forgot the result: %q", m)
	}
}

func TestMeasureCancelledByF6(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.MeasureBlock = make(chan struct{})
	r.s.startMeasure(ide.MeasureTarget{Name: "sub", Entry: 0x0830})
	r.waitFor("measuring", func() bool { return strings.Contains(r.s.status, "Measuring sub") })
	r.s.startMeasure(ide.MeasureTarget{Name: "other", Entry: 0x0840}) // refused
	if !strings.Contains(r.s.status, "already running") {
		t.Fatalf("%q", r.s.status)
	}
	r.s.disp.Do(ide.CmdMeasureCancel)
	r.waitFor("cancelled", func() bool { return strings.Contains(r.s.status, "cancelled") })
	if r.fake.Count("MeasureFunction") != 1 {
		t.Fatalf("%v", r.fake.Calls())
	}
}
