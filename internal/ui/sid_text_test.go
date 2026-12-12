package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// The SID panel's text stops at the edge of its area and does not allocate
// more once the text is measured.
func TestSidTextStopsAtTheAreaEdge(t *testing.T) {
	r := newDockRig(t, image.Pt(800, 600))
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(400, 100))}
	p := &sidPainter{gtx: gtx, th: r.s.th, u: &sidUI{cw: 8, rowH: 16}, s: r.s, maxW: 100}
	var seen []string
	textSpy = func(s string) { seen = append(seen, s) }
	defer func() { textSpy = nil }()
	p.text(90, 0, 200, "a long text that does not fit", tok().Text)
	p.text(100, 0, 50, "outside", tok().Text)
	if len(seen) != 1 {
		t.Fatalf("drawn %q, want only the text that starts inside the area", seen)
	}
	draw := func() { ops.Reset(); p.text(10, 0, 200, "a long text that does not fit", tok().Text) }
	draw()
	if n := testing.AllocsPerRun(20, draw); n > 8 {
		t.Errorf("a text allocates %v times", n)
	}
}
