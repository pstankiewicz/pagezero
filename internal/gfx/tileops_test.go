package gfx

import (
	"errors"
	"testing"
)

// opsMap makes a project with tiles of w x h cells, characters 0..n-1 with
// asymmetric glyphs, and tile 0 holding 0,1,2,... row by row.
func opsMap(t *testing.T, w, h, n int) *TileMap {
	t.Helper()
	m, err := NewTileMap(TileHires, w, h, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	for m.Chars() < n {
		if _, err := m.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < n; i++ {
		g := [8]byte{byte(0x80 >> (i % 8)), 0x01, 0x03, 0, 0, 0, 0, byte(i + 1)}
		if err := m.SetGlyph(i, g); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < w*h; i++ {
		if err := m.SetTileCell(0, i%w, i/w, i%n); err != nil {
			t.Fatal(err)
		}
	}
	m.ClearHistory()
	return m
}

func cells(m *TileMap, tile int) []int {
	w, h := m.TileSize()
	var out []int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out = append(out, m.TileCell(tile, x, y))
		}
	}
	return out
}

func same(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTileFlipCellsOnly(t *testing.T) {
	m := opsMap(t, 3, 2, 6)
	if n, err := m.FlipTiles(0, 0, true, false); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if got := cells(m, 0); !same(got, []int{2, 1, 0, 5, 4, 3}) {
		t.Fatalf("flip h %v", got)
	}
	if m.UndoDepth() != 1 {
		t.Fatalf("undo depth %d", m.UndoDepth())
	}
	if _, err := m.FlipTiles(0, 0, false, false); err != nil {
		t.Fatal(err)
	}
	if got := cells(m, 0); !same(got, []int{5, 4, 3, 2, 1, 0}) {
		t.Fatalf("flip v %v", got)
	}
	m.Undo()
	m.Undo()
	if got := cells(m, 0); !same(got, []int{0, 1, 2, 3, 4, 5}) {
		t.Fatalf("undo %v", got)
	}
}

func TestTileRotate(t *testing.T) {
	m := opsMap(t, 2, 2, 4)
	if _, err := m.RotateTiles(0, 0, true, false); err != nil {
		t.Fatal(err)
	}
	// 0 1 / 2 3 turned clockwise is 2 0 / 3 1.
	if got := cells(m, 0); !same(got, []int{2, 0, 3, 1}) {
		t.Fatalf("cw %v", got)
	}
	if _, err := m.RotateTiles(0, 0, false, false); err != nil {
		t.Fatal(err)
	}
	if got := cells(m, 0); !same(got, []int{0, 1, 2, 3}) {
		t.Fatalf("ccw %v", got)
	}
	for _, sz := range [][2]int{{2, 1}, {1, 2}} {
		r := opsMap(t, sz[0], sz[1], 2)
		_, err := r.RotateTiles(0, 0, true, false)
		var ce *ConstraintError
		if !errors.As(err, &ce) || ce.Key != "gfx_rule_tm_rot_square" {
			t.Fatalf("%v: %v", sz, err)
		}
		if r.UndoDepth() != 0 {
			t.Fatal("refused rotate left a step")
		}
	}
}

func TestTileFlipWithCharsAddsAndReuses(t *testing.T) {
	m := opsMap(t, 2, 1, 2)
	g0 := m.Glyph(0)
	n, err := m.FlipTiles(0, 0, true, true)
	if err != nil || n != 2 {
		t.Fatalf("added %d, %v", n, err)
	}
	// Cells swapped and each shows the mirrored picture.
	if m.TileCell(0, 0, 0) != 2 || m.TileCell(0, 1, 0) != 3 {
		t.Fatalf("cells %v", cells(m, 0))
	}
	if m.Glyph(2) != glyphFlipHOf(m.Glyph(1)) || m.Glyph(3) != glyphFlipHOf(g0) {
		t.Fatal("glyphs not mirrored")
	}
	if m.UndoDepth() != 1 {
		t.Fatalf("undo depth %d", m.UndoDepth())
	}
	// Doing it again finds the originals and adds nothing.
	n, err = m.FlipTiles(0, 0, true, true)
	if err != nil || n != 0 || m.Chars() != 4 {
		t.Fatalf("again: added %d chars %d %v", n, m.Chars(), err)
	}
	if got := cells(m, 0); !same(got, []int{0, 1}) {
		t.Fatalf("round trip %v", got)
	}
	m.Undo()
	m.Undo()
	if m.Chars() != 2 {
		t.Fatalf("undo left %d chars", m.Chars())
	}
}

func glyphFlipHOf(g [8]byte) [8]byte { o, _ := glyphFlipH(g, false); return o }

func TestTileFlipSymmetricCharStays(t *testing.T) {
	m := opsMap(t, 2, 1, 1)
	if err := m.SetGlyph(0, [8]byte{0x18, 0x18}); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	if n, err := m.FlipTiles(0, 0, true, true); err != nil || n != 0 || m.Chars() != 1 {
		t.Fatal(n, err, m.Chars())
	}
}

func TestTileRotateChars(t *testing.T) {
	m := opsMap(t, 2, 2, 4)
	n, err := m.RotateTiles(0, 0, true, true)
	if err != nil || n != 4 {
		t.Fatalf("added %d, %v", n, err)
	}
	// Four clockwise turns bring every character back.
	for i := 0; i < 3; i++ {
		if _, err := m.RotateTiles(0, 0, true, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := cells(m, 0); !same(got, []int{0, 1, 2, 3}) {
		t.Fatalf("four turns %v", got)
	}
	// Rotating a glyph: top row 0x80 (pixel at top left) turns to the top
	// right pixel clockwise.
	g, _ := glyphRotate(true)([8]byte{0x80}, false)
	if g[0] != 0x01 {
		t.Fatalf("rotated %x", g)
	}
}

func TestTileRotateMultiCharsRefused(t *testing.T) {
	m := opsMap(t, 2, 2, 2)
	if err := m.SetMode(TileMulti); err != nil {
		t.Fatal(err)
	}
	if err := m.SetColours([5]uint8{6, 2, 7, 0, 9}); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	_, err := m.RotateTiles(0, 0, true, true)
	var ce *ConstraintError
	if !errors.As(err, &ce) || ce.Key != "gfx_rule_tm_rot_multi" || m.UndoDepth() != 0 || m.Chars() != 2 {
		t.Fatalf("%v depth %d chars %d", err, m.UndoDepth(), m.Chars())
	}
	// Flipping multicolour characters swaps the pixel pairs.
	if _, err := m.FlipTiles(0, 0, true, true); err != nil {
		t.Fatal(err)
	}
	if reversePairs(0xE4) != 0x1B || reverseBits(0x01) != 0x80 {
		t.Fatal("bit helpers")
	}
}

func TestTileFlipCharLimit(t *testing.T) {
	// ECM mode keeps 64 glyphs: with all of them present and none mirrored,
	// the flip has no room.
	m := opsMap(t, 2, 1, 64)
	if err := m.SetMode(TileECM); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	before := cells(m, 0)
	_, err := m.FlipTiles(0, 0, true, true)
	var ce *ConstraintError
	if !errors.As(err, &ce) || ce.Key != "gfx_rule_tm_char_limit" {
		t.Fatalf("err %v", err)
	}
	if m.Chars() != 64 || !same(cells(m, 0), before) || m.UndoDepth() != 0 {
		t.Fatalf("a refused flip changed the project: %d chars, depth %d", m.Chars(), m.UndoDepth())
	}
}

func TestTileFlipRangeAndCellAttrs(t *testing.T) {
	m := opsMap(t, 2, 1, 4)
	if _, err := m.AddTile(); err != nil {
		t.Fatal(err)
	}
	if err := m.SetTileCell(1, 0, 0, 2); err != nil {
		t.Fatal(err)
	}
	if err := m.SetTileCell(1, 1, 0, 3); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	if _, err := m.FlipTiles(0, 1, true, false); err != nil {
		t.Fatal(err)
	}
	if m.UndoDepth() != 1 || !same(cells(m, 0), []int{1, 0}) || !same(cells(m, 1), []int{3, 2}) {
		t.Fatalf("range: %v %v depth %d", cells(m, 0), cells(m, 1), m.UndoDepth())
	}
	if _, err := m.FlipTiles(0, 5, true, false); !errors.Is(err, ErrRange) {
		t.Fatalf("out of range: %v", err)
	}
}

func TestTileCopyPasteDuplicate(t *testing.T) {
	m := opsMap(t, 2, 2, 4)
	if err := m.SetTileColour(0, 5); err != nil {
		t.Fatal(err)
	}
	if err := m.SetTileTag(0, 9); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	c, err := m.TileContent(0)
	if err != nil {
		t.Fatal(err)
	}
	n, err := m.AddTile()
	if err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	if err := m.SetTileContent(n, c); err != nil {
		t.Fatal(err)
	}
	if m.UndoDepth() != 1 || !same(cells(m, n), []int{0, 1, 2, 3}) || m.TileColour(n) != 5 || m.TileTag(n) != 9 {
		t.Fatalf("paste: %v depth %d", cells(m, n), m.UndoDepth())
	}
	m.Undo()
	if !same(cells(m, n), []int{0, 0, 0, 0}) {
		t.Fatal("paste not undone")
	}
	c.W = 3
	if err := m.SetTileContent(n, c); !errors.Is(err, ErrRange) {
		t.Fatalf("wrong size: %v", err)
	}

	m.ClearHistory()
	first, err := m.DuplicateTiles(0, 0)
	if err != nil || first != 2 || m.Tiles() != 3 || m.UndoDepth() != 1 {
		t.Fatalf("dup: %d %v tiles %d depth %d", first, err, m.Tiles(), m.UndoDepth())
	}
	if !same(cells(m, 2), []int{0, 1, 2, 3}) || m.TileColour(2) != 5 || m.TileTag(2) != 9 {
		t.Fatalf("copy %v", cells(m, 2))
	}
	m.Undo()
	if m.Tiles() != 2 {
		t.Fatalf("undo left %d tiles", m.Tiles())
	}
}

func TestTileOpsNeedTiles(t *testing.T) {
	m, err := NewTileMap(TileHires, 0, 0, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.FlipTiles(0, 0, true, false); !errors.Is(err, ErrRange) {
		t.Fatal(err)
	}
	if _, err := m.DuplicateTiles(0, 0); !errors.Is(err, ErrRange) {
		t.Fatal(err)
	}
	if _, err := m.TileContent(0); !errors.Is(err, ErrRange) {
		t.Fatal(err)
	}
}
