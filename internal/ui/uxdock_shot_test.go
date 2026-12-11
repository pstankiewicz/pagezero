package ui

import (
	"image"
	"os"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// TestUXDockShots renders the debug dock: one panel of each group in a
// wide window, the dock at 600 and 420 px, and the empty states of the
// Breakpoints, Watch and Snapshots panels and of a running program. Themes
// come from PZ_SHOTS_THEMES (default: PageZero Dark, PageZero Light and
// C64), languages from PZ_SHOTS_LANGS (default: English and Polish). It
// runs only with PZ_SHOTS=<dir>. Everything shown is made up by the test.
func TestUXDockShots(t *testing.T) {
	dir := showcaseDir(t)
	themes := []string{"pagezero-dark", "pagezero-light", "c64"}
	if v := os.Getenv("PZ_SHOTS_THEMES"); v != "" {
		themes = strings.Split(v, ",")
	}
	langs := []string{"en", "pl"}
	if v := os.Getenv("PZ_SHOTS_LANGS"); v != "" {
		langs = strings.Split(v, ",")
	}
	for _, th := range themes {
		for _, lang := range langs {
			t.Run(th+"-"+lang, func(t *testing.T) { uxDockShots(t, dir, th, lang) })
		}
	}
}

func uxDockShots(t *testing.T, dir, th, lang string) {
	name := func(v string) string { return th + "-" + lang + "-" + v + ".png" }
	r := newUXBarRig(t, lang)
	if !uxTheme(r.harness, th) {
		t.Skipf("no theme %q", th)
	}
	s := r.s
	s.setGuide(false, false)
	r.settle(3)
	r.startDebugging()
	r.fake.SetRegs(debugger.Registers{A: 0xFF, X: 0x03, Y: 0x00, SP: 0xF6, P: 0x31, Port0: 0x2F, Port1: 0x35, Raster: 250, Cycle: 14, HasRaster: true})
	r.fake.StopAt(0x085E, debugger.ReasonBreakpoint, "src/main.asm", 12)
	// The fake session reports A as changed since the last stop.
	r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
	r.settle(5)
	show := func(tab dockTab) {
		s.dbg.tab = tab
		s.refreshDebug()
		r.settle(6)
	}
	// One panel of each group (the first of each in the dock before step 3).
	for _, p := range []struct {
		tab  dockTab
		name string
	}{
		{tabStack, "cpu-stack"}, {tabDisasm, "cpu-disasm"}, {tabMemory, "memory"}, {tabHeat, "memory-heat"},
		{tabIO, "chips-io"}, {tabProfile, "profiling"}, {tabRewind, "time-rewind"}, {tabPoints, "points"},
		{tabWatch, "cpu-watch-empty"}, {tabSnapshots, "time-snapshots-empty"},
	} {
		show(p.tab)
		r.shot(t, dir, name(p.name))
	}
	for _, w := range []int{600, 420} {
		r.size = image.Pt(w, 640)
		show(tabStack)
		r.shot(t, dir, name("narrow-"+itoa(w)))
		show(tabWatch)
		r.shot(t, dir, name("narrow-watch-"+itoa(w)))
		s.dbg.moreOpen = true // the "more" menu (after step 3 only)
		r.settle(3)
		r.shot(t, dir, name("narrow-more-"+itoa(w)))
		s.dbg.moreOpen = false
	}
	r.size = image.Pt(1280, 800)
	show(tabStack)
	s.disp.Do(ide.CmdContinue)
	r.waitFor("running", func() bool { return !s.dbgStatus.Stopped() })
	r.settle(4)
	r.shot(t, dir, name("running"))
	s.disp.Do(ide.CmdStop)
	r.waitFor("stopped", func() bool { return !s.dbgStatus.Active })
}
