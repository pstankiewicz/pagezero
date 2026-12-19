package gfxed

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/gfx"
)

// B29-P1: the placements and the raster lines of the multiplexer panel are
// stops of the ring with their own keys.
func TestMuxListAndGraphFromTheKeyboard(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(2))
	h.ed.SetMuxOpen(true)
	for i := 0; i < 30; i++ {
		h.ed.MuxAdd(i%2, 20+i*5)
	}
	h.settle()
	h.goToStop("mlist")
	if h.ed.MuxSelected() != 29 {
		t.Fatalf("selected %d", h.ed.MuxSelected())
	}
	h.key(key.NameUpArrow, 0)
	h.key(key.NameUpArrow, 0)
	if h.ed.MuxSelected() != 27 {
		t.Fatalf("up: selected %d", h.ed.MuxSelected())
	}
	h.key(key.NameHome, 0)
	if h.ed.MuxSelected() != 0 || h.ed.mux.listTop != 0 {
		t.Fatalf("home: selected %d top %d", h.ed.MuxSelected(), h.ed.mux.listTop)
	}
	h.key(key.NameEnd, 0)
	h.key(key.NameDownArrow, 0)
	if h.ed.MuxSelected() != 29 {
		t.Fatalf("end: selected %d", h.ed.MuxSelected())
	}
	if m := h.ed.mux; m.listTop == 0 {
		t.Fatalf("list did not scroll to the selection (top %d)", m.listTop)
	}
	h.key(key.NameHome, 0)
	h.key(key.NameReturn, 0)
	if h.ed.MuxLine() != 20 {
		t.Fatalf("enter: line %d, want the Y of the placement, 20", h.ed.MuxLine())
	}
	if p := h.ed.Cursor(); p.X != 0 || p.Y != 0 {
		t.Fatalf("the arrows moved the pixel cursor to %v", p)
	}

	h.goToStop("mgraph")
	h.key(key.NameRightArrow, 0)
	h.key(key.NameRightArrow, 0)
	if h.ed.MuxLine() != 22 {
		t.Fatalf("right: line %d", h.ed.MuxLine())
	}
	h.key(key.NameLeftArrow, 0)
	if h.ed.MuxLine() != 21 {
		t.Fatalf("left: line %d", h.ed.MuxLine())
	}
	h.key(key.NameEnd, 0)
	if h.ed.MuxLine() != h.ed.mux.system.Lines()-1 {
		t.Fatalf("end: line %d", h.ed.MuxLine())
	}
	if _, ok := h.ed.MuxGraphPoint(h.ed.MuxLine()); !ok {
		t.Fatal("the selected line is not shown")
	}
	h.key(key.NameHome, 0)
	if h.ed.MuxLine() != 0 {
		t.Fatalf("home: line %d", h.ed.MuxLine())
	}
}
