package assetdiff

import (
	"bytes"
	"errors"
	"image"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

// All the files here are made by the tests from synthetic models.

func mustDecode(t *testing.T, path string, b []byte) *Asset {
	t.Helper()
	a, err := Decode(path, b)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return a
}

func spd(t *testing.T, n int, edit func(s *gfx.SpriteSet)) []byte {
	t.Helper()
	s := gfx.NewSpriteSet(n)
	if edit != nil {
		edit(s)
	}
	b, err := gfxfile.WriteSPD(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func setBytes(t *testing.T, s *gfx.SpriteSet, i int, v byte) {
	t.Helper()
	b := make([]byte, 63)
	for k := range b {
		b[k] = v
	}
	if err := s.Sprite(i).SetBytes(b); err != nil {
		t.Fatal(err)
	}
}

func TestSpritesChangedPixelsAndItems(t *testing.T) {
	old := spd(t, 4, func(s *gfx.SpriteSet) { setBytes(t, s, 1, 0xFF) })
	cur := spd(t, 4, func(s *gfx.SpriteSet) {
		setBytes(t, s, 1, 0xFF)
		b := make([]byte, 63)
		b[0] = 0x80 // the top left pixel of sprite 2
		if err := s.Sprite(2).SetBytes(b); err != nil {
			t.Fatal(err)
		}
	})
	r, err := Compare(mustDecode(t, "a.spd", old), mustDecode(t, "a.spd", cur))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.Sprites != 1 || r.Counts.Pixels != 1 || len(r.Items) != 1 {
		t.Fatalf("counts %+v items %+v", r.Counts, r.Items)
	}
	it := r.Items[0]
	if it.Kind != ItemSprite || it.A != 2 || it.R != image.Rect(48, 0, 72, 21) {
		t.Fatalf("item %+v", it)
	}
	if r.Mask.AlphaAt(48, 0).A != 255 || r.Mask.AlphaAt(49, 0).A != 0 {
		t.Fatal("the mask marks the changed pixel only")
	}
	if r.Old == nil || r.New == nil || r.Same || r.Size.X != 8*24 {
		t.Fatalf("pictures: %v %v same=%v size=%v", r.Old != nil, r.New != nil, r.Same, r.Size)
	}
}

func TestSpritesAddedRemovedAndColour(t *testing.T) {
	a := mustDecode(t, "a.spd", spd(t, 3, nil))
	b := mustDecode(t, "a.spd", spd(t, 5, func(s *gfx.SpriteSet) { setBytes(t, s, 4, 0xAA) }))
	r, err := Compare(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.Sprites != 2 || r.Items[0].A != 3 || r.Items[1].A != 4 {
		t.Fatalf("two sprites were added: %+v %+v", r.Counts, r.Items)
	}
	// A whole file added or removed has a picture and no marks.
	r, err = Compare(nil, b)
	if err != nil || !r.Added || r.Old != nil || r.New == nil || len(r.Items) != 0 {
		t.Fatalf("added: %+v %v", r, err)
	}
	r, err = Compare(a, nil)
	if err != nil || !r.Removed || r.Old == nil || r.New != nil {
		t.Fatalf("removed: %+v %v", r, err)
	}
	// A colour change alone is a change.
	c := gfx.NewSpriteSet(3)
	if err := c.Sprite(0).SetColour(5); err != nil {
		t.Fatal(err)
	}
	cb, _ := gfxfile.WriteSPD(c)
	r, err = Compare(a, mustDecode(t, "a.spd", cb))
	if err != nil || r.Counts.Sprites != 0 && r.Same {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestSamePictureIsSame(t *testing.T) {
	b := spd(t, 2, nil)
	r, err := Compare(mustDecode(t, "a.spd", b), mustDecode(t, "a.spd", b))
	if err != nil || !r.Same || r.Counts != (Counts{}) {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCharsetChangedCharacters(t *testing.T) {
	mk := func(edit func(c *gfx.Charset)) []byte {
		c := gfx.NewCharset(false)
		if edit != nil {
			edit(c)
		}
		return gfxfile.Write64C(c, 0x3800)
	}
	old := mk(nil)
	cur := mk(func(c *gfx.Charset) {
		_ = c.SetGlyph(1, [8]byte{1, 2, 3, 4, 5, 6, 7, 8})
		_ = c.SetGlyph(255, [8]byte{0xFF})
	})
	r, err := Compare(mustDecode(t, "f.64c", old), mustDecode(t, "f.64c", cur))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.Chars != 2 || len(r.Items) != 2 {
		t.Fatalf("%+v", r.Counts)
	}
	if r.Items[0].A != 1 || r.Items[0].R != image.Rect(8, 0, 16, 8) || r.Items[1].R != image.Rect(120, 120, 128, 128) {
		t.Fatalf("%+v", r.Items)
	}
	if r.Old.Rect.Dx() != 128 || r.Size != (image.Point{128, 128}) {
		t.Fatalf("size %v", r.Size)
	}
}

func TestBitmapCellsAndColourCells(t *testing.T) {
	mk := func(edit func(data, scr, col []byte)) []byte {
		data, scr, col := make([]byte, gfx.BitmapBytes), make([]byte, gfx.Cells), make([]byte, gfx.Cells)
		if edit != nil {
			edit(data, scr, col)
		}
		m, err := gfx.NewBitmapFrom(true, data, scr, col, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		b, err := gfxfile.WriteKoala(m, gfxfile.KoalaLoadAddr)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	old := mk(nil)
	cur := mk(func(data, scr, col []byte) {
		data[8*(2*40+3)] = 0x55 // cell (3,2): pixels
		col[5*40+7] = 3         // cell (7,5): colour RAM only
		scr[24*40+39] = 0x12    // cell (39,24): screen RAM only
	})
	r, err := Compare(mustDecode(t, "p.koa", old), mustDecode(t, "p.koa", cur))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.Cells != 3 || r.Counts.ColourCells != 2 || len(r.Items) != 3 {
		t.Fatalf("%+v", r.Counts)
	}
	want := []struct {
		x, y int
		col  bool
	}{{3, 2, false}, {7, 5, true}, {39, 24, true}}
	for i, w := range want {
		it := r.Items[i]
		if it.A != w.x || it.B != w.y || it.Colour != w.col || it.R != image.Rect(w.x*8, w.y*8, w.x*8+8, w.y*8+8) {
			t.Errorf("item %d: %+v", i, it)
		}
	}
	if r.Size != (image.Point{320, 200}) {
		t.Fatal(r.Size)
	}
	// A hires and a multicolour bitmap are not comparable.
	hires, _ := gfxfile.WriteArtStudio(gfx.NewBitmap(false), gfxfile.ArtLoadAddr)
	if _, err := Compare(mustDecode(t, "p.koa", old), mustDecode(t, "p.art", hires)); ReasonOf(err) != ReasonMixed {
		t.Fatalf("%v", err)
	}
}

func TestFLIAndNUFLIByPixels(t *testing.T) {
	m := gfx.NewFLI(gfx.AFLI)
	old, err := gfxfile.WriteFLIFile(m, gfxfile.AFLIEditor)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8*1024; i++ {
		old[2+i] = 0x10 // white on black, so a set bit shows
	}
	cur := bytes.Clone(old)
	cur[0x2002+8*(1*40+10)] = 0xFF // a bitmap byte of cell (10,1)
	r, err := Compare(mustDecode(t, "x.afl", old), mustDecode(t, "x.afl", cur))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.Cells != 1 || r.Items[0].A != 10 || r.Items[0].B != 1 {
		t.Fatalf("%+v %+v", r.Counts, r.Items)
	}

	n := gfxfile.WriteNUFLI(gfx.NewNUFLI(1, 0, 0))
	r, err = Compare(mustDecode(t, "x.nuf", n), mustDecode(t, "x.nuf", n))
	if err != nil || !r.Same {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestTilesMapCharsAndCrop(t *testing.T) {
	mk := func(w, h int, edit func(tm *gfx.TileMap)) []byte {
		tm, err := gfx.NewTileMap(gfx.TileHires, 1, 1, w, h)
		if err != nil {
			t.Fatal(err)
		}
		if edit != nil {
			edit(tm)
		}
		b, err := gfxfile.WriteCTM(tm)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	old := mk(10, 6, nil)
	cur := mk(10, 6, func(tm *gfx.TileMap) {
		_ = tm.SetGlyph(0, [8]byte{0xFF})
		_ = tm.SetMapCell(3, 4, 0) // same value: no change
	})
	r, err := Compare(mustDecode(t, "m.ctm", old), mustDecode(t, "m.ctm", cur))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.Chars != 1 || r.Counts.MapCells != 0 || r.Note != NoteNone {
		t.Fatalf("%+v", r.Counts)
	}
	// A bigger map: every new cell counts, those in the picture have a place.
	big := mk(12, 6, nil)
	r, err = Compare(mustDecode(t, "m.ctm", old), mustDecode(t, "m.ctm", big))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.MapCells != 12 {
		t.Fatalf("%+v", r.Counts)
	}
	got := 0
	for _, it := range r.Items {
		if it.Kind == ItemMapCell && !it.R.Empty() {
			got++
		}
	}
	if got != 12 {
		t.Fatalf("cells with a place: %d", got)
	}
	// A huge map is cropped to the limit and says so.
	huge := mk(200, 130, nil)
	r, err = Compare(mustDecode(t, "m.ctm", huge), mustDecode(t, "m.ctm", huge))
	if err != nil {
		t.Fatal(err)
	}
	if r.Note != NoteCropped || r.Old.Rect.Dx() > MaxPixels || r.Old.Rect.Dy() > MaxPixels {
		t.Fatalf("note %v size %v", r.Note, r.Old.Rect)
	}
	if r.Bytes() > 2*4*MaxPixels*MaxPixels {
		t.Fatalf("a result holds %d bytes", r.Bytes())
	}
}

func TestPetmateScreens(t *testing.T) {
	mk := func(edit func(s *gfx.TextScreen)) []byte {
		s := gfx.NewTextScreen(gfx.TextStandard)
		if edit != nil {
			edit(s)
		}
		b, err := gfxfile.WritePetmate([]gfxfile.PetmateScreen{gfxfile.PetmateFromText(s, "one", "upper"), gfxfile.PetmateFromText(s, "two", "upper")})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	old := mk(nil)
	cur := mk(func(s *gfx.TextScreen) { _ = s.SetCell(5, 3, gfx.Cell{Code: 1, Colour: 7}) })
	r, err := Compare(mustDecode(t, "s.petmate", old), mustDecode(t, "s.petmate", cur))
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.ScreenCells != 2 || r.Items[0].A != 5 || r.Items[0].B != 3 || r.Note != NoteScreens || r.Screens != 2 || len(r.ChangedScreens) != 2 || r.ChangedScreens[1] != 1 || r.Shown != 0 {
		t.Fatalf("%+v %+v note %v screens %d", r.Counts, r.Items, r.Note, r.Screens)
	}
}

// psid builds a version 2 PSID file with the load address in the data.
func psid(title, author string, songs byte, init uint16, data []byte) []byte {
	h := make([]byte, 0x7C)
	copy(h, "PSID")
	h[5], h[7] = 2, 0x7C
	h[10], h[11] = byte(init>>8), byte(init)
	h[14], h[15] = 0, songs
	h[17] = 1
	copy(h[0x16:0x36], title)
	copy(h[0x36:0x56], author)
	copy(h[0x56:0x76], "2026 Nobody")
	h[0x77] = 1 << 4 // 6581
	return append(append(h, 0x00, 0x10), data...)
}

func TestSID(t *testing.T) {
	old := mustDecode(t, "t.sid", psid("Tune", "Me", 1, 0x1000, []byte{0x60, 0x60, 0x60, 0x60}))
	cur := mustDecode(t, "t.sid", psid("Tune 2", "Me", 3, 0x1000, []byte{0x60, 0x61, 0x60, 0x62}))
	r, err := Compare(old, cur)
	if err != nil {
		t.Fatal(err)
	}
	ch := map[string]bool{}
	for _, f := range r.SID.Fields {
		if f.Changed {
			ch[f.Name] = true
		}
	}
	if !ch[FieldTitle] || !ch[FieldSongs] || ch[FieldAuthor] || ch[FieldInit] || len(ch) != 2 {
		t.Fatalf("changed fields %v", ch)
	}
	if r.SID.DataBytes != 2 || r.SID.OldData != 4 || r.SID.NewData != 4 || r.Counts.Bytes != 2 || r.Same {
		t.Fatalf("%+v", r.SID)
	}
	// A different size.
	r, _ = Compare(old, mustDecode(t, "t.sid", psid("Tune", "Me", 1, 0x1000, []byte{1, 2, 3, 4, 5, 6})))
	if r.SID.OldData != 4 || r.SID.NewData != 6 || !r.SID.Changed() {
		t.Fatalf("%+v", r.SID)
	}
	// Added: the new fields only.
	r, _ = Compare(nil, cur)
	if !r.Added || r.SID.Fields[0].OldOK || !r.SID.Fields[0].NewOK || r.SID.OldData != -1 {
		t.Fatalf("%+v", r.SID)
	}
}

func TestFallbackReasons(t *testing.T) {
	cases := []struct {
		path string
		data []byte
		want Reason
	}{
		{"a.asm", []byte("lda #0"), ReasonUnsupported},
		{"a.spd", []byte("not a sprite file"), ReasonUnreadable},
		{"a.sid", []byte("PSID"), ReasonUnreadable},
		{"a.ctm", []byte{1, 2, 3}, ReasonUnreadable},
		{"a.bin", make([]byte, 2048), ReasonAmbiguous}, // a charset or 32 sprites
		{"a.bin", make([]byte, 1000), ReasonAmbiguous}, // a text screen, three modes
		{"a.bin", make([]byte, 7), ReasonUnsupported},
		{"a.spd", make([]byte, gfxfile.MaxInput+1), ReasonTooBig},
	}
	for _, c := range cases {
		_, err := Decode(c.path, c.data)
		if ReasonOf(err) != c.want {
			t.Errorf("%s (%d bytes): %v, want reason %d", c.path, len(c.data), err, c.want)
		}
	}
	var e *Error
	_, err := Decode("a.spd", []byte("x"))
	if !errors.As(err, &e) || e.Detail == "" || strings.Contains(e.Detail, "\n") {
		t.Fatalf("the reader's text is kept on one line: %v", err)
	}
	// Two kinds in one file name.
	a := mustDecode(t, "a.spd", spd(t, 1, nil))
	b := mustDecode(t, "a.sid", psid("t", "a", 1, 0x1000, []byte{0x60}))
	if _, err := Compare(a, b); ReasonOf(err) != ReasonMixed {
		t.Fatal(err)
	}
	if _, err := Compare(nil, nil); err == nil {
		t.Fatal("nothing to compare")
	}
}

func TestRawBinKinds(t *testing.T) {
	if k, _ := KindOfPath("s.bin", 3*64); k != KindSprites {
		t.Fatal("sprites")
	}
	if k, _ := KindOfPath("c.bin", 8*10); k != KindCharset {
		t.Fatal("short charset")
	}
	if k, _ := KindOfPath("b.bin", gfx.BitmapBytes+gfx.Cells); k != KindBitmap {
		t.Fatal("bitmap")
	}
	if !IsAssetPath("x.BIN") || !IsAssetPath("Y.Spd") || IsAssetPath("x.asm") || IsAssetPath("noext") {
		t.Fatal("IsAssetPath")
	}
}

func TestItemCap(t *testing.T) {
	// A map in which every cell changed keeps exact counts and a capped list.
	mk := func(v int) *gfx.TileMap {
		tm, err := gfx.NewTileMap(gfx.TileHires, 0, 0, 200, 120)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tm.AddChar(); err != nil {
			t.Fatal(err)
		}
		for y := 0; y < 120; y++ {
			for x := 0; x < 200; x++ {
				_ = tm.SetMapCell(x, y, v)
			}
		}
		return tm
	}
	r, err := Compare(&Asset{Kind: KindTiles, Model: mk(0)}, &Asset{Kind: KindTiles, Model: mk(1)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Counts.MapCells != 24000 || len(r.Items) != MaxItems {
		t.Fatalf("%d %d", r.Counts.MapCells, len(r.Items))
	}
}

func TestPetmateOnlySecondScreenChangedAndFont(t *testing.T) {
	one := gfx.NewTextScreen(gfx.TextStandard)
	two := gfx.NewTextScreen(gfx.TextStandard)
	_ = two.SetCell(1, 1, gfx.Cell{Code: 1, Colour: 7})
	mk := func(second *gfx.TextScreen) []byte {
		b, err := gfxfile.WritePetmate([]gfxfile.PetmateScreen{gfxfile.PetmateFromText(one, "a", "upper"), gfxfile.PetmateFromText(second, "b", "upper")})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	r, err := Compare(mustDecode(t, "s.petmate", mk(gfx.NewTextScreen(gfx.TextStandard))), mustDecode(t, "s.petmate", mk(two)))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ChangedScreens) != 1 || r.ChangedScreens[0] != 1 || r.Shown != 1 || r.Counts.ScreenCells != 1 {
		t.Fatalf("%+v", r)
	}
	// Screen code 1 is drawn as a letter in the colour of the cell: pixels of
	// colour 7 (yellow) exist in cell (1,1) and nowhere else.
	yellow := pal[7]
	n := 0
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			if r.New.NRGBAAt(x, y) == yellow {
				n++
			}
		}
	}
	if n == 0 || n == 64 || r.Old.NRGBAAt(9, 9) == yellow {
		t.Fatalf("a glyph, not a block: %d yellow pixels", n)
	}
}
