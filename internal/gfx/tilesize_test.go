package gfx

import (
	"testing"
)

func importedProject(t *testing.T, tw, th, method int) (*TileMap, []uint8) {
	t.Helper()
	m, err := NewTileMap(TileHires, tw, th, 5, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetMethod(method); err != nil {
		t.Fatal(err)
	}
	pic := synthPicture(false, [3]uint8{1, 5, 10})[:320*192]
	if _, err := m.ImportPicture(pic, 320, 192, TileImportOptions{}); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	return m, pic
}

func TestTileSizeSplitAndGroup(t *testing.T) {
	m, pic := importedProject(t, 2, 2, ColourPerChar)
	oldTiles := m.Tiles()

	rep, err := m.PlanTileSize(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if m.UndoDepth() != 0 || m.Tiles() != oldTiles {
		t.Fatal("the plan changed the project")
	}
	if rep.MapW != 40 || rep.MapH != 24 || rep.OldTiles != oldTiles {
		t.Fatalf("plan %+v", rep)
	}

	rep, err = m.ChangeTileSize(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if m.UndoDepth() != 1 {
		t.Fatalf("%d undo steps", m.UndoDepth())
	}
	if w, h := m.TileSize(); w != 1 || h != 1 {
		t.Fatalf("tile size %dx%d", w, h)
	}
	// 1x1 tiles are the characters that are used: the tiles are the same
	// as the characters, each once.
	if rep.Tiles > m.Chars() || m.Tiles() != rep.Tiles {
		t.Fatalf("%+v, %d chars, %d tiles", rep, m.Chars(), m.Tiles())
	}
	sameImage(t, shownMap(m, 320, 192), pic)

	// Back to 2x2: grouped, and the same tiles kept once.
	if _, err := m.ChangeTileSize(2, 2); err != nil {
		t.Fatal(err)
	}
	if m.Tiles() != oldTiles {
		t.Fatalf("%d tiles after the round trip, were %d", m.Tiles(), oldTiles)
	}
	sameImage(t, shownMap(m, 320, 192), pic)

	// Undo goes back one step at a time.
	if !m.Undo() {
		t.Fatal("undo")
	}
	if w, _ := m.TileSize(); w != 1 {
		t.Fatal("undo did not restore the tile size")
	}
	if !m.Undo() {
		t.Fatal("undo 2")
	}
	if w, _ := m.TileSize(); w != 2 || m.Tiles() != oldTiles {
		t.Fatal("undo did not restore the project")
	}
	sameImage(t, shownMap(m, 320, 192), pic)
}

func TestTileSizeRefusesWhatDoesNotDivide(t *testing.T) {
	m, _ := NewTileMap(TileHires, 1, 1, 5, 5)
	if _, err := m.ChangeTileSize(2, 2); err == nil {
		t.Fatal("5x5 characters grouped by 2")
	}
	if _, err := m.ChangeTileSize(1, 1); err == nil {
		t.Fatal("the same size was accepted")
	}
	if _, err := m.ChangeTileSize(0, 1); err == nil {
		t.Fatal("size 0 accepted")
	}
	if m.UndoDepth() != 0 {
		t.Fatal("a refusal made an undo step")
	}
	cs, _ := NewTileMap(TileMulti, 0, 0, 4, 4)
	if _, err := cs.ChangeTileSize(2, 2); err == nil {
		t.Fatal("a project without tiles got a tile size")
	}
}

func TestTileSizeKeepsTileColourOfSplitTiles(t *testing.T) {
	m, err := NewTileMap(TileHires, 2, 2, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetMethod(ColourPerTile); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddTile(); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddChar(); err != nil {
		t.Fatal(err)
	}
	if err := m.SetGlyph(1, [8]byte{0xFF, 0, 0xFF, 0, 0xFF, 0, 0xFF, 0}); err != nil {
		t.Fatal(err)
	}
	_ = m.SetTileCell(1, 0, 0, 1)
	_ = m.SetTileColour(0, 3)
	_ = m.SetTileColour(1, 7)
	_ = m.SetTileTag(1, 9)
	_ = m.SetMapCell(0, 0, 0)
	_ = m.SetMapCell(1, 0, 1)
	m.ClearHistory()
	want := shownMap(m, 32, 16)

	if _, err := m.ChangeTileSize(1, 1); err != nil {
		t.Fatal(err)
	}
	sameImage(t, shownMap(m, 32, 16), want)

	// Grouping tiles of two colours into one tile cannot keep the picture.
	m2, _ := NewTileMap(TileHires, 1, 1, 2, 2)
	_ = m2.SetMethod(ColourPerTile)
	_, _ = m2.AddTile()
	_ = m2.SetTileColour(1, 5)
	_ = m2.SetMapCell(1, 0, 1)
	m2.ClearHistory()
	if _, err := m2.ChangeTileSize(2, 2); err == nil {
		t.Fatal("tiles of two colours were grouped")
	}
	if m2.UndoDepth() != 0 || m2.Tiles() != 2 {
		t.Fatal("the refusal changed the project")
	}
}

func TestTileSizeDropsUnusedTilesAndTakesTagAndName(t *testing.T) {
	m, _ := NewTileMap(TileHires, 1, 1, 2, 2)
	for i := 0; i < 3; i++ {
		if _, err := m.AddTile(); err != nil {
			t.Fatal(err)
		}
	}
	_ = m.SetTileTag(2, 7)
	_ = m.SetTileName(2, "wall")
	_ = m.SetMapCell(0, 0, 2)
	_ = m.SetMapCell(1, 0, 2)
	_ = m.SetMapCell(0, 1, 2)
	_ = m.SetMapCell(1, 1, 2)
	m.ClearHistory()
	rep, err := m.ChangeTileSize(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Tiles != 1 || rep.Dropped != 3 || rep.MapW != 1 || rep.MapH != 1 {
		t.Fatalf("report %+v", rep)
	}
	if m.TileTag(0) != 7 || m.TileName(0) != "wall" {
		t.Fatalf("tag %d name %q", m.TileTag(0), m.TileName(0))
	}
}
