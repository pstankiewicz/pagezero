package gfxed

import (
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/live"
)

func liveTiles(t *testing.T) (*harness, *gfx.TileMap, *[]live.Write) {
	t.Helper()
	m, err := gfx.NewTileMap(gfx.TileMulti, 2, 2, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetMethod(gfx.ColourPerChar); err != nil {
		t.Fatal(err)
	}
	for m.Chars() < 4 {
		if _, err := m.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		_ = m.SetCharAttr(i, byte(0x10|8+i)) // material 1, multicolour colours
	}
	m.ClearHistory()
	h := newHarness(t, m)
	var got []live.Write
	h.ed.Push = func(w []live.Write) error { got = append(got, w...); return nil }
	h.ed.ResolveAddr = func(string) (int, error) { return 0x3000, nil }
	return h, m, &got
}

func TestLiveTilesPushesDirtyCharsOnly(t *testing.T) {
	h, m, got := liveTiles(t)
	if !h.ed.canLive() {
		t.Fatal("a tile project cannot go live")
	}
	if h.ed.LiveAddr != 0x2000 {
		t.Fatalf("default address %#x, want $2000", h.ed.LiveAddr)
	}
	if err := h.ed.SetLiveAddr("chars"); err != nil {
		t.Fatal(err)
	}
	h.ed.SetLive(true)
	if !h.ed.Live || len(*got) != 1 || (*got)[0].Addr != 0x3000 || len((*got)[0].Data) != 4*8 {
		t.Fatalf("switching on: %+v", *got)
	}
	*got = nil

	// One byte of one character: one write of one byte.
	if err := h.ed.Edit(func() error { return m.CharCanvas(2, true).Set(1, 3, 2) }); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 || (*got)[0].Addr != 0x3000+2*8+3 || len((*got)[0].Data) != 1 {
		t.Fatalf("stroke: %+v", *got)
	}
	*got = nil

	// Map and tile edits, and colours that were not asked for, send nothing.
	h.ed.assign(func() error { return m.SetMapCell(1, 1, 0) })
	h.ed.assign(func() error { return m.SetCharAttr(1, 0x13) })
	h.ed.assign(func() error { return m.SetColours([5]uint8{1, 2, 3, 4, 5}) })
	if len(*got) != 0 {
		t.Fatalf("writes for the map, colours and registers: %+v", *got)
	}

	// A new character is written after the others; undo writes the bytes back.
	h.ed.AddChar()
	if len(*got) != 1 || (*got)[0].Addr != 0x3000+4*8 || len((*got)[0].Data) != 8 {
		t.Fatalf("new character: %+v", *got)
	}
	*got = nil
	h.ed.Undo()
	h.ed.Undo() // the colour registers are not sent, the stroke before is
	h.ed.Undo()
	h.ed.Undo()
	h.ed.Undo()
	var addrs []int
	for _, w := range *got {
		addrs = append(addrs, int(w.Addr))
	}
	if len(addrs) == 0 {
		t.Fatal("undoing the stroke wrote nothing")
	}
	for _, w := range *got {
		if int(w.Addr) < 0x3000 || int(w.Addr) >= 0x3000+4*8 {
			t.Fatalf("write at %#x outside the characters", w.Addr)
		}
	}

	h.ed.SetLive(false)
	*got = nil
	_ = h.ed.Edit(func() error { return m.CharCanvas(0, true).Set(0, 0, 1) })
	if len(*got) != 0 {
		t.Fatal("writes with live off")
	}
}

func TestLiveTilesColoursOnlyWhenAsked(t *testing.T) {
	h, m, got := liveTiles(t)
	_ = h.ed.SetLiveAddr("chars")
	h.ed.SetLive(true)
	*got = nil
	if h.ed.LiveColours() {
		t.Fatal("colours are on by default")
	}

	h.ed.SetLiveColours(true)
	if len(*got) != 1 || (*got)[0].Addr != live.ColourRAM || len((*got)[0].Data) != 4 {
		t.Fatalf("colours on: %+v", *got)
	}
	// Colour RAM holds the colour only, not the material of the attribute.
	if d := (*got)[0].Data; d[0] != 8 || d[3] != 11 {
		t.Fatalf("colour bytes %v", d)
	}
	*got = nil
	h.ed.assign(func() error { return m.SetCharAttr(2, 0x1F) })
	if len(*got) != 1 || (*got)[0].Addr != live.ColourRAM+2 || (*got)[0].Data[0] != 15 {
		t.Fatalf("colour edit: %+v", *got)
	}
	*got = nil
	// A change of the material only changes nothing in colour RAM.
	h.ed.assign(func() error { return m.SetCharAttr(2, 0x3F) })
	if len(*got) != 0 {
		t.Fatalf("material change wrote %+v", *got)
	}
	h.ed.SetLiveColours(false)
	h.ed.assign(func() error { return m.SetCharAttr(2, 0x31) })
	if len(*got) != 0 {
		t.Fatalf("colours off, still %+v", *got)
	}
}

func TestLiveTilesNeedsRunningSession(t *testing.T) {
	m, _ := gfx.NewTileMap(gfx.TileHires, 1, 1, 4, 4)
	h := newHarness(t, m)
	h.ed.SetLive(true)
	if h.ed.Live {
		t.Fatal("live on without a session")
	}
}

func TestSetTileSizeAsksThenChanges(t *testing.T) {
	h := manyTiles(t, 2, 2, 5, 4, 4)
	tm := h.ed.Model().(*gfx.TileMap)
	before := h.ed.tm.UndoDepth()

	h.ed.SetTileSize(1, 1)
	if w, _ := tm.TileSize(); w != 2 || !h.ed.TileSizePending() || h.ed.Status() == "" {
		t.Fatalf("first call changed the size or did not ask: %q", h.ed.Status())
	}
	h.ed.SetTileSize(1, 1)
	if w, hh := tm.TileSize(); w != 1 || hh != 1 {
		t.Fatalf("tile size %dx%d after the second call", w, hh)
	}
	if mw, mh := tm.MapSize(); mw != 8 || mh != 8 {
		t.Fatalf("map %dx%d", mw, mh)
	}
	if tm.UndoDepth() != before+1 {
		t.Fatalf("%d undo steps", tm.UndoDepth()-before)
	}
	if h.ed.TileSizePending() {
		t.Fatal("still asking")
	}

	// Another edit in between cancels the question.
	h.ed.SetTileSize(2, 2)
	other := (tm.MapCell(0, 0) + 1) % tm.Tiles()
	h.ed.assign(func() error { return tm.SetMapCell(0, 0, other) })
	h.ed.SetTileSize(2, 2)
	if w, _ := tm.TileSize(); w != 1 || !h.ed.TileSizePending() {
		t.Fatal("the question did not start again after another change")
	}

	// A size the map does not divide is refused with a reason.
	h.ed.SetTileSize(3, 3)
	if h.ed.TileSizePending() || h.ed.Status() == "" {
		t.Fatalf("3x3 on an 8x8 map: %q", h.ed.Status())
	}
	if !h.ed.Undo() {
		t.Fatal("undo")
	}
}

func TestImportPictureIsOneStepAndSelectsStart(t *testing.T) {
	h := manyTiles(t, 2, 2, 3, 6, 6)
	tm := h.ed.Model().(*gfx.TileMap)
	pic := make([]uint8, 32*32)
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if (x/8+y/8)%2 == 0 {
				pic[y*32+x] = 1
			}
		}
	}
	before := tm.UndoDepth()
	rep, err := h.ed.ImportPicture(pic, 32, 32, gfx.TileImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if tm.UndoDepth() != before+1 || tm.Chars() != rep.Chars {
		t.Fatalf("%d steps, %d chars, %+v", tm.UndoDepth()-before, tm.Chars(), rep)
	}
	if h.ed.Status() == "" {
		t.Fatal("no summary")
	}
	h.frame()
	if !h.ed.Undo() || tm.Tiles() != 3 {
		t.Fatal("undo did not give the old project back")
	}
	if _, err := h.ed.ImportPicture(pic, 31, 32, gfx.TileImportOptions{}); err == nil {
		t.Fatal("a picture of the wrong size was imported")
	}
}
