package ui

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
)

// A graph of three routines in two layers.
const flowSmallSrc = `* = $0801
start:
 jsr init
 jmp loop
init:
 rts
loop:
 jmp loop
`

// A graph that fits at a readable zoom (text of 9 sp or more) opens fitted,
// at 600 and at 1280 dp: every routine is inside the canvas and no hint shows.
func TestFlowSmallGraphOpensWhole(t *testing.T) {
	for _, w := range []int{600, 1280} {
		h := memProject(t, "en", map[string]string{"main.asm": flowSmallSrc}, "main.asm")
		h.size = image.Pt(w, 760)
		flowOpen(t, h)
		f := &h.s.flow
		if len(f.geo.nodes) < 3 {
			t.Fatalf("%d: %d routines drawn", w, len(f.geo.nodes))
		}
		for id, r := range f.geo.nodes {
			if !r.In(f.geo.canvas) {
				t.Errorf("%d: routine %d at %v is cut by %v", w, id, r, f.geo.canvas)
			}
		}
		if f.outside != 0 || !f.geo.hint.Empty() {
			t.Errorf("%d: hint shown for a graph that fits (outside %d)", w, f.outside)
		}
		if float64(f.zoom)*flowNodeSp < flowReadableSp-0.01 {
			t.Errorf("%d: node text %v sp, below %v", w, float64(f.zoom)*flowNodeSp, flowReadableSp)
		}
	}
}

// A graph that would need smaller text opens at 1.0 with the hint, and the
// hint is a button (click and keyboard) that runs Fit.
func TestFlowLargeGraphHintFits(t *testing.T) {
	h := flowHarness(t, "en")
	h.size = image.Pt(600, 760)
	flowOpen(t, h)
	f := &h.s.flow
	if f.zoom != 1 || f.outside == 0 || f.geo.hint.Empty() {
		t.Fatalf("zoom %v, outside %d, hint %v", f.zoom, f.outside, f.geo.hint)
	}
	// The panel's origin in the window: the node of the panel itself.
	panel, ok := h.find(semantic.Unknown, h.s.tr.T("a11y_flow"))
	if !ok {
		t.Fatal("no Flow panel node")
	}
	c := panel.Bounds.Min.Add(f.geo.hint.Min.Add(f.geo.hint.Max).Div(2))
	h.click(c.X, c.Y)
	for i := 0; i < 3; i++ {
		h.frame()
	}
	if f.outside != 0 || f.zoom >= 1 {
		t.Fatalf("click did not fit: zoom %v, outside %d", f.zoom, f.outside)
	}
	for id, r := range f.geo.nodes {
		if !r.In(f.geo.canvas) {
			t.Errorf("routine %d at %v is cut after the click", id, r)
		}
	}

	// The keyboard: the hint takes the focus, Enter runs Fit.
	h = flowHarness(t, "en")
	h.size = image.Pt(600, 760)
	flowOpen(t, h)
	f = &h.s.flow
	f.focusHint = true
	h.frame()
	h.press(key.NameReturn, 0)
	for i := 0; i < 3; i++ {
		h.frame()
	}
	if f.outside != 0 {
		t.Fatalf("Enter on the hint left %d outside", f.outside)
	}
}
