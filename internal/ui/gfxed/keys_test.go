package gfxed

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
)

func TestToolKeys(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1))) // focus
	for _, c := range []struct {
		k    key.Name
		m    key.Modifiers
		want Tool
	}{
		{"L", 0, ToolLine}, {"R", 0, ToolRect}, {"R", key.ModShift, ToolRectFill},
		{"O", 0, ToolEllipse}, {"O", key.ModShift, ToolEllipseFill}, {"F", 0, ToolFill},
		{"S", 0, ToolSelect}, {"B", 0, ToolPencil}, {"M", 0, ToolSelect}, {"F", key.ModShift, ToolFill},
	} {
		h.key(c.k, c.m)
		if got := h.ed.CurrentTool(); got != c.want {
			t.Fatalf("%s mods %v: tool %v, want %v", c.k, c.m, got, c.want)
		}
	}
}

func TestViewKeys(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1)))
	h.ed.SetZoom(4)
	h.key("+", key.ModShift)
	if h.ed.Zoom() != 5 {
		t.Fatalf("zoom %d after +", h.ed.Zoom())
	}
	h.key("-", 0)
	h.key("-", 0)
	if h.ed.Zoom() != 3 {
		t.Fatalf("zoom %d after --", h.ed.Zoom())
	}
	h.key("0", 0)
	if h.ed.zoom != 0 {
		t.Fatal("0 did not fit")
	}
	h.key("G", 0)
	if !h.ed.gridChar {
		t.Fatal("G did not toggle the character grid")
	}
	h.key("G", key.ModShift)
	if !h.ed.gridPixel {
		t.Fatal("Shift+G did not toggle the pixel grid")
	}
	h.key("]", 0)
	h.key("]", 0)
	h.key("[", 0)
	if h.ed.CurrentChar() != 1 {
		t.Fatalf("character %d, want 1", h.ed.CurrentChar())
	}
}

func TestSlotAndSwapKeys(t *testing.T) {
	h := newCharsetHarness(t, true)
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1)))
	h.key("2", 0)
	if h.ed.target != 1 {
		t.Fatalf("slot %d after 2", h.ed.target)
	}
	h.key("8", 0) // there is no such slot: nothing moves
	if h.ed.target != 1 {
		t.Fatalf("slot %d after 8", h.ed.target)
	}
	h.key("1", 0)
	if h.ed.target != 0 {
		t.Fatalf("slot %d after 1", h.ed.target)
	}
}

func TestFlipKeys(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(2))
	h.click(h.ed.layout.origin.Add(image.Pt(1, 1))) // a pixel, so that a flip changes it
	var flips int
	h.ed.OnCommit = func() { flips++ }
	h.key("H", 0)
	h.key("V", 0)
	if flips != 2 {
		t.Fatalf("commits %d after H and V, want 2", flips)
	}
	h.key("]", 0)
	if h.ed.CurrentSprite() != 1 {
		t.Fatalf("sprite %d after ]", h.ed.CurrentSprite())
	}
}

// Keys with Ctrl or Cmd stay with the window, and the save key still saves.
func TestPlainKeysLeaveShortcuts(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1)))
	h.key("F", key.ModShortcut)
	if h.ed.CurrentTool() != ToolPencil {
		t.Fatal("Ctrl+F changed the tool")
	}
	h.key("S", key.ModShortcut)
	if !h.ed.SaveRequested() {
		t.Fatal("Ctrl+S did not ask to save")
	}
	if h.ed.CurrentTool() != ToolPencil {
		t.Fatal("Ctrl+S changed the tool")
	}
}

// Without the focus (a text field has it) the keys do nothing.
func TestPlainKeysNeedFocus(t *testing.T) {
	h := newCharsetHarness(t, false)
	// No click: the editor has no focus.
	h.key("F", 0)
	h.key("G", 0)
	if h.ed.CurrentTool() != ToolPencil || h.ed.gridChar {
		t.Fatal("keys worked without the focus")
	}
}

func TestVimKeysStayInVimMode(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.ed.HJKL = true
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1)))
	h.key("L", 0)
	if h.ed.CurrentTool() != ToolPencil || h.ed.CurrentChar() != 1 {
		t.Fatalf("l: tool %v char %d", h.ed.CurrentTool(), h.ed.CurrentChar())
	}
}

func TestToolTooltipShowsKey(t *testing.T) {
	h := newHarness(t, gfx.NewCharset(false))
	h.ed.KeyText = func(n key.Name, m key.Modifiers) string {
		if m.Contain(key.ModShift) {
			return "Shift+" + string(n)
		}
		return string(n)
	}
	var name, keys string
	TipSpy = func(n, k string) { name, keys = n, k }
	defer func() { TipSpy = nil }()
	for _, c := range []struct{ id, name, keys string }{
		{"tool0", "Pencil", "B"}, {"tool1", "Line", "L"}, {"tool3", "Rect+", "Shift+R"},
		{"tool6", "Fill", "F"}, {"tool7", "Select", "S"}, {"fliph", "Flip H", "H"},
		{"tgt1", "", "2"},
	} {
		name, keys = "", ""
		p, ok := h.ed.itemPoint(c.id)
		if !ok {
			t.Fatalf("no control %s", c.id)
		}
		h.pointer(pointer.Move, p, 0)
		h.now = h.now.Add(tipDelay + time.Millisecond)
		h.settle()
		if (c.name != "" && name != c.name) || keys != c.keys {
			t.Fatalf("%s: tooltip %q %q, want %q %q", c.id, name, keys, c.name, c.keys)
		}
		h.pointer(pointer.Move, image.Pt(h.size.X/2, h.size.Y-4), 0)
	}
}
