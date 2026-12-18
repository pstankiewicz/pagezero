package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/ide"
	"pagezero/internal/m6502"
)

// B35-P2: a pattern that is a title, or starts one, ranks above rows that
// only share a word with the category or the middle of a title.
func TestPaletteTitleRanksFirst(t *testing.T) {
	cases := []struct {
		pl         bool
		query, top string
	}{
		{false, "build", "Build"},
		{false, "stop", "Stop"},
		{false, "rebuild", "Rebuild Target"},
		{false, "step", ""},
		{true, "zbuduj", "Zbuduj"},
	}
	for _, c := range cases {
		h := palRig(t, c.pl)
		rows := palRowsOf(h, c.query)
		if len(rows) == 0 {
			t.Errorf("pl=%v >%s: no rows", c.pl, c.query)
			continue
		}
		if c.top != "" && rows[0].title != c.top {
			t.Errorf("pl=%v >%s: first %q, want %q (%v)", c.pl, c.query, rows[0].title, c.top, rowTitles(rows[:min(len(rows), 5)]))
		}
		if c.query == "step" && rows[0].title == "Next Step" {
			t.Errorf(">step first is %q: %v", rows[0].title, rowTitles(rows[:min(len(rows), 5)]))
		}
	}
}

// B35-P3: the text of the disassembly row of the PC is drawn through
// OnSelection (the painter knows the row), in every theme.
func TestDisasmCurrentRowIsLit(t *testing.T) {
	r := newDockRig(t, image.Pt(640, 700))
	s := r.s
	d := s.dbg
	r.frame()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(640, 300))}
	d.metric = unit.Metric{}
	d.measure(gtx, s.th, unit.Sp(12))
	pp := &dockPainter{gtx: gtx, th: s.th, d: d, size: unit.Sp(12)}
	snap := &ide.Snapshot{Disasm: []ide.DisasmRow{{Instr: m6502.Instr{Addr: 0x0801, Text: "NOP", Size: 1}}, {Instr: m6502.Instr{Addr: 0x0802, Text: "INX", Size: 1}, Current: true}}}
	s.layoutDisasm(pp, image.Rect(0, 0, 640, 300), snap)
	if want := image.Rect(0, d.rowH, 640, 2*d.rowH); pp.lit != want {
		t.Errorf("lit %v, want %v", pp.lit, want)
	}
}
