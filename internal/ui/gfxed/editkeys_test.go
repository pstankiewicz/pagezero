package gfxed

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
)

// TestEditKeysFollowKeymap rebinds undo and redo: the old keys stop working,
// the new ones work, and the tooltips show the new keys.
func TestEditKeysFollowKeymap(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.ed.Keys = func(cmd string) []Chord {
		switch cmd {
		case cmdUndo:
			return []Chord{{"U", key.ModShortcut}}
		case cmdRedo:
			return []Chord{{"R", key.ModShortcut | key.ModShift}}
		}
		return nil
	}
	h.ed.KeyText = func(n key.Name, m key.Modifiers) string {
		if m.Contain(key.ModShift) {
			return "Shift+" + string(n)
		}
		return string(n)
	}
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.settle()
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(0, 0), h.ed.PixelAt(3, 0))
	h.key("Z", key.ModShortcut)
	if cs.Glyph(65) == ([8]byte{}) {
		t.Fatal("the old undo key still works")
	}
	h.key("U", key.ModShortcut)
	if cs.Glyph(65) != ([8]byte{}) {
		t.Fatal("the rebound undo key does nothing")
	}
	h.key("Z", key.ModShortcut|key.ModShift)
	if cs.Glyph(65) != ([8]byte{}) {
		t.Fatal("the old redo key still works")
	}
	h.key("R", key.ModShortcut|key.ModShift)
	if cs.Glyph(65) == ([8]byte{}) {
		t.Fatal("the rebound redo key does nothing")
	}

	var name, keys string
	TipSpy = func(n, k string) { name, keys = n, k }
	defer func() { TipSpy = nil }()
	for _, c := range []struct{ id, keys string }{{"undo", "U"}, {"redo", "Shift+R"}, {"copy", ""}} {
		p, ok := h.ed.itemPoint(c.id)
		if !ok {
			t.Fatalf("no control %s", c.id)
		}
		name, keys = "", ""
		h.pointer(pointer.Move, p, 0)
		h.now = h.now.Add(tipDelay + time.Millisecond)
		h.settle()
		if name == "" || keys != c.keys {
			t.Fatalf("%s: tooltip %q keys %q, want keys %q", c.id, name, keys, c.keys)
		}
		h.pointer(pointer.Move, image.Pt(h.size.X/2, h.size.Y-4), 0)
	}
}
