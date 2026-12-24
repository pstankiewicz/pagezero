package gfxed

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/pointer"
)

// The names of the map and tile size fields have tooltips that say what to
// type.
func TestTileSizeFieldTips(t *testing.T) {
	h := chromeHarness(t, "tiles", image.Pt(1100, 700))
	var name string
	TipSpy = func(n, k string) { name = n }
	defer func() { TipSpy = nil }()
	for _, c := range []struct{ id, key string }{
		{"tmsize", "gfx_tm_map_size_tip"},
		{"ttsize", "gfx_tm_tile_size_tip"},
	} {
		name = ""
		p, ok := h.ed.itemPoint(c.id)
		if !ok {
			t.Fatalf("%s: no area", c.id)
		}
		h.pointer(pointer.Move, p, 0)
		h.now = h.now.Add(tipDelay + time.Millisecond)
		h.settle()
		if want := h.ed.tr.T(c.key); name != want {
			t.Fatalf("%s: tooltip %q, want %q", c.id, name, want)
		}
		h.pointer(pointer.Move, image.Pt(h.size.X/2, h.size.Y-4), 0)
	}
}
