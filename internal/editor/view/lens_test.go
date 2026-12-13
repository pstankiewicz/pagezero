package view

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestLensChipsAndClick(t *testing.T) {
	h := newHarness(t, "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> x\n")
	h.ed.Lens = func(line int) []string {
		if line == 0 {
			return []string{"Accept Current", "Accept Incoming", "Accept Both"}
		}
		return nil
	}
	h.frame()
	if len(h.ed.lensHits) != 3 {
		t.Fatalf("%d chips drawn, want 3", len(h.ed.lensHits))
	}
	for i, ht := range h.ed.lensHits {
		if ht.line != 0 || ht.index != i {
			t.Fatalf("chip %d: %+v", i, ht)
		}
	}
	r := h.ed.lensHits[1].rect
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))})
	h.frame()
	ev := h.ed.Events()
	if len(ev) != 1 || ev[0] != (LensClick{Line: 0, Index: 1}) {
		t.Fatalf("events %+v", ev)
	}
	// a click on plain text reports nothing and the chips are gone without Lens
	h.ed.Lens = nil
	h.frame()
	if len(h.ed.lensHits) != 0 {
		t.Fatal("chips stay without Lens")
	}
}
