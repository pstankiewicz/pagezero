package gfxed

import (
	"testing"

	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
)

func TestPencilPaintsAndHoverPreviews(t *testing.T) {
	h := newFLIHarness(t, gfx.IFLI)
	f := h.ed.Model().(*gfx.FLI)
	h.ed.SetInk(5)
	depth := f.UndoDepth()
	// Hovering changes nothing: a free pixel is lit, a bug column explains.
	h.pointer(pointer.Move, h.ed.PixelAt(40, 10), 0)
	if h.ed.hover == nil || f.UndoDepth() != depth || f.At(40, 10) == 5 {
		t.Fatal("hover over a free pixel")
	}
	h.pointer(pointer.Move, h.ed.PixelAt(2, 10), 0)
	if h.ed.hover != nil || h.ed.Status() == "" || f.UndoDepth() != depth {
		t.Fatalf("hover over the bug column: status %q", h.ed.Status())
	}
	h.pointer(pointer.Move, h.ed.PixelAt(40, 10), 0)
	if h.ed.Status() != "" {
		t.Fatalf("refusal text survives: %q", h.ed.Status())
	}
	// A stroke paints through the model, one undo step.
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(40, 10), h.ed.PixelAt(44, 10))
	if f.At(44, 10) != 5 || f.UndoDepth() != depth+1 {
		t.Fatalf("stroke: %d, depth %d->%d", f.At(44, 10), depth, f.UndoDepth())
	}
	// NUFLI paints too and says why when it cannot.
	nh := newHarness(t, gfx.NewNUFLI(1, 0, 11))
	nh.ed.SetInk(1)
	nh.stroke(pointer.ButtonPrimary, nh.ed.PixelAt(60, 20), nh.ed.PixelAt(64, 20))
	if nh.ed.Model().(*gfx.NUFLI).At(64, 20) != 1 {
		t.Fatal("NUFLI stroke")
	}
	nh.ed.SetInk(6)
	nh.click(nh.ed.PixelAt(70, 20))
	if nh.ed.Status() == "" {
		t.Fatal("no refusal text")
	}
}
