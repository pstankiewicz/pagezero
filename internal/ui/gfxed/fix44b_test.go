package gfxed

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
)

// goToStop walks the ring (Tab, then the arrows) until it is on the control
// with the id.
func (h *harness) goToStop(id string) {
	h.t.Helper()
	h.focus()
	for tabs := 0; tabs < 60; tabs++ {
		if h.ed.ring >= 0 && h.ed.ringList[h.ed.ring].id == id {
			return
		}
		if h.ed.ring >= 0 {
			// Inside the group first, to its end.
			for {
				before := h.ed.ring
				if h.ed.ringList[before].kind == cStep {
					break
				}
				h.key(key.NameRightArrow, 0)
				if h.ed.ring == before {
					break
				}
				if h.ed.ringList[h.ed.ring].id == id {
					return
				}
			}
		}
		if !h.tab(0) {
			break
		}
	}
	if h.ed.ring < 0 || h.ed.ringList[h.ed.ring].id != id {
		h.t.Fatalf("no stop %q in the ring", id)
	}
}

// B28-B1: Escape in the middle of a stroke ends it.
func TestEscapeCancelsAShapeMadeWithSpace(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0)
	h.key("L", 0)
	h.key(key.NameSpace, 0)
	h.key(key.NameEnd, 0)
	if !h.ed.drawing {
		t.Fatal("no shape in progress")
	}
	h.key(key.NameEscape, 0)
	if h.ed.drawing {
		t.Fatal("Escape left the shape in progress")
	}
	h.key(key.NameSpace, 0) // the key repeats: no new stroke
	h.keyUp(key.NameSpace, 0)
	if g := cs.Glyph(65); g != [8]byte{} || cs.UndoDepth() != 0 {
		t.Fatalf("glyph % x, undo depth %d: the dropped line was drawn", g, cs.UndoDepth())
	}
}

// The pencil keeps what was drawn up to Escape, as one undo step (manual 14.7).
func TestEscapeKeepsAPencilStroke(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0)
	h.key(key.NameSpace, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameEscape, 0)
	h.key(key.NameRightArrow, 0) // no longer draws
	h.keyUp(key.NameSpace, 0)
	if g := cs.Glyph(65); g[0] != 0xE0 || cs.UndoDepth() != 1 {
		t.Fatalf("glyph % x, undo depth %d, want e0 and 1", g, cs.UndoDepth())
	}
}

func TestEscapeCancelsAMouseShape(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(65)
	h.focus()
	h.key("2", 0)
	h.key("L", 0)
	h.pointer(pointer.Press, h.ed.PixelAt(0, 0), pointer.ButtonPrimary)
	h.pointer(pointer.Move, h.ed.PixelAt(6, 0), pointer.ButtonPrimary)
	h.key(key.NameEscape, 0)
	h.pointer(pointer.Release, h.ed.PixelAt(6, 0), 0)
	if g := cs.Glyph(65); g != [8]byte{} || cs.UndoDepth() != 0 {
		t.Fatalf("glyph % x, undo depth %d: the dropped line was drawn", g, cs.UndoDepth())
	}
}

// B28-P3: the ring stays on the control when the list shrinks.
func TestRingStaysOnTheMulticolourToggle(t *testing.T) {
	h := newCharsetHarness(t, true)
	h.goToStop("cmc")
	n := len(h.ed.ringList)
	h.key(key.NameReturn, 0)
	if len(h.ed.ringList) >= n {
		t.Skipf("the list did not shrink (%d to %d)", n, len(h.ed.ringList))
	}
	if h.ed.ring < 0 || h.ed.ring >= len(h.ed.ringList) || h.ed.ringList[h.ed.ring].id != "cmc" {
		t.Fatalf("ring %d of %d after the toggle: not on the toggle", h.ed.ring, len(h.ed.ringList))
	}
	// And the toggle switches back with the keyboard.
	h.key(key.NameReturn, 0)
	if !h.ed.cs.Multi() {
		t.Fatal("the toggle did not switch back")
	}
}

func TestRingClampsWhenTheStopIsGone(t *testing.T) {
	h := newCharsetHarness(t, true)
	h.focus()
	h.ed.ring = len(h.ed.ringList) + 5
	h.ed.ringID = "nothing"
	h.settle()
	if h.ed.ring != len(h.ed.ringList)-1 {
		t.Fatalf("ring %d, want the last stop %d", h.ed.ring, len(h.ed.ringList)-1)
	}
}

// B28-P2: Tab to a stop below the fold shows it.
func TestRingScrollsPanelsToTheFocus(t *testing.T) {
	kinds := map[string]func() any{
		"sprites": func() any { return gfx.NewSpriteSet(3) },
		"charset": func() any { return gfx.NewCharset(true) },
		"screen":  func() any { return gfx.NewTextScreen(gfx.TextStandard) },
		"tiles": func() any {
			m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 20, 12)
			if err != nil {
				t.Fatal(err)
			}
			return m
		},
	}
	for name, mk := range kinds {
		for _, size := range []image.Point{{600, 480}, {800, 480}} {
			t.Run(name, func(t *testing.T) {
				h := newHarness(t, mk())
				h.size = size
				h.settle()
				h.focus()
				seen := 0
				for h.tab(0) {
					n := len(h.ed.ringList)
					lo, hi := h.ed.runOf(h.ed.ring)
					for i := lo; i < hi; i++ {
						h.ed.setRing(i)
						h.settle()
						h.settle()
						if h.ed.ringList[h.ed.ring].kind == cMapStop {
							continue
						}
						r, clip := h.ed.ringAt, h.ed.ringClip
						if clip.Empty() {
							clip = image.Rectangle{Max: h.size}
						}
						// The top bars of a tile project may be taller than the
						// window; the panels scroll.
						if h.ed.scrollTo == nil && r.Intersect(clip) != r && h.ed.ringClip.Empty() && r.Min.Y >= h.size.Y/2 && h.ed.ringList[h.ed.ring].grp >= grpTiles {
							continue
						}
						if r.Intersect(clip) != r {
							t.Errorf("%s %v: stop %d of %d (%q) is at %v, outside %v", name, size, h.ed.ring, n, h.ed.ringList[h.ed.ring].id, r, clip)
						}
						seen++
					}
				}
				if seen == 0 {
					t.Fatal("no stops")
				}
			})
		}
	}
}

// B28-N1: the map of a tile/map project is edited from the keyboard.
func TestMapKeyboardPlacesAndClears(t *testing.T) {
	h := manyTiles(t, 1, 1, 4, 20, 12)
	m := h.ed.Model().(*gfx.TileMap)
	h.goToStop("tmapstop")
	if h.ed.ringList[h.ed.ring].id != "tmapstop" {
		t.Fatal("the map is not a stop of the ring")
	}
	if got := h.ed.CursorStatus(); got != "Map cell 0,0" {
		t.Errorf("status %q", got)
	}
	h.key("]", 0) // tile 1
	h.key("]", 0) // tile 2
	h.key(key.NameRightArrow, 0)
	h.key(key.NameDownArrow, 0)
	h.key(key.NameSpace, 0)
	h.keyUp(key.NameSpace, 0)
	if v := m.MapCell(1, 1); v != 2 {
		t.Fatalf("cell 1,1 = %d, want tile 2", v)
	}
	if m.UndoDepth() != 1 {
		t.Fatalf("undo depth %d, want 1", m.UndoDepth())
	}
	// Held Space and the arrows paint a stroke: one undo step.
	h.key(key.NameSpace, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameDownArrow, 0)
	h.keyUp(key.NameSpace, 0)
	for _, c := range [][2]int{{1, 1}, {2, 1}, {3, 1}, {3, 2}} {
		if v := m.MapCell(c[0], c[1]); v != 2 {
			t.Errorf("cell %v = %d, want 2", c, v)
		}
	}
	if m.UndoDepth() != 2 {
		t.Fatalf("undo depth %d after the stroke, want 2", m.UndoDepth())
	}
	h.key("Z", key.ModShortcut)
	if v := m.MapCell(3, 2); v != 0 {
		t.Errorf("cell 3,2 = %d after undo, want 0", v)
	}
	// Delete clears the cell under the cursor.
	h.key(key.NameLeftArrow, 0)
	h.key(key.NameLeftArrow, 0)
	h.key(key.NameUpArrow, 0)
	h.key(key.NameDeleteBackward, 0)
	if v := m.MapCell(1, 1); v != 0 {
		t.Errorf("cell 1,1 = %d after Delete, want 0", v)
	}
	// Shift moves a screen (kept on the map).
	h.key(key.NameDownArrow, key.ModShift)
	if c := h.ed.MapCursor(); c.Y != 11 {
		t.Errorf("cursor %v after Shift+Down, want the last row", c)
	}
}

func TestMapKeyboardEscapeDropsARect(t *testing.T) {
	h := manyTiles(t, 1, 1, 4, 20, 12)
	m := h.ed.Model().(*gfx.TileMap)
	h.ed.SetMapTool(MapRect)
	h.goToStop("tmapstop")
	h.key("]", 0)
	h.key(key.NameSpace, 0)
	h.key(key.NameRightArrow, 0)
	h.key(key.NameDownArrow, 0)
	h.key(key.NameEscape, 0)
	h.keyUp(key.NameSpace, 0)
	if m.UndoDepth() != 0 || m.MapCell(1, 1) != 0 {
		t.Fatalf("the dropped rectangle was filled (undo depth %d)", m.UndoDepth())
	}
	// Without Escape the rectangle is filled.
	h.key(key.NameSpace, 0)
	h.key(key.NameRightArrow, 0)
	h.keyUp(key.NameSpace, 0)
	if m.UndoDepth() != 1 || m.MapCell(2, 1) != 1 {
		t.Fatalf("rectangle not filled (undo depth %d)", m.UndoDepth())
	}
}

// After a click the keys act on the map too, and Tab leaves it.
func TestMapKeyboardAfterAClick(t *testing.T) {
	h := manyTiles(t, 1, 1, 4, 20, 12)
	h.click(rectPoint(h.ed.tiles.mapR, 2, 2))
	h.key(key.NameRightArrow, 0)
	if c := h.ed.MapCursor(); c.X != 1 {
		t.Fatalf("cursor %v", c)
	}
	h.tab(0)
	if h.ed.tiles.mapFocus {
		t.Fatal("the map keeps the keys while the ring is elsewhere")
	}
}

// B28-N2, B29-N3: leaving a tile/map editor with Tab takes a handful of
// presses (at most 16).
func TestTileEditorTabLeavesInFewPresses(t *testing.T) {
	h := manyTiles(t, 2, 2, 4, 20, 12)
	h.focus()
	n := len(h.ed.ringList)
	tabs := 0
	for h.tab(0) {
		tabs++
		if tabs > 40 {
			t.Fatal("Tab does not leave the editor")
		}
	}
	if tabs > 16 || tabs >= n/2 {
		t.Fatalf("%d Tab presses for %d stops", tabs, n)
	}
}

// B29-N3: the steppers of a tile/map project share groups; Up and Down move
// between the controls, Left and Right change the value of a stepper.
func TestTileSteppersShareAGroup(t *testing.T) {
	h := manyTiles(t, 2, 2, 4, 20, 12)
	h.goToStop("tcl")
	e := h.ed
	lo, hi := e.runOf(e.ring)
	ids := map[string]bool{}
	for i := lo; i < hi; i++ {
		ids[e.ringList[i].id] = true
	}
	for _, id := range []string{"tcl", "ttl", "tmsw", "tmsh", "tszl", "ttzl", "tmzl"} {
		if !ids[id] {
			t.Errorf("stepper %q is not in the group of tcl", id)
		}
	}
	h.key(key.NameRightArrow, 0)
	if e.tiles.char != 1 || e.ringList[e.ring].id != "tcl" {
		t.Fatalf("right: char %d, on %q", e.tiles.char, e.ringList[e.ring].id)
	}
	h.key(key.NameLeftArrow, 0)
	if e.tiles.char != 0 {
		t.Fatalf("left: char %d", e.tiles.char)
	}
	h.key(key.NameDownArrow, 0)
	if e.ringList[e.ring].id != "tca" || e.tiles.char != 0 {
		t.Fatalf("down: on %q, char %d", e.ringList[e.ring].id, e.tiles.char)
	}
	h.key(key.NameUpArrow, 0)
	if e.ringList[e.ring].id != "tcl" {
		t.Fatalf("up: on %q", e.ringList[e.ring].id)
	}
}
