package gfx

import (
	"bytes"
	"testing"
)

func newTM(t *testing.T, mode TileMode, tw, th, mw, mh int) *TileMap {
	t.Helper()
	m, err := NewTileMap(mode, tw, th, mw, mh)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTileMapNewAndLimits(t *testing.T) {
	m := newTM(t, TileHires, 2, 3, 4, 5)
	if m.Chars() != 1 || m.Tiles() != 1 || m.Version() != 7 {
		t.Errorf("chars %d tiles %d version %d", m.Chars(), m.Tiles(), m.Version())
	}
	if w, h := m.TileSize(); w != 2 || h != 3 {
		t.Errorf("tile %dx%d", w, h)
	}
	for _, c := range [][4]int{{0, 0, 0, 1}, {1, 1, 1, 0}, {1, 1, 4096, 4096}, {300, 1, 1, 1}} {
		if _, err := NewTileMap(TileHires, c[0], 1, c[2], c[3]); err == nil && c[3] != 1 {
			t.Errorf("accepted %v", c)
		}
	}
	if _, err := NewTileMap(TileECM+1, 1, 1, 1, 1); err == nil {
		t.Error("mode 3")
	}
	// no tile system: the map names characters
	n := newTM(t, TileMulti, 0, 0, 3, 3)
	if n.TileSystem() || n.MapLimit() != 1 {
		t.Errorf("tile system %v limit %d", n.TileSystem(), n.MapLimit())
	}
	if _, err := n.AddTile(); err == nil {
		t.Error("tile added without a tile system")
	}
	if err := n.SetMethod(ColourPerTile); err == nil {
		t.Error("per-tile colours without tiles")
	}
}

func TestTileMapEditUndo(t *testing.T) {
	m := newTM(t, TileHires, 2, 2, 3, 3)
	c1, _ := m.AddChar()
	t1, _ := m.AddTile()
	if c1 != 1 || t1 != 1 {
		t.Fatalf("new char %d tile %d", c1, t1)
	}
	if err := m.SetTileCell(1, 1, 1, c1); err != nil {
		t.Fatal(err)
	}
	if err := m.SetMapCell(2, 2, t1); err != nil {
		t.Fatal(err)
	}
	if err := m.SetMapCell(0, 0, 2); err == nil {
		t.Error("map cell named a tile that does not exist")
	}
	if err := m.SetTileCell(0, 0, 0, 5); err == nil {
		t.Error("tile cell named a character that does not exist")
	}
	if m.TileCell(1, 1, 1) != 1 || m.MapCell(2, 2) != 1 {
		t.Fatal("edits lost")
	}
	// undo everything, step by step, and redo again
	steps := m.UndoDepth()
	for i := 0; i < steps; i++ {
		if !m.Undo() {
			t.Fatalf("undo %d", i)
		}
	}
	if m.Chars() != 1 || m.Tiles() != 1 || m.MapCell(2, 2) != 0 {
		t.Errorf("after undo: %d chars %d tiles", m.Chars(), m.Tiles())
	}
	for i := 0; i < steps; i++ {
		if !m.Redo() {
			t.Fatalf("redo %d", i)
		}
	}
	if m.Chars() != 2 || m.Tiles() != 2 || m.TileCell(1, 1, 1) != 1 || m.MapCell(2, 2) != 1 {
		t.Errorf("after redo")
	}
}

func TestTileMapDeleteRemaps(t *testing.T) {
	m := newTM(t, TileHires, 1, 1, 4, 1)
	for i := 0; i < 3; i++ {
		_, _ = m.AddChar()
		_, _ = m.AddTile()
		_ = m.SetTileCell(i+1, 0, 0, i+1)
	}
	for x := 0; x < 4; x++ {
		_ = m.SetMapCell(x, 0, x) // tiles 0-3
	}
	if err := m.DeleteTile(1); err != nil {
		t.Fatal(err)
	}
	want := []int{0, 0, 1, 2}
	for x, w := range want {
		if m.MapCell(x, 0) != w {
			t.Errorf("map cell %d is %d, want %d", x, m.MapCell(x, 0), w)
		}
	}
	if m.Tiles() != 3 || m.TileCell(1, 0, 0) != 2 {
		t.Errorf("tiles %d, tile 1 shows %d", m.Tiles(), m.TileCell(1, 0, 0))
	}
	if err := m.DeleteChar(2); err != nil {
		t.Fatal(err)
	}
	if m.TileCell(1, 0, 0) != 0 || m.TileCell(2, 0, 0) != 2 {
		t.Errorf("after deleting char 2: %d %d", m.TileCell(1, 0, 0), m.TileCell(2, 0, 0))
	}
	m.Undo()
	if m.TileCell(1, 0, 0) != 2 || m.Chars() != 4 {
		t.Error("undo of the delete")
	}
	for m.Tiles() > 1 {
		_ = m.DeleteTile(0)
	}
	if err := m.DeleteTile(0); err == nil {
		t.Error("the last tile was deleted")
	}
}

func TestTileMapResizeAndNames(t *testing.T) {
	m := newTM(t, TileHires, 1, 1, 2, 2)
	_, _ = m.AddTile()
	_ = m.SetMapCell(1, 1, 1)
	if err := m.ResizeMap(3, 1); err != nil {
		t.Fatal(err)
	}
	if w, h := m.MapSize(); w != 3 || h != 1 || m.MapCell(1, 0) != 0 {
		t.Errorf("resize %dx%d", w, h)
	}
	m.Undo()
	if w, h := m.MapSize(); w != 2 || h != 2 || m.MapCell(1, 1) != 1 {
		t.Errorf("undo resize %dx%d", w, h)
	}
	if m.ResizeMap(0, 1) == nil || m.ResizeMap(1<<12, 1<<12) == nil {
		t.Error("map size limits")
	}
	if err := m.SetTileName(1, "wall"); err != nil || m.TileName(1) != "wall" || m.TileName(0) != "" {
		t.Errorf("name %q %v", m.TileName(1), err)
	}
	for _, bad := range []string{string(make([]byte, 33)), "a\x00b", "é"} {
		if m.SetTileName(0, bad) == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	if err := m.DeleteTile(0); err != nil || m.TileName(0) != "wall" {
		t.Errorf("name after delete %q %v", m.TileName(0), err)
	}
}

func TestTileMapRender(t *testing.T) {
	// hires: pixel 1 is the character colour, 0 the background
	m := newTM(t, TileHires, 1, 1, 1, 1)
	_ = m.SetColours([5]uint8{6, 2, 3, 0, 14})
	_ = m.SetGlyph(0, [8]byte{0x80, 0x01, 0, 0, 0, 0, 0, 0xFF})
	pix, w, h := m.RenderMap(0, 0, 1, 1)
	if w != 8 || h != 8 || pix[0] != 14 || pix[1] != 6 || pix[8+7] != 14 || pix[7*8+3] != 14 {
		t.Errorf("hires render %v", pix[:16])
	}
	// multicolour: colour 8-15 makes a cell multicolour; below it stays hires
	mc := newTM(t, TileMulti, 1, 1, 1, 1)
	_ = mc.SetColours([5]uint8{6, 2, 3, 0, 9})
	_ = mc.SetGlyph(0, [8]byte{0x1B, 0, 0, 0, 0, 0, 0, 0}) // 00 01 10 11
	pix, _, _ = mc.RenderMap(0, 0, 1, 1)
	want := []uint8{6, 6, 2, 2, 3, 3, 1, 1} // pen 3 is the colour & 7
	if !bytes.Equal(pix[:8], want) {
		t.Errorf("multicolour row %v, want %v", pix[:8], want)
	}
	_ = mc.SetColours([5]uint8{6, 2, 3, 0, 5})
	pix, _, _ = mc.RenderMap(0, 0, 1, 1)
	if pix[0] != 6 || pix[3] != 5 && pix[3] != 6 {
		t.Errorf("hires cell in multicolour mode %v", pix[:8])
	}
	// ECM: the top two bits of the character pick the background
	e := newTM(t, TileECM, 0, 0, 1, 1)
	_ = e.SetColours([5]uint8{1, 2, 3, 4, 7})
	_ = e.SetGlyph(0, [8]byte{0xF0})
	if got := e.RenderChar(0, 7); got[0] != 7 || got[7] != 1 {
		t.Errorf("ecm bg0 %v", got[:8])
	}
	if got := e.RenderChar(0x80, 7); got[0] != 7 || got[7] != 3 {
		t.Errorf("ecm bg2 %v", got[:8])
	}
	// per-tile colour
	p := newTM(t, TileHires, 1, 1, 1, 1)
	_ = p.SetGlyph(0, [8]byte{0xFF})
	_ = p.SetMethod(ColourPerTile)
	_ = p.SetTileColour(0, 11)
	if pix, _, _ := p.RenderMap(0, 0, 1, 1); pix[0] != 11 {
		t.Errorf("per-tile colour %d", pix[0])
	}
	// per-char colour
	_ = p.SetMethod(ColourPerChar)
	_ = p.SetCharAttr(0, 0x35)
	if pix, _, _ := p.RenderMap(0, 0, 1, 1); pix[0] != 5 {
		t.Errorf("per-char colour %d", pix[0])
	}
	// a map cell outside the project draws nothing, and a region beyond the map is blank
	if pix, w, h := p.RenderMap(0, 0, 2, 2); len(pix) != w*h || pix[8] != 0 {
		t.Errorf("beyond the map: %d", pix[8])
	}
}

func TestTileMapCharCanvas(t *testing.T) {
	m := newTM(t, TileHires, 1, 1, 1, 1)
	hi := m.CharCanvas(0, false)
	if err := hi.Set(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if err := hi.Set(8, 0, 1); err == nil {
		t.Error("pixel outside")
	}
	if err := hi.Set(1, 1, 2); err == nil {
		t.Error("pen 2 in hires")
	}
	if m.Glyph(0)[0] != 0x80 {
		t.Errorf("glyph %02X", m.Glyph(0)[0])
	}
	mc := m.CharCanvas(0, true)
	if w, _ := mc.Size(); w != 4 || mc.PixelW() != 2 {
		t.Error("multicolour canvas size")
	}
	_ = mc.Set(1, 2, 3)
	if m.Glyph(0)[2] != 0x30 || mc.At(1, 2) != 3 {
		t.Errorf("mc pixel %02X", m.Glyph(0)[2])
	}
	m.Undo()
	if m.Glyph(0)[2] != 0 {
		t.Error("undo of a pixel")
	}
}

func TestTileMapBinExports(t *testing.T) {
	m := newTM(t, TileHires, 2, 1, 2, 1)
	_, _ = m.AddChar()
	_, _ = m.AddTile()
	_ = m.SetTileCell(1, 0, 0, 1)
	_ = m.SetTileCell(1, 1, 0, 1)
	_ = m.SetMapCell(1, 0, 1)
	if !bytes.Equal(m.TilesBin(), []byte{0, 0, 1, 1}) || !bytes.Equal(m.MapBin(), []byte{0, 1}) {
		t.Errorf("tiles %v map %v", m.TilesBin(), m.MapBin())
	}
	if len(m.CharsBin()) != 16 || len(m.AttribsBin()) != 2 {
		t.Error("chars and attribs")
	}
	for i := 0; i < 300; i++ {
		_, _ = m.AddChar()
	}
	if len(m.TilesBin()) != 8 {
		t.Errorf("with more than 256 characters the tiles are 16 bit: %d bytes", len(m.TilesBin()))
	}
}
