package gfx

import (
	"math/rand"
	"testing"
)

// synthPicture makes a 320x200 picture of motifs repeated on a background:
// every 16x16 block shows one of a few small patterns.
func synthPicture(multi bool, fg [3]uint8) []uint8 {
	const w, h = 320, 200
	pix := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bx, by := x/16, y/16
			var v uint8 // background 0
			px, py := x%16, y%16
			if multi {
				px &^= 1
			}
			switch (bx + 2*by) % 4 {
			case 1:
				if (px+py)%8 < 3 {
					v = fg[0]
				}
			case 2:
				if px >= 4 && px < 12 && py >= 4 && py < 12 {
					v = fg[1]
				}
			case 3:
				if (px/4+py/4)%2 == 0 {
					v = fg[2]
				}
			}
			pix[y*w+x] = v
		}
	}
	return pix
}

func shownMap(t *TileMap, w, h int) []uint8 {
	mw, mh := t.MapSize()
	pix, pw, _ := t.RenderMap(0, 0, mw, mh)
	out := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		copy(out[y*w:(y+1)*w], pix[y*pw:y*pw+w])
	}
	return out
}

func sameImage(t *testing.T, got, want []uint8) {
	t.Helper()
	bad := 0
	for i := range want {
		if got[i] != want[i] {
			bad++
		}
	}
	if bad > 0 {
		t.Fatalf("%d of %d pixels differ", bad, len(want))
	}
}

func TestImportHiresPerChar(t *testing.T) {
	m, err := NewTileMap(TileHires, 2, 2, 20, 13)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetMethod(ColourPerChar); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	pic := synthPicture(false, [3]uint8{1, 5, 10})
	before := m.UndoDepth()
	rep, err := m.ImportPicture(pic, 320, 200, TileImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if m.UndoDepth() != before+1 {
		t.Fatalf("%d undo steps, want one", m.UndoDepth()-before)
	}
	if rep.Over || rep.Chars > 40 || rep.MapW != 20 || rep.MapH != 13 {
		t.Fatalf("report %+v", rep)
	}
	if m.Chars() != rep.Chars || m.Tiles() != rep.Tiles {
		t.Fatalf("project has %d chars %d tiles, report %+v", m.Chars(), m.Tiles(), rep)
	}
	if m.Mode() != TileHires {
		t.Fatal("mode")
	}
	sameImage(t, shownMap(m, 320, 200), pic)
	// Everything that repeats is kept once: far fewer tiles than map cells.
	if rep.Tiles >= 20*13/4 {
		t.Fatalf("%d tiles for 260 map cells: no dedupe", rep.Tiles)
	}
	if !m.Undo() {
		t.Fatal("undo")
	}
	if w, h := m.MapSize(); w != 20 || h != 13 || m.Chars() != 1 || m.Tiles() != 1 {
		t.Fatalf("after undo %dx%d, %d chars, %d tiles", w, h, m.Chars(), m.Tiles())
	}
	if !m.Redo() || m.Chars() != rep.Chars {
		t.Fatal("redo")
	}
}

func TestImportMulticolourMethods(t *testing.T) {
	for _, method := range []int{ColourGlobal, ColourPerTile, ColourPerChar} {
		m, _ := NewTileMap(TileHires, 2, 2, 5, 5)
		if err := m.SetMethod(method); err != nil {
			t.Fatal(err)
		}
		m.ClearHistory()
		// Background 0 and the two colours that most pixels have are the
		// project colours; the third must be 0-7 to be the character's own.
		pic := synthPicture(true, [3]uint8{2, 7, 5})
		rep, err := m.ImportPicture(pic, 320, 200, TileImportOptions{Multi: true})
		if err != nil {
			t.Fatalf("method %d: %v", method, err)
		}
		if m.Mode() != TileMulti {
			t.Fatalf("method %d: mode %d", method, m.Mode())
		}
		if w, h := m.MapSize(); w != 20 || h != 13 {
			t.Fatalf("method %d: map %dx%d", method, w, h)
		}
		if method == ColourPerChar || method == ColourPerTile {
			sameImage(t, shownMap(m, 320, 200), pic)
		}
		if rep.Over {
			t.Fatalf("method %d: %+v", method, rep)
		}
	}
}

func TestImportHiresGlobalAndPerTile(t *testing.T) {
	for _, method := range []int{ColourGlobal, ColourPerTile} {
		m, _ := NewTileMap(TileHires, 4, 4, 5, 5)
		if err := m.SetMethod(method); err != nil {
			t.Fatal(err)
		}
		m.ClearHistory()
		fg := uint8(1)
		pic := synthPicture(false, [3]uint8{fg, fg, fg})
		if _, err := m.ImportPicture(pic, 320, 200, TileImportOptions{}); err != nil {
			t.Fatal(err)
		}
		sameImage(t, shownMap(m, 320, 200), pic)
		if method == ColourGlobal && m.Colours()[TileChar] != fg {
			t.Fatalf("global colour %d", m.Colours()[TileChar])
		}
	}
}

func TestImportPerTileKeepsDifferentTileColours(t *testing.T) {
	m, _ := NewTileMap(TileHires, 2, 2, 5, 5)
	if err := m.SetMethod(ColourPerTile); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	// The same shape in two colours is two tiles of the same characters.
	pic := make([]uint8, 32*16)
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			if (x%16)/4%2 == 0 && y/4%2 == 0 {
				pic[y*32+x] = 1 + uint8(x/16)*4 // 1 and 5
			}
		}
	}
	rep, err := m.ImportPicture(pic, 32, 16, TileImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Tiles != 2 || rep.MapW != 2 || rep.MapH != 1 {
		t.Fatalf("report %+v", rep)
	}
	if m.TileColour(0) == m.TileColour(1) {
		t.Fatal("both tiles have one colour")
	}
	sameImage(t, shownMap(m, 32, 16), pic)
}

func TestImportReportsMoreThan256Chars(t *testing.T) {
	m, _ := NewTileMap(TileHires, 1, 1, 5, 5)
	if err := m.SetMethod(ColourPerChar); err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(3))
	pic := make([]uint8, 320*200)
	for i := range pic {
		pic[i] = uint8(r.Intn(2))
	}
	rep, err := m.ImportPicture(pic, 320, 200, TileImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Over || rep.Chars <= 256 || rep.CharLimit != 256 {
		t.Fatalf("report %+v", rep)
	}
	if m.Chars() != rep.Chars {
		t.Fatal("the characters were cut")
	}
}

func TestImportWithoutTilesFillsMapWithChars(t *testing.T) {
	m, _ := NewTileMap(TileMulti, 0, 0, 10, 10)
	if err := m.SetMethod(ColourPerChar); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	pic := synthPicture(true, [3]uint8{2, 7, 5})
	rep, err := m.ImportPicture(pic, 320, 200, TileImportOptions{Multi: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Tiles != 0 || rep.MapW != 40 || rep.MapH != 25 || m.TileSystem() {
		t.Fatalf("report %+v", rep)
	}
	sameImage(t, shownMap(m, 320, 200), pic)
}

func TestImportRefusedChangesNothing(t *testing.T) {
	d := TileMapData{Version: 4, Method: ColourPerChar, TileSystem: true, TileW: 2, TileH: 2,
		Colours: [5]byte{6, 2, 7, 0, 1}, Chars: make([]byte, 8), CharAttr: []byte{0},
		Tiles: make([]byte, 8), CellAttr: make([]byte, 4), MapW: 2, MapH: 2, Map: make([]byte, 8)}
	m := NewTileMapEmpty()
	if err := m.Load(d); err != nil {
		t.Fatal(err)
	}
	before := m.Data()
	if _, err := m.ImportPicture(make([]uint8, 64), 8, 8, TileImportOptions{}); err == nil {
		t.Fatal("colour per tile cell was imported")
	}
	if _, err := m.ImportPicture(make([]uint8, 63), 8, 8, TileImportOptions{}); err == nil {
		t.Fatal("a short picture was imported")
	}
	after := m.Data()
	if string(before.Chars) != string(after.Chars) || before.MapW != after.MapW || m.UndoDepth() != 0 {
		t.Fatal("a refused import changed the project")
	}
}

func TestImportTooManyTilesForOldVersionIsRolledBack(t *testing.T) {
	d := TileMapData{Version: 4, Method: ColourGlobal, TileSystem: true, TileW: 1, TileH: 1,
		Colours: [5]byte{6, 2, 7, 0, 1}, Chars: make([]byte, 8), CharAttr: []byte{0},
		Tiles: make([]byte, 2), CellAttr: make([]byte, 1), MapW: 1, MapH: 1, Map: make([]byte, 2)}
	m := NewTileMapEmpty()
	if err := m.Load(d); err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(9))
	pic := make([]uint8, 320*200)
	for i := range pic {
		pic[i] = uint8(r.Intn(2))
	}
	if _, err := m.ImportPicture(pic, 320, 200, TileImportOptions{}); err == nil {
		t.Fatal("more than 256 tiles in version 4")
	}
	if m.Chars() != 1 || m.Tiles() != 1 || m.UndoDepth() != 0 {
		t.Fatal("the failed import left changes")
	}
}
