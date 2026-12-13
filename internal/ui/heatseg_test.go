package ui

import (
	"sort"
	"testing"

	"pagezero/internal/heat"
)

// The heat map picks its layer from a segmented control, one part per layer,
// and has no registers column.
func TestHeatMapLayerSegmentsAndNoRegistersColumn(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabHeat)
	r.frame()
	r.frame()
	d := r.s.dbg
	if r.s.regsFit(10000 * d.cw) {
		t.Fatal("the heat map shows the registers column")
	}
	var seg []zone
	for _, z := range d.zones {
		if z.kind == zFunc && z.act != nil && z.r.Min.Y >= d.bodyTop() && z.r.Min.Y < d.bodyTop()+d.rowH && z.r.Dy() < 2*d.rowH {
			seg = append(seg, z)
		}
	}
	sort.Slice(seg, func(i, j int) bool { return seg[i].r.Min.X < seg[j].r.Min.X })
	if len(seg) != int(heat.NumModes) {
		t.Fatalf("%d segments, want %d", len(seg), heat.NumModes)
	}
	for _, want := range []heat.Mode{heat.ModeExecs, heat.ModeChanges, heat.ModeAll} {
		seg[want].act()
		if d.hg.heatMode != want {
			t.Fatalf("mode %v after clicking part %d", d.hg.heatMode, want)
		}
	}
	if len(r.s.heatSegLabels()) != int(heat.NumModes) {
		t.Fatal("a label per layer")
	}
}

// A BASIC session opens on the Variables panel and shows no registers
// column (its PC is in the ROM interpreter); the Registers panel stays.
func TestBasicSessionOpensOnVariablesWithoutRegistersColumn(t *testing.T) {
	r := newDebugRig(t)
	r.s.plainBasicDock = false
	r.startDebugging()
	r.stopAt(1)
	if !r.s.dbgStatus.Basic {
		t.Fatal("not a BASIC session")
	}
	if r.s.dbg.tab != tabVars {
		t.Fatalf("tab %v, want the Variables panel", r.s.dbg.tab)
	}
	r.s.dbg.tab = tabStack
	if !r.s.regsFit(10000*r.s.dbg.cw) || !r.s.regsHidden() {
		t.Fatal("the registers column is not hidden for BASIC")
	}
	r.s.toggleRegsColumn() // the strip brings it back for the session
	if r.s.regsHidden() {
		t.Fatal("the column did not come back")
	}
}
