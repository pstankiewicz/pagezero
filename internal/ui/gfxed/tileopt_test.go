package gfxed

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/i18n"
)

// messy makes a tile project with a duplicate character, an unused character,
// a duplicate tile and an unused tile.
func messy(t *testing.T) *harness {
	t.Helper()
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 6, 4)
	if err != nil {
		t.Fatal(err)
	}
	for m.Chars() < 5 {
		_, _ = m.AddChar()
	}
	for i := 0; i < 5; i++ {
		_ = m.SetGlyph(i, [8]byte{byte(i + 1), 2, 3})
	}
	_ = m.SetGlyph(2, [8]byte{1, 2, 3}) // a copy of 0
	for m.Tiles() < 4 {
		_, _ = m.AddTile()
	}
	for i := 0; i < 4; i++ {
		_ = m.SetTileCell(i, 0, 0, i)
	}
	_ = m.SetTileCell(2, 0, 0, 0) // tile 2 is a copy of tile 0
	_ = m.SetTileCell(1, 1, 1, 4)
	for x := 0; x < 6; x++ {
		_ = m.SetMapCell(x, 0, []int{0, 1, 2, 1, 0, 2}[x])
	}
	m.ClearHistory()
	return newHarness(t, m)
}

func renderAllMap(m *gfx.TileMap) []uint8 {
	w, h := m.MapSize()
	pix, _, _ := m.RenderMap(0, 0, w, h)
	return pix
}

func TestOptimiseAsksThenDoesItInOneStep(t *testing.T) {
	h := messy(t)
	m := h.ed.Model().(*gfx.TileMap)
	before, pic := m.Bytes(gfx.PartMap), renderAllMap(m)
	steps := m.UndoDepth()
	h.click(mustPoint(t, h, "topt"))
	if !h.ed.OptimisePending() || m.UndoDepth() != steps || m.Chars() != 5 {
		t.Fatalf("the first press changed something: pending %v", h.ed.OptimisePending())
	}
	msg := h.ed.Status()
	for _, want := range []string{"chars", "duplicate", "unused", "tiles", "bytes"} {
		if !strings.Contains(msg, want) {
			t.Errorf("question %q lacks %q", msg, want)
		}
	}
	h.click(mustPoint(t, h, "topt"))
	if m.UndoDepth() != steps+1 || m.Chars() != 3 || m.Tiles() != 2 || h.ed.OptimisePending() {
		t.Fatalf("after the second press: %d chars, %d tiles, depth %d", m.Chars(), m.Tiles(), m.UndoDepth())
	}
	if got := h.ed.Status(); !strings.Contains(got, "2 chars, 2 tiles removed") || !strings.Contains(got, "bytes saved") {
		t.Errorf("report %q", got)
	}
	if !bytes.Equal(pic, renderAllMap(m)) {
		t.Error("the picture changed")
	}
	if c, tl, _, _ := h.ed.TileState(); c >= m.Chars() || tl >= m.Tiles() {
		t.Errorf("selection %d %d out of range", c, tl)
	}
	h.ed.Undo()
	if !bytes.Equal(m.Bytes(gfx.PartMap), before) || m.Chars() != 5 || m.Tiles() != 4 {
		t.Error("undo did not bring everything back")
	}
	// Nothing left to do: a message and no step.
	h.ed.Redo()
	d := m.UndoDepth()
	h.ed.OptimiseTiles()
	if m.UndoDepth() != d || h.ed.OptimisePending() || !strings.Contains(h.ed.Status(), "Nothing") {
		t.Errorf("nothing to optimise: %q", h.ed.Status())
	}
}

func TestOptimiseQuestionExpiresWhenTheProjectChanges(t *testing.T) {
	h := messy(t)
	h.ed.OptimiseTiles()
	h.ed.SelectTile(1)
	h.ed.PutMapCell(0, 1)
	if h.ed.OptimisePending() {
		t.Fatal("still pending after an edit")
	}
	h.ed.OptimiseTiles()
	if !h.ed.OptimisePending() || h.ed.Model().(*gfx.TileMap).Chars() != 5 {
		t.Fatal("asked again, nothing done")
	}
}

func TestOptimiseWarnsAboutTooManyCharacters(t *testing.T) {
	m, _ := gfx.NewTileMap(gfx.TileHires, 0, 0, 300, 1)
	for m.Chars() < 300 {
		_, _ = m.AddChar()
	}
	for i := 0; i < 300; i++ {
		_ = m.SetGlyph(i, [8]byte{byte(i), byte(i >> 8), 1})
		_ = m.SetMapCell(i, 0, i)
	}
	_ = m.SetGlyph(299, [8]byte{0, 0, 1})
	h := newHarness(t, m)
	h.ed.OptimiseTiles()
	if got := h.ed.Status(); !strings.Contains(got, "299 chars remain") || !strings.Contains(got, "256") {
		t.Errorf("no warning in %q", got)
	}
	h.ed.OptimiseTiles()
	if !strings.Contains(h.ed.Status(), "256") || m.Chars() != 299 {
		t.Errorf("after: %q, %d chars", h.ed.Status(), m.Chars())
	}
}

func TestUsageIsShownAndCounted(t *testing.T) {
	h := messy(t)
	chars, tiles := h.ed.Usage()
	// Tile 0 fills the map but for four cells, tile 3 is not on it.
	if len(tiles) != 4 || tiles[0] != 20 || tiles[1] != 2 || tiles[2] != 2 || tiles[3] != 0 {
		t.Errorf("tiles %v", tiles)
	}
	if chars[3] != 0 || chars[4] != 1 {
		t.Errorf("chars %v", chars)
	}
	if s := h.ed.usageSummary(chars, tiles); !strings.Contains(s, "3/5 chars") || !strings.Contains(s, "3/4 tiles") {
		t.Errorf("summary %q", s)
	}
	if got := h.ed.usesText(tiles, 3); got != "unused" {
		t.Errorf("unused tile says %q", got)
	}
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	h.ed.SetTranslator(pl)
	if s := h.ed.usageSummary(chars, tiles); !strings.Contains(s, "3/5") {
		t.Errorf("polish summary %q", s)
	}
}

func TestPaintingMapCellsMendsThePictureInPlace(t *testing.T) {
	h := manyTiles(t, 2, 2, 4, 12, 8)
	ts := &h.ed.tiles
	h.frame()
	sheets, maps := ts.sheetBuilds, ts.mapBuilds
	img := ts.mapImg
	if img == nil || sheets == 0 {
		t.Fatal("nothing drawn")
	}
	h.ed.SelectTile(2)
	h.ed.PutMapCell(3, 2)
	h.ed.SelectTile(3)
	h.ed.FillMapRect(image.Rect(5, 4, 8, 6))
	h.frame()
	if ts.mapImg != img || ts.mapBuilds != maps {
		t.Errorf("the map was drawn again (%d -> %d)", maps, ts.mapBuilds)
	}
	if ts.sheetBuilds != sheets {
		t.Errorf("the character sheet was drawn again")
	}
	got := append([]uint8(nil), ts.mapImg.Pix...)
	// Drawn from scratch it must be the same.
	ts.okMap = false
	h.frame()
	if ts.mapBuilds != maps+1 || !bytes.Equal(got, ts.mapImg.Pix) {
		t.Error("the mended picture differs from a new one")
	}
	// A new character draws the sheet again.
	h.ed.AddChar()
	h.frame()
	if ts.sheetBuilds == sheets {
		t.Error("the sheet missed a new character")
	}
	// Undo does not name cells: the picture is drawn again.
	maps = ts.mapBuilds
	h.ed.PutMapCell(0, 0)
	h.ed.Undo()
	h.frame()
	if ts.mapBuilds != maps+1 {
		t.Errorf("undo: %d builds", ts.mapBuilds-maps)
	}
}

// BenchmarkTileMapPaint paints one map cell of a view of 1920x1080 pixels
// (60 by 33 tiles of 4x4 characters at zoom 1): what a click or a step of a
// drag costs besides the upload of the picture.
func BenchmarkTileMapPaint(b *testing.B) {
	m, err := gfx.NewTileMap(gfx.TileMulti, 4, 4, 60, 34)
	if err != nil {
		b.Fatal(err)
	}
	for m.Chars() < 16 {
		_, _ = m.AddChar()
	}
	for i := 0; i < 16; i++ {
		_ = m.SetGlyph(i, [8]byte{byte(i + 1), 0x55, 0xAA, byte(i), 3, 0xC0, 7, 1})
	}
	for m.Tiles() < 3 {
		_, _ = m.AddTile()
	}
	for i := 0; i < 3; i++ {
		for k := 0; k < 16; k++ {
			_ = m.SetTileCell(i, k%4, k/4, (i*5+k)%16)
		}
	}
	tr, err := i18n.New("en")
	if err != nil {
		b.Fatal(err)
	}
	e, err := NewEditor(tr, m)
	if err != nil {
		b.Fatal(err)
	}
	const vw, vh = 60, 33
	e.tiles.mapZoom = 1
	e.syncTilePictures(8, vw, vh)
	builds := e.tiles.mapBuilds
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cell := i % (vw * vh)
		e.SelectTile(1 + (i/(vw*vh))&1)
		e.PutMapCell(cell%vw, cell/vw)
		e.syncTilePictures(8, vw, vh)
	}
	b.StopTimer()
	if e.tiles.mapBuilds != builds {
		b.Fatalf("the map was drawn from scratch %d times", e.tiles.mapBuilds-builds)
	}
}

// Every shorter wording of the usage line keeps all the counts.
func TestUsageLevelsKeepCounts(t *testing.T) {
	h := messy(t)
	chars, tiles := h.ed.Usage()
	for _, lang := range []string{"en", "pl"} {
		l, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.ed.SetTranslator(l)
		prev := 1 << 30
		for lv := 0; lv < usageLevels; lv++ {
			s := h.ed.usageSummaryLevel(chars, tiles, lv)
			if !strings.Contains(s, "3/5") || !strings.Contains(s, "3/4") || strings.HasPrefix(s, "gfx_") {
				t.Errorf("%s level %d: %q", lang, lv, s)
			}
			if len(s) > prev {
				t.Errorf("%s level %d is longer: %q", lang, lv, s)
			}
			prev = len(s)
		}
	}
}
