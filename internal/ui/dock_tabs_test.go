package ui

import (
	"context"
	"image"
	"path/filepath"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// At a narrow width the tabs of the dock do not fit: the strip scrolls, the
// selected tab is brought into view, and the arrows move it.
func TestDockTabStripScrolls(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         shotBasic,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.size = image.Pt(700, 800)
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.fake.StopAt(0x0812, debugger.ReasonBreakpoint, "a.bas", 6)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() })
	r.frame()
	r.frame()
	d := r.s.dbg
	d.tab = tabStack
	r.frame()
	if d.tabScroll != 0 {
		t.Fatalf("the first tab is selected but the strip is scrolled by %d", d.tabScroll)
	}
	d.tab = tabCoverage // the last tab
	r.frame()
	r.frame()
	if d.tabScroll <= 0 {
		t.Fatalf("the last tab is selected but the strip is not scrolled (%d)", d.tabScroll)
	}
	slots, end := r.s.tabSlots(8)
	last := slots[len(slots)-1]
	if last.tab != tabCoverage || last.x+last.w-d.tabScroll > 700 || end <= 700 {
		t.Errorf("the last tab is not in view: slot %+v scroll %d end %d", last, d.tabScroll, end)
	}
	// the left arrow scrolls back
	before := d.tabScroll
	for _, z := range d.zones {
		if z.r.Min.X == 0 && z.r.Min.Y == 0 && z.r.Dx() == 2*d.cw {
			z.act()
		}
	}
	if d.tabScroll >= before {
		t.Errorf("the left arrow did not scroll back: %d -> %d", before, d.tabScroll)
	}
	// wide again: no scroll
	h.size = image.Pt(2400, 800)
	r.frame()
	r.frame()
	if d.tabScroll != 0 {
		t.Errorf("wide window: scroll %d", d.tabScroll)
	}
}
