package ui

import (
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/profiler"
)

// clickFirstDockButton presses the first button of the shown dock tab.
func (r *debugRig) clickFirstDockButton() {
	r.t.Helper()
	r.frame()
	r.frame()
	d := r.s.dbg
	if len(d.btnRects) == 0 {
		r.t.Fatal("no dock buttons drawn")
	}
	want := d.btnRects[0]
	for _, z := range d.zones {
		if z.kind == zFunc && z.r.Overlaps(want) && z.act != nil {
			z.act()
			return
		}
	}
	r.t.Fatalf("no zone for the button %v: %v", want, d.zones)
}

func TestCoverageRecordIsOneToggle(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.Prof = &profiler.Profile{Instrs: []profiler.InstrStat{{Addr: 0x0801, Cycles: 9, Count: 3}}}
	r.s.dbg.tab = tabCoverage
	r.clickFirstDockButton()
	r.waitFor("recording", func() bool {
		return r.s.dbgStatus.Coverage.Mode == ide.CoverageRunning && !r.s.dbgStatus.Coverage.Busy
	})
	r.clickFirstDockButton()
	r.waitFor("a result", func() bool { return r.s.dbgStatus.Coverage.Instrs != nil })
	if r.s.dbgStatus.Coverage.Mode != ide.CoverageOff {
		t.Fatal("still recording after the second click")
	}
}

func TestProfileToggleStopsAndStartsCounting(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.Prof = &profiler.Profile{Total: 10, Instrs: []profiler.InstrStat{{Addr: 0x0801, Cycles: 9, Count: 3, Func: 0x0801}}}
	r.s.dbg.tab = tabProfile
	r.waitFor("counting from the start", func() bool {
		return r.s.dbgStatus.Profile.Mode == ide.ProfileCounting && !r.s.dbgStatus.Profile.Busy
	})
	r.clickFirstDockButton() // counting: stops and shows the result
	r.waitFor("stopped", func() bool {
		return r.s.dbgStatus.Profile.Mode == ide.ProfileIdle && !r.s.dbgStatus.Profile.Busy
	})
	r.clickFirstDockButton() // idle: counts again
	r.waitFor("counting", func() bool {
		return r.s.dbgStatus.Profile.Mode == ide.ProfileCounting && !r.s.dbgStatus.Profile.Busy
	})
}

// Toasts float over the editors and never over the debug dock's actions.
func TestToastsStayAboveTheDock(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.notify(notice{kind: toastError, key: "build", text: "Build failed"})
	r.frame()
	r.frame()
	u := &r.s.toasts
	if u.rect.Empty() || u.gridBottom == 0 {
		t.Fatalf("toast rect %v, grid bottom %d", u.rect, u.gridBottom)
	}
	dockTop := r.s.mainOrg.Y + r.size.Y - r.s.mainOrg.Y - 24 - r.s.dbg.dockHeight() - 2
	if u.rect.Max.Y > u.gridBottom || u.rect.Max.Y > dockTop+4 {
		t.Fatalf("toast %v reaches the dock (grid bottom %d, dock top %d)", u.rect, u.gridBottom, dockTop)
	}
}
