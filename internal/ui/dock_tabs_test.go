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

// newDockRig starts a debug session of a BASIC project stopped on a
// breakpoint, in a window of the size.
func newDockRig(t *testing.T, size image.Point) *debugRig {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         shotBasic,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.size = size
	h.s.plainBasicDock = true
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.fake.StopAt(0x0812, debugger.ReasonBreakpoint, "a.bas", 6)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() && r.s.dbg != nil && r.s.dbg.have })
	r.frame()
	r.frame()
	return r
}

// At a narrow width the panels of a group that do not fit go into the
// "more" menu (there are no scroll arrows); the selected panel is always
// shown; nothing overlaps; the menu lists the hidden panels and selects
// one.
func TestDockPanelRowOverflow(t *testing.T) {
	r := newDockRig(t, image.Pt(420, 800))
	d := r.s.dbg
	r.s.selectTab(tabWatch)
	r.frame()
	r.frame()
	if d.moreRect.Empty() {
		t.Fatal("no more button at 420 px")
	}
	if d.panelRects[tabWatch].Empty() {
		t.Fatal("the selected panel is not shown")
	}
	var shown []image.Rectangle
	hidden := 0
	for _, p := range dockGroups[grpCPU].panels {
		if rc := d.panelRects[p]; !rc.Empty() {
			shown = append(shown, rc)
		} else {
			hidden++
		}
	}
	if hidden == 0 {
		t.Fatal("every CPU panel fits at 420 px")
	}
	shown = append(shown, d.moreRect)
	shown = append(shown, d.actRects...)
	for i, a := range shown {
		if a.Empty() {
			continue
		}
		if a.Max.X > 420 || a.Min.X < 0 {
			t.Errorf("rect %v outside the dock", a)
		}
		for _, b := range shown[i+1:] {
			if !b.Empty() && a.Overlaps(b) {
				t.Errorf("rects overlap: %v %v", a, b)
			}
		}
	}
	// The group row fits too: icons only at worst.
	var groups []image.Rectangle
	for _, g := range d.groupRects {
		if !g.Empty() {
			groups = append(groups, g)
		}
	}
	for i, a := range groups {
		if a.Max.X > 420 {
			t.Errorf("group %v outside the dock", a)
		}
		for _, b := range groups[i+1:] {
			if a.Overlaps(b) {
				t.Errorf("groups overlap: %v %v", a, b)
			}
		}
	}
	// Open the menu; pick the first hidden panel.
	r.s.clickZone(zone{kind: zMore})
	r.frame()
	if !d.moreOpen || d.menuRect.Empty() || len(d.menu) == 0 {
		t.Fatalf("menu not open: %v %v %d", d.moreOpen, d.menuRect, len(d.menu))
	}
	if d.menuRect.Max.X > 420 || d.menuRect.Min.X < 0 {
		t.Errorf("menu %v outside the dock", d.menuRect)
	}
	pick := d.menu[0].tab
	if d.menu[0].act >= 0 {
		t.Fatalf("first menu row is an action: %+v", d.menu[0])
	}
	r.s.clickZone(zone{kind: zMoreItem, arg: 0})
	r.frame()
	if d.tab != pick || d.moreOpen {
		t.Errorf("menu pick: tab %v want %v, open %v", d.tab, pick, d.moreOpen)
	}
	// A click elsewhere closes an open menu without acting.
	r.s.clickZone(zone{kind: zMore})
	before := d.tab
	r.s.clickZone(zone{kind: zGroup, arg: int(grpMemory)})
	if d.moreOpen || d.tab != before {
		t.Errorf("an outside click acted: open %v tab %v", d.moreOpen, d.tab)
	}
	// Wide: everything fits, no more button.
	r.size = image.Pt(2400, 800)
	r.frame()
	r.frame()
	if !d.moreRect.Empty() {
		t.Error("a more button in a wide window")
	}
	for _, p := range dockGroups[panelGroup[d.tab]].panels {
		if r.s.tabAvailable(p) && d.panelRects[p].Empty() {
			t.Errorf("panel %v hidden in a wide window", p)
		}
	}
}

func TestFitStrip(t *testing.T) {
	tabs := []int{50, 60, 70, 80}
	acts := []int{40, 40}
	ts, as := make([]bool, 4), make([]bool, 2)
	if fitStrip(tabs, 1, acts, 20, 2, 10, 1000, ts, as) {
		t.Fatal("more needed in 1000 px")
	}
	for _, v := range append(ts, as...) {
		if !v {
			t.Fatal("something hidden in 1000 px")
		}
	}
	more := fitStrip(tabs, 3, acts, 20, 2, 10, 200, ts, as)
	if !more || !ts[3] {
		t.Fatalf("more %v tabs %v", more, ts)
	}
	used := 20 + 2
	for i, v := range ts {
		if v {
			used += tabs[i] + 2
		}
	}
	for i, v := range as {
		if v {
			used += acts[i] + 10
		}
	}
	if used > 200+10 {
		t.Errorf("shown parts take %d px of 200", used)
	}
	// Too narrow for anything else: the selected tab still shows.
	fitStrip(tabs, 2, acts, 20, 2, 10, 30, ts, as)
	if !ts[2] {
		t.Error("the selected tab is hidden")
	}
}
