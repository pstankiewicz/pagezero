package gfxed

import (
	"errors"
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
)

// manyTiles makes a harness with n tiles (tile i shows character i%chars in
// its first cell) and a map of the given size.
func manyTiles(t *testing.T, tw, th, n, mw, mh int) *harness {
	t.Helper()
	m, err := gfx.NewTileMap(gfx.TileHires, tw, th, mw, mh)
	if err != nil {
		t.Fatal(err)
	}
	for m.Chars() < 4 {
		if _, err := m.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		_ = m.SetGlyph(i, [8]byte{byte(0x80 >> i), 1, 3, 0, 0, 0, 0, byte(i + 1)})
	}
	for m.Tiles() < n {
		if _, err := m.AddTile(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < n; i++ {
		_ = m.SetTileCell(i, 0, 0, i%4)
		_ = m.SetTileCell(i, tw-1, th-1, (i+1)%4)
	}
	m.ClearHistory()
	return newHarness(t, m)
}

var scrollDown = f32.Pt(0, 1)

// shiftClick clicks with Shift held.
func (h *harness) shiftClick(p image.Point) {
	for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
		b := pointer.ButtonPrimary
		if k == pointer.Release {
			b = 0
		}
		h.router.Queue(pointer.Event{Kind: k, Buttons: b, Source: pointer.Mouse, Position: floatPt(p), Modifiers: key.ModShift})
		h.settle()
	}
}

// tileCellAt is the point of tile i in the tile sheet.
func tileCellAt(ts *tileState, i int) image.Point {
	return ts.tsR.Min.Add(image.Pt(i%ts.tsCols*ts.tsCellW+2, (i/ts.tsCols-ts.tsScroll)*ts.tsCellH+2))
}

func TestTileSheetSelectsScrollsAndRanges(t *testing.T) {
	h := manyTiles(t, 2, 2, 90, 8, 6)
	ts := &h.ed.tiles
	if ts.tsR.Empty() || ts.tsCols < 2 {
		t.Fatalf("no tile sheet: %v", ts.tsR)
	}
	h.click(tileCellAt(ts, 3))
	if _, tile, _, _ := h.ed.TileState(); tile != 3 {
		t.Fatalf("tile %d, want 3", tile)
	}
	// Shift+click extends the selection to a range.
	h.shiftClick(tileCellAt(ts, 7))
	if lo, hi := h.ed.TileRange(); lo != 3 || hi != 7 {
		t.Fatalf("range %d-%d, want 3-7", lo, hi)
	}
	// A click without Shift goes back to one tile.
	h.click(tileCellAt(ts, 5))
	if lo, hi := h.ed.TileRange(); lo != 5 || hi != 5 {
		t.Fatalf("range %d-%d, want 5-5", lo, hi)
	}
	// The wheel scrolls the sheet, and the last tile can be reached.
	rows := (90 + ts.tsCols - 1) / ts.tsCols
	if rows <= ts.tsRows {
		t.Skipf("all %d tile rows fit", rows)
	}
	for i := 0; i < rows; i++ {
		h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Scroll: scrollDown, Position: floatPt(ts.tsR.Min.Add(image.Pt(3, 3)))})
		h.settle()
	}
	if ts.tsScroll != rows-ts.tsRows {
		t.Fatalf("scrolled to row %d, want %d", ts.tsScroll, rows-ts.tsRows)
	}
	h.click(tileCellAt(ts, 89))
	if _, tile, _, _ := h.ed.TileState(); tile != 89 {
		t.Fatalf("tile %d, want 89", tile)
	}
}

func TestTileOperationsAreOneUndoStepEach(t *testing.T) {
	h := manyTiles(t, 2, 2, 3, 8, 6)
	m := h.ed.Model().(*gfx.TileMap)
	h.ed.SelectTile(1)
	cell := func(tile, x, y int) int { return m.TileCell(tile, x, y) }
	// Tile 1: (0,0)=1, (1,1)=2.
	step := func(name string, f func()) {
		t.Helper()
		d := m.UndoDepth()
		f()
		if m.UndoDepth() != d+1 {
			t.Fatalf("%s: undo depth %d -> %d", name, d, m.UndoDepth())
		}
	}
	step("flip h", func() { h.click(mustPoint(t, h, "ttfh")) })
	if cell(1, 1, 0) != 1 || cell(1, 0, 1) != 2 {
		t.Fatalf("flip h: %d %d", cell(1, 1, 0), cell(1, 0, 1))
	}
	step("flip v", func() { h.ed.FlipTile(false) })
	if cell(1, 1, 1) != 1 || cell(1, 0, 0) != 2 {
		t.Fatalf("flip v: %d %d", cell(1, 1, 1), cell(1, 0, 0))
	}
	step("rotate", func() { h.click(mustPoint(t, h, "ttrot")) })
	h.ed.Undo()
	h.ed.Undo()
	h.ed.Undo()
	if cell(1, 0, 0) != 1 || cell(1, 1, 1) != 2 {
		t.Fatal("undo did not bring the tile back")
	}

	// Copy and paste into another tile.
	h.click(mustPoint(t, h, "ttcp"))
	h.ed.SelectTile(2)
	step("paste", func() { h.click(mustPoint(t, h, "ttps")) })
	if cell(2, 0, 0) != 1 || cell(2, 1, 1) != 2 {
		t.Fatalf("paste: %d %d", cell(2, 0, 0), cell(2, 1, 1))
	}
	// Duplicate selects the copy.
	step("duplicate", func() { h.click(mustPoint(t, h, "ttdup")) })
	if _, tile, _, _ := h.ed.TileState(); tile != 3 || m.Tiles() != 4 || cell(3, 0, 0) != 1 {
		t.Fatalf("duplicate: tile %d of %d", tile, m.Tiles())
	}
	// A range is flipped in one step.
	h.ed.SelectTileRange(0, 3)
	step("range", func() { h.ed.FlipTile(true) })
	if cell(0, 1, 0) != 0 || cell(3, 1, 0) != 1 {
		t.Fatalf("range flip: %d %d", cell(0, 1, 0), cell(3, 1, 0))
	}
}

func mustPoint(t *testing.T, h *harness, id string) image.Point {
	t.Helper()
	p, ok := h.ed.itemPoint(id)
	if !ok {
		t.Fatalf("no button %s", id)
	}
	return p
}

func TestRotateRefusedForTilesThatAreNotSquare(t *testing.T) {
	for _, sz := range [][2]int{{2, 1}, {1, 2}} {
		h := manyTiles(t, sz[0], sz[1], 2, 8, 6)
		m := h.ed.Model().(*gfx.TileMap)
		d := m.UndoDepth()
		h.click(mustPoint(t, h, "ttrot"))
		if m.UndoDepth() != d || !strings.Contains(h.ed.Status(), "square") {
			t.Fatalf("%v: depth %d->%d, status %q", sz, d, m.UndoDepth(), h.ed.Status())
		}
	}
}

func TestTurnCharsOptionAddsCharactersAndSaysSo(t *testing.T) {
	h := manyTiles(t, 2, 2, 2, 8, 6)
	m := h.ed.Model().(*gfx.TileMap)
	h.ed.SelectTile(1)
	// Off by default: the cells move, the characters stay.
	h.ed.FlipTile(true)
	if m.Chars() != 4 {
		t.Fatalf("%d characters without the option", m.Chars())
	}
	h.ed.Undo()
	h.click(mustPoint(t, h, "ttch"))
	if !h.ed.TurnChars() {
		t.Fatal("the checkbox did not switch on")
	}
	d := m.UndoDepth()
	h.ed.FlipTile(true)
	if m.Chars() <= 4 || m.UndoDepth() != d+1 {
		t.Fatalf("chars %d depth %d->%d", m.Chars(), d, m.UndoDepth())
	}
	if !strings.Contains(h.ed.Status(), "new characters") {
		t.Fatalf("status %q", h.ed.Status())
	}
	h.ed.Undo()
	if m.Chars() != 4 {
		t.Fatalf("undo left %d characters", m.Chars())
	}
}

func TestTurnCharsRefusedAtTheLimit(t *testing.T) {
	m, err := gfx.NewTileMap(gfx.TileECM, 2, 1, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	for m.Chars() < 64 {
		if _, err := m.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 64; i++ {
		_ = m.SetGlyph(i, [8]byte{byte(1 << (i % 8)), byte(i + 1)})
	}
	_ = m.SetTileCell(0, 1, 0, 1)
	m.ClearHistory()
	h := newHarness(t, m)
	h.ed.SetTurnChars(true)
	h.ed.FlipTile(true)
	if m.Chars() != 64 || m.UndoDepth() != 0 || !strings.Contains(h.ed.Status(), "room") {
		t.Fatalf("chars %d depth %d status %q", m.Chars(), m.UndoDepth(), h.ed.Status())
	}
	var ce *gfx.ConstraintError
	if _, err := m.FlipTiles(0, 0, true, true); !errors.As(err, &ce) {
		t.Fatal(err)
	}
}

func TestMapKeysMoveCursorAndPick(t *testing.T) {
	h := manyTiles(t, 1, 1, 4, 200, 120)
	ts := &h.ed.tiles
	_, _, mx, my := h.ed.TileState()
	if mx != 0 || my != 0 {
		t.Fatal("not at the origin")
	}
	// Without the map focus the arrows do nothing to the map.
	h.click(rectPoint(ts.sheetR, 2, 2))
	h.key(key.NameRightArrow, 0)
	if _, _, x, _ := h.ed.TileState(); x != 0 {
		t.Fatalf("the map moved to %d without the focus", x)
	}
	h.click(rectPoint(ts.mapR, 2, 2)) // the map has the focus; paints a cell
	h.key(key.NameRightArrow, 0)
	h.key(key.NameDownArrow, 0)
	h.key(key.NameDownArrow, 0)
	if c := h.ed.MapCursor(); c != image.Pt(1, 2) {
		t.Fatalf("map cursor at %v, want 1,2", c)
	}
	h.key(key.NameLeftArrow, 0)
	h.key(key.NameUpArrow, 0)
	if c := h.ed.MapCursor(); c != image.Pt(0, 1) {
		t.Fatalf("map cursor at %v, want 0,1", c)
	}
	// Shift moves a screen, and the view follows the cursor.
	vw, vh := ts.viewW, ts.viewH
	h.key(key.NameRightArrow, key.ModShift)
	h.key(key.NameDownArrow, key.ModShift)
	if c := h.ed.MapCursor(); c != image.Pt(vw, 1+vh) {
		t.Fatalf("map cursor at %v, want %d,%d", c, vw, 1+vh)
	}
	if _, _, x, y := h.ed.TileState(); x != 1 || y != 2 {
		t.Fatalf("view at %d,%d, want 1,2 (the cursor is the last cell in view)", x, y)
	}
	// End is the far corner, Home the origin.
	h.key(key.NameEnd, 0)
	if _, _, x, y := h.ed.TileState(); x != 200-vw || y != 120-vh {
		t.Fatalf("end: %d,%d, want %d,%d", x, y, 200-vw, 120-vh)
	}
	h.key(key.NameHome, 0)
	if _, _, x, y := h.ed.TileState(); x != 0 || y != 0 {
		t.Fatalf("home: %d,%d", x, y)
	}
	// [ ] choose the tile, comma and full stop the character.
	h.ed.SelectTile(1)
	h.key("]", 0)
	h.key("]", 0)
	h.key("[", 0)
	if c, tile, _, _ := h.ed.TileState(); tile != 2 || c != 0 {
		t.Fatalf("tile %d char %d", tile, c)
	}
	h.key(".", 0)
	h.key(".", 0)
	h.key(",", 0)
	if c, _, _, _ := h.ed.TileState(); c != 1 {
		t.Fatalf("char %d, want 1", c)
	}
	// The ends stop.
	for i := 0; i < 10; i++ {
		h.key("]", 0)
		h.key(".", 0)
	}
	if c, tile, _, _ := h.ed.TileState(); tile != 3 || c != 3 {
		t.Fatalf("tile %d char %d, want 3 and 3", tile, c)
	}
}

func TestMapVimKeysNeedTheOption(t *testing.T) {
	h := manyTiles(t, 1, 1, 2, 200, 120)
	ts := &h.ed.tiles
	h.click(rectPoint(ts.mapR, 2, 2))
	h.key("L", 0)
	if _, _, x, _ := h.ed.TileState(); x != 0 {
		t.Fatalf("l moved the map to %d without the Vim option", x)
	}
	h.ed.HJKL = true
	h.settle()
	h.key("L", 0)
	h.key("J", 0)
	h.key("J", 0)
	if c := h.ed.MapCursor(); c != image.Pt(1, 2) {
		t.Fatalf("map cursor at %v, want 1,2", c)
	}
	h.key("L", key.ModShift)
	if c := h.ed.MapCursor(); c.X != 1+ts.viewW {
		t.Fatalf("shift l: map cursor at %d, want %d", c.X, 1+ts.viewW)
	}
	// With the sheet clicked the keys move the character.
	h.click(rectPoint(ts.sheetR, 2, 2))
	h.key("L", 0)
	if c, _, _, _ := h.ed.TileState(); c != 1 {
		t.Fatalf("char %d, want 1", c)
	}
}

func TestMapFrameAndTypedSize(t *testing.T) {
	h := manyTiles(t, 2, 2, 2, 8, 6)
	m := h.ed.Model().(*gfx.TileMap)
	if h.ed.Frame() != 0 {
		t.Fatal("frame on by default")
	}
	h.click(mustPoint(t, h, "tmf40"))
	if h.ed.Frame() != 1 {
		t.Fatalf("frame %d, want 1", h.ed.Frame())
	}
	h.click(mustPoint(t, h, "tmf38"))
	if h.ed.Frame() != 2 {
		t.Fatalf("frame %d, want 2", h.ed.Frame())
	}
	h.click(mustPoint(t, h, "tmf38"))
	if h.ed.Frame() != 0 {
		t.Fatalf("frame %d, want 0", h.ed.Frame())
	}

	d := m.UndoDepth()
	h.ed.SetMapSize(20, 10)
	if w, hh := m.MapSize(); w != 20 || hh != 10 || m.UndoDepth() != d+1 {
		t.Fatalf("size %dx%d depth %d->%d", w, hh, d, m.UndoDepth())
	}
	h.ed.Undo()
	if w, hh := m.MapSize(); w != 8 || hh != 6 {
		t.Fatalf("undo %dx%d", w, hh)
	}
	h.ed.SetMapSize(1<<20, 1<<20)
	if w, _ := m.MapSize(); w != 8 || h.ed.Status() == "" {
		t.Fatalf("a huge map was not refused: status %q", h.ed.Status())
	}
	for in, ok := range map[string]bool{"40x25": true, " 7 X 3 ": true, "40": false, "x5": false, "0x4": false, "4x": false, "12345x1": false, "ax1": false} {
		if _, _, got := parseMapSize(in); got != ok {
			t.Errorf("parseMapSize(%q) = %v", in, got)
		}
	}
}

func TestCharsetProjectHasNoTileRows(t *testing.T) {
	ed, err := NewCharsetProject(tr(t), 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	m := ed.Model().(*gfx.TileMap)
	if m.TileSystem() || m.Mode() != gfx.TileMulti || m.Method() != gfx.ColourPerChar || m.Chars() != 1 {
		t.Fatalf("tiles %v mode %v method %d chars %d", m.TileSystem(), m.Mode(), m.Method(), m.Chars())
	}
	h := newHarness(t, m)
	if _, ok := h.ed.itemPoint("ttfh"); ok {
		t.Fatal("tile operations shown without tiles")
	}
	h.ed.FlipTile(true)
	if h.ed.Status() == "" {
		t.Fatal("a tile operation without tiles was silent")
	}
}
