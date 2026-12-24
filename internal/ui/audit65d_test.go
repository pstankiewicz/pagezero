package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/ide"
)

// dockPaint returns a painter for the dock of the rig, w by h pixels.
func dockPaint(r *debugRig, w, h int) (*dockPainter, image.Rectangle) {
	s := r.s
	d := s.dbg
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(w, h))}
	d.metric = unit.Metric{}
	d.measure(gtx, s.th, unit.Sp(12))
	return &dockPainter{gtx: gtx, th: s.th, d: d, size: unit.Sp(12)}, image.Rect(0, 0, w, h)
}

// spyTexts runs draw and returns the texts the painter was given.
func spyTexts(draw func()) []string {
	var seen []string
	textSpy = func(s string) { seen = append(seen, s) }
	defer func() { textSpy = nil }()
	draw()
	return seen
}

// R65D-P1: a long C variable name or BASIC array label goes through a cell
// that ends it with an ellipsis, not through a hard cut to 14 characters or
// an overflow into the next column.
func TestVariableNamesAreCellsWithAnEllipsis(t *testing.T) {
	r := newDockRig(t, image.Pt(800, 600))
	pp, rect := dockPaint(r, 800, 300)
	r.s.dbg.rowN = 10
	long := "buffer_index_total"
	seen := spyTexts(func() {
		r.s.layoutLocals(pp, rect, &ide.Snapshot{Locals: []ide.CVarRow{{Name: long, Addr: 0x0400, Data: []byte{1}}}})
	})
	if !slices.Contains(seen, long) {
		t.Errorf("Locals: the name is cut before it is drawn: %q", seen)
	}
	arr := basicvars.Var{Name: "AB%", Kind: basicvars.Int, Dims: []int{1001, 101}, Count: 101101}
	label := arr.Label()
	if len([]rune(label)) <= 12 {
		t.Fatalf("label %q is not long", label)
	}
	seen = spyTexts(func() { r.s.drawBasicVarRow(pp, 0, &arr) })
	if !slices.Contains(seen, label) {
		t.Errorf("BASIC: the label is not drawn in a cell: %q", seen)
	}
}
