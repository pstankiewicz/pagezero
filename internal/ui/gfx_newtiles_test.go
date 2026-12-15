package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
)

// The New Tile/Map Project question has a button for each preset tile size,
// one for a typed size and one for a charset project; the map size comes from
// the text field.
func TestNewTilesPresetsAndCharsetProject(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })

	for _, c := range []struct {
		word   string
		tw, th int
	}{{"1x1", 1, 1}, {"2x1", 2, 1}, {"1x2", 1, 2}, {"2x2", 2, 2}, {"4x2", 4, 2}, {"2x4", 2, 4}, {"4x4", 4, 4}} {
		h.s.disp.Do(ide.CmdGfxNewTiles)
		h.s.gfx.ask.ed.SetText("4x4 12x7")
		answer(t, h, c.word)
		m := h.s.curGfx().ed.Model().(*gfx.TileMap)
		if w, hh := m.TileSize(); w != c.tw || hh != c.th || !m.TileSystem() {
			t.Fatalf("%s: tiles %dx%d", c.word, w, hh)
		}
		if w, hh := m.MapSize(); w != 12 || hh != 7 {
			t.Fatalf("%s: map %dx%d, want the typed 12x7", c.word, w, hh)
		}
	}

	// Without a map size in the text the map is 40x25.
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.ed.SetText("3x3")
	answer(t, h, "2x2")
	if w, hh := h.s.curGfx().ed.Model().(*gfx.TileMap).MapSize(); w != 40 || hh != 25 {
		t.Fatalf("default map %dx%d", w, hh)
	}

	// The custom button sends the typed sizes, like Enter.
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.ed.SetText("3x2 9x9")
	answer(t, h, "custom")
	m := h.s.curGfx().ed.Model().(*gfx.TileMap)
	if w, hh := m.TileSize(); w != 3 || hh != 2 {
		t.Fatalf("custom tiles %dx%d", w, hh)
	}

	// The charset project: no tiles, multicolour, a colour per character.
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.ed.SetText("4x4 16x16")
	answer(t, h, "charset")
	m = h.s.curGfx().ed.Model().(*gfx.TileMap)
	if m.TileSystem() || m.Mode() != gfx.TileMulti || m.Method() != gfx.ColourPerChar {
		t.Fatalf("not a charset project: tiles %v mode %v method %d", m.TileSystem(), m.Mode(), m.Method())
	}
	if w, hh := m.MapSize(); w != 16 || hh != 16 {
		t.Fatalf("charset map %dx%d", w, hh)
	}
}
