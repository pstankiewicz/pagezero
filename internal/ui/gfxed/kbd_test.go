package gfxed

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"pagezero/internal/gfx"
	"pagezero/internal/theme"
)

// focus gives the editor the keyboard, on the canvas.
func (h *harness) focus() {
	h.t.Helper()
	h.router.Source().Execute(key.FocusCmd{Tag: h.ed})
	h.settle()
	if !h.router.Source().Focused(h.ed) {
		h.t.Fatal("the editor has no focus")
	}
}

func (h *harness) keyUp(name key.Name, mods key.Modifiers) {
	h.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Release})
	h.settle()
}

// tab sends Tab as the window does (a system event) and tells whether the
// editor took it; if not, the window would move the focus.
func (h *harness) tab(mods key.Modifiers) (taken bool) {
	h.t.Helper()
	h.router.WakeupTime() // drop an old wake-up
	h.router.Queue(input.SystemEvent{Event: key.Event{Name: key.NameTab, Modifiers: mods, State: key.Press}})
	_, taken = h.router.WakeupTime()
	h.settle()
	return taken
}

func TestKbdArrowsMoveCursor(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.focus()
	if p := h.ed.Cursor(); p != (image.Point{}) {
		t.Fatalf("cursor starts at %v", p)
	}
	h.key(key.NameRightArrow, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameDownArrow, 0)
	if p := h.ed.Cursor(); p != image.Pt(2, 1) {
		t.Fatalf("cursor %v after right, right, down", p)
	}
	h.key(key.NameLeftArrow, 0)
	h.key(key.NameUpArrow, 0)
	h.key(key.NameUpArrow, 0) // stays on the canvas
	if p := h.ed.Cursor(); p != image.Pt(1, 0) {
		t.Fatalf("cursor %v", p)
	}
	h.key(key.NameEnd, 0)
	h.key(key.NamePageDown, 0)
	if p := h.ed.Cursor(); p != image.Pt(7, 7) {
		t.Fatalf("cursor %v after End, PageDown", p)
	}
	h.key(key.NameHome, 0)
	h.key(key.NamePageUp, 0)
	if p := h.ed.Cursor(); p != (image.Point{}) {
		t.Fatalf("cursor %v after Home, PageUp", p)
	}
	if s := h.ed.CursorStatus(); s != "Pixel 0,0  cell 0,0" {
		t.Errorf("status %q", s)
	}
}

func TestKbdShiftArrowMovesACell(t *testing.T) {
	h := newHarness(t, gfx.NewBitmap(false))
	h.focus()
	h.key(key.NameRightArrow, key.ModShift)
	h.key(key.NameDownArrow, key.ModShift)
	if p := h.ed.Cursor(); p != image.Pt(8, 8) {
		t.Fatalf("hires cursor %v after Shift+right, Shift+down", p)
	}
	if s := h.ed.CursorStatus(); s != "Pixel 8,8  cell 1,1" {
		t.Errorf("status %q", s)
	}
	m := newHarness(t, gfx.NewBitmap(true))
	m.focus()
	m.key(key.NameRightArrow, key.ModShift)
	if p := m.ed.Cursor(); p != image.Pt(4, 0) {
		t.Fatalf("multicolour cursor %v: a cell is 4 logical pixels wide", p)
	}
}

func TestKbdSpacePaintsAndToggles(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0) // foreground
	h.key(key.NameSpace, 0)
	h.keyUp(key.NameSpace, 0)
	if g := cs.Glyph(65); g[0] != 0x80 {
		t.Fatalf("glyph after Space: % x", g)
	}
	// Space on a pixel that has the colour clears it.
	h.key(key.NameSpace, 0)
	h.keyUp(key.NameSpace, 0)
	if g := cs.Glyph(65); g[0] != 0 {
		t.Fatalf("glyph after the second Space: % x", g)
	}
	if cs.UndoDepth() != 2 {
		t.Fatalf("undo depth %d, want one step for each Space", cs.UndoDepth())
	}
}

func TestKbdSpaceStrokeIsOneUndoStep(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	commits := 0
	h.ed.OnCommit = func() { commits++ }
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0)
	h.key(key.NameSpace, 0)
	h.key(key.NameSpace, 0) // the key repeats: nothing new
	for i := 0; i < 3; i++ {
		h.key(key.NameRightArrow, 0)
	}
	h.key(key.NameDownArrow, 0)
	h.keyUp(key.NameSpace, 0)
	g := cs.Glyph(65)
	if g[0] != 0xF0 || g[1] != 0x10 {
		t.Fatalf("glyph after the stroke: % x", g)
	}
	if cs.UndoDepth() != 1 || commits != 1 {
		t.Fatalf("undo depth %d, commits %d, want 1 and 1", cs.UndoDepth(), commits)
	}
	// Arrows without Space only move.
	h.key(key.NameLeftArrow, 0)
	if cs.Glyph(65) != g {
		t.Fatal("an arrow drew without Space")
	}
	h.key("Z", key.ModShortcut)
	if g := cs.Glyph(65); g != [8]byte{} {
		t.Fatalf("glyph after one undo: % x", g)
	}
}

func TestKbdDeleteClearsPixel(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0)
	h.key(key.NameSpace, 0)
	h.keyUp(key.NameSpace, 0)
	h.key(key.NameDeleteBackward, 0)
	if g := cs.Glyph(65); g[0] != 0 {
		t.Fatalf("glyph after Backspace: % x", g)
	}
	if cs.UndoDepth() != 2 {
		t.Fatalf("undo depth %d", cs.UndoDepth())
	}
}

// 1 to 4 pick the colour slots: background, multicolour 1 and 2, foreground.
func TestKbdNumberKeysPickSlots(t *testing.T) {
	h := newCharsetHarness(t, true)
	h.focus()
	for i, want := range []int{0, 1, 2, 3} {
		h.key(key.Name(string(rune('1'+i))), 0)
		if h.ed.Ink() != want {
			t.Errorf("key %d: pen %d, want %d", i+1, h.ed.Ink(), want)
		}
	}
	h2 := newCharsetHarness(t, false)
	h2.focus()
	h2.key("2", 0)
	if h2.ed.Ink() != 1 {
		t.Errorf("hires key 2: pen %d, want the foreground 1", h2.ed.Ink())
	}
}

func TestKbdSpaceInBitmapAndSprite(t *testing.T) {
	h := newHarness(t, gfx.NewBitmap(false))
	h.focus()
	h.key(key.NameRightArrow, key.ModShift)
	h.key(key.NameSpace, 0)
	h.keyUp(key.NameSpace, 0)
	bm := h.ed.Model().(*gfx.Bitmap)
	if got := bm.At(8, 0); got != h.ed.inkValue() {
		t.Fatalf("bitmap pixel %d, want the ink %d", got, h.ed.inkValue())
	}
	s := newHarness(t, gfx.NewSpriteSet(2))
	s.focus()
	s.key(key.NameSpace, 0)
	s.keyUp(key.NameSpace, 0)
	if s.ed.Model().(*gfx.SpriteSet).Sprite(0).At(0, 0) != 1 {
		t.Fatal("sprite pixel not set")
	}
}

// A shape tool: Space starts, the arrows stretch, Space up ends it.
func TestKbdSpaceDrawsLineWithLineTool(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0)
	h.key("L", 0)
	h.key(key.NameSpace, 0)
	h.key(key.NameEnd, 0)
	h.keyUp(key.NameSpace, 0)
	if g := cs.Glyph(65); g[0] != 0xFF || cs.UndoDepth() != 1 {
		t.Fatalf("glyph % x, depth %d", g, cs.UndoDepth())
	}
}

func TestKbdTabLeavesTheEditor(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(3))
	h.focus()
	if h.tab(key.ModShift) {
		t.Fatal("Shift+Tab on the canvas (the first stop) was taken: a keyboard trap")
	}
	n := len(h.ed.ringList)
	if n < 3 {
		t.Fatalf("only %d stops in the ring", n)
	}
	// Tab moves between groups: the editor is left after a few presses, not
	// after one per control (audit 28 B28-N2).
	groups := 0
	for h.tab(0) {
		groups++
		if groups > n {
			t.Fatal("Tab does not leave the editor")
		}
		if h.ed.ring < 0 || h.ed.ring >= n {
			t.Fatalf("ring %d after Tab %d", h.ed.ring, groups)
		}
	}
	if groups < 3 || groups > 16 {
		t.Fatalf("%d groups for %d stops", groups, n)
	}
	// Shift+Tab walks back to the canvas, and then leaves.
	for i := groups - 1; i >= 0; i-- {
		if !h.tab(key.ModShift) {
			t.Fatalf("Shift+Tab at %d was not taken", i)
		}
	}
	if h.ed.ring != -1 {
		t.Fatalf("ring %d, want the canvas", h.ed.ring)
	}
	if h.tab(key.ModShift) {
		t.Fatal("Shift+Tab on the canvas was taken")
	}
}

// Every editor kind: a Tab ring over groups is short, every stop is reached
// by Tab and the arrows, and the editor is left at both ends.
func TestKbdGroupsReachEveryStop(t *testing.T) {
	models := map[string]func() any{
		"sprites": func() any { return gfx.NewSpriteSet(3) },
		"charset": func() any { return gfx.NewCharset(true) },
		"bitmap":  func() any { return gfx.NewBitmap(true) },
	}
	for name, mk := range models {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, mk())
			h.focus()
			n := len(h.ed.ringList)
			seen := map[int]bool{}
			tabs := 0
			for h.tab(0) {
				tabs++
				if tabs > 40 {
					t.Fatal("too many groups")
				}
				seen[h.ed.ring] = true
				// Arrows walk the group to its end.
				for h.ed.ring+1 < n && h.ed.ringList[h.ed.ring+1].grp == h.ed.ringList[h.ed.ring].grp &&
					h.ed.ringList[h.ed.ring].kind != cStep {
					h.key(key.NameRightArrow, 0)
					seen[h.ed.ring] = true
				}
			}
			if len(seen) != n {
				t.Errorf("reached %d of %d stops", len(seen), n)
			}
			if tabs > 20 {
				t.Errorf("%d Tab presses to leave", tabs)
			}
		})
	}
}

// A group remembers where it was left (roving focus).
func TestKbdGroupRemembersItsStop(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.focus()
	h.tab(0)
	first := h.ed.ring
	h.key(key.NameRightArrow, 0)
	moved := h.ed.ring
	if moved != first+1 {
		t.Fatalf("ring %d after an arrow from %d", moved, first)
	}
	h.tab(0)
	h.tab(key.ModShift)
	if h.ed.ring != moved {
		t.Fatalf("back in the group the ring is on %d, want %d", h.ed.ring, moved)
	}
	h.key(key.NameHome, 0)
	if h.ed.ring != first {
		t.Fatalf("Home: ring %d, want %d", h.ed.ring, first)
	}
	h.key(key.NameLeftArrow, 0) // stays in the group
	if h.ed.ring != first {
		t.Fatalf("Left at the start of the group moved to %d", h.ed.ring)
	}
}

// Focus lost and regained: the editor is on the canvas again.
func TestKbdRingResetsOnFocus(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.focus()
	h.tab(0)
	if h.ed.ring != 0 {
		t.Fatalf("ring %d", h.ed.ring)
	}
	h.router.Source().Execute(key.FocusCmd{})
	h.settle()
	h.focus()
	if h.ed.ring != -1 {
		t.Fatalf("ring %d after the focus came back", h.ed.ring)
	}
}

// A stepper is a stop of the ring and the arrows change it.
func TestKbdStepperIsAStop(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(3))
	h.button("anew")
	h.focus()
	var step = -1
	for i, c := range h.ed.ringList {
		if c.kind == cStep {
			step = i
		}
	}
	if step < 0 {
		t.Fatal("no stepper in the ring")
	}
	for h.ed.ring < step {
		h.key(key.NameTab, 0)
	}
	an, _ := h.ed.anim.current(h.ed.ss)
	before := an.Speed
	h.key(key.NameRightArrow, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameLeftArrow, 0)
	an, _ = h.ed.anim.current(h.ed.ss)
	if got := an.Speed; got != before+1 {
		t.Fatalf("speed %d after +2 -1 from %d", got, before)
	}
	if p := h.ed.Cursor(); p != (image.Point{}) {
		t.Fatalf("the arrows moved the pixel cursor to %v while the stepper had them", p)
	}
}

func TestKbdCursorContrastInEveryTheme(t *testing.T) {
	defer theme.Use(nil)
	for _, th := range theme.All() {
		theme.Use(th)
		outer, inner := cursorColours(th)
		if c := theme.Contrast(outer, colSunken()); c < theme.AAUI {
			t.Errorf("%s: cursor ring on the canvas background %.2f", th.ID, c)
		}
		if c := theme.Contrast(inner, outer); c < theme.AAUI {
			t.Errorf("%s: inner ring on the outer ring %.2f", th.ID, c)
		}
	}
}

func TestKbdToggleMultiSprite(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(2))
	sp := h.ed.Model().(*gfx.SpriteSet).Sprite(0)
	m := sp.Multi()
	if !h.ed.ToggleMulti() || sp.Multi() == m {
		t.Error("ToggleMulti did not switch the sprite")
	}
	if newHarness(t, gfx.NewBitmap(false)).ed.ToggleMulti() {
		t.Error("a bitmap has no mode switch")
	}
}
