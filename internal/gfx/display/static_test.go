package display

import (
	"bytes"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/vice"
)

// rng is a small deterministic generator for synthetic pictures.
type rng uint32

func (r *rng) next() int {
	*r = *r*1664525 + 1013904223
	return int(*r >> 16)
}

func (r *rng) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.next())
	}
	return b
}

func synthBitmap(t *testing.T, multi bool) *gfx.Bitmap {
	t.Helper()
	r := rng(7)
	if multi {
		r = 11
	}
	bmp := r.bytes(gfx.BitmapBytes)
	for i := 0; i < len(bmp); i += 3 { // runs of plain pixels as in a real picture
		bmp[i] = 0
	}
	b, err := gfx.NewBitmapFrom(multi, bmp, r.bytes(gfx.Cells), r.bytes(gfx.Cells), 9, 5)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func synthCharset(t *testing.T, seed int) *gfx.Charset {
	t.Helper()
	r := rng(seed)
	cs, err := gfx.NewCharsetFrom(r.bytes(gfx.CharsetBytes), false)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func synthText(t *testing.T, mode gfx.TextMode) *gfx.TextScreen {
	t.Helper()
	r := rng(21 + int(mode))
	scr, col := r.bytes(gfx.Cells), r.bytes(gfx.Cells)
	s, err := gfx.NewTextScreenFrom(mode, scr, col, [5]byte{3, 6, 10, 13, 8})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// synthSprites is a set of 6 sprites (hires, multicolour, expanded) and
// placements that overlap each other, the left, right and top edges and use
// X above 255.
func synthSprites(t *testing.T) (*gfx.SpriteSet, []gfx.SpritePlacement) {
	t.Helper()
	r := rng(33)
	set, err := gfx.NewSpriteSetFrom(r.bytes(6 * gfx.SpriteBlock))
	if err != nil {
		t.Fatal(err)
	}
	if err := set.SetColours(6, 3, 12); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		sp := set.Sprite(i)
		if err := sp.SetColour(uint8(1 + i*2)); err != nil {
			t.Fatal(err)
		}
		if err := sp.SetMulti(i%2 == 1); err != nil {
			t.Fatal(err)
		}
		sp.SetExpand(i == 2 || i == 3, i == 3 || i == 4)
	}
	pl := []gfx.SpritePlacement{
		{Sprite: 0, X: 60, Y: 80},
		{Sprite: 1, X: 70, Y: 90}, // overlaps 0
		{Sprite: 2, X: 100, Y: 70},
		{Sprite: 3, X: 110, Y: 85}, // overlaps 2
		{Sprite: 4, X: 14, Y: 44},  // left and top edge
		{Sprite: 5, X: 330, Y: 200},
		{Sprite: 1, X: 300, Y: 120}, // X above 255, block shared
		{Sprite: 3, X: 20, Y: 230},  // bottom edge
	}
	return set, pl
}

// synthOverlaySprites is 3 multicolour sprites with hires overlays (one of
// them expanded) and 2 plain sprites: 8 hardware sprites.
func synthOverlaySprites(t *testing.T) (*gfx.SpriteSet, []gfx.SpritePlacement) {
	t.Helper()
	r := rng(55)
	set, err := gfx.NewSpriteSetFrom(r.bytes(8 * gfx.SpriteBlock))
	if err != nil {
		t.Fatal(err)
	}
	if err := set.SetColours(6, 3, 12); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 2, 4} {
		if err := set.Sprite(i).SetMulti(true); err != nil {
			t.Fatal(err)
		}
		if err := set.Sprite(i).SetColour(uint8(2 + i)); err != nil {
			t.Fatal(err)
		}
		if err := set.Sprite(i + 1).SetOverlay(true); err != nil {
			t.Fatal(err)
		}
		if err := set.Sprite(i + 1).SetColour(uint8(9 + i)); err != nil {
			t.Fatal(err)
		}
	}
	set.Sprite(2).SetExpand(true, true)
	set.Sprite(6).SetExpand(false, true)
	_ = set.Sprite(7).SetColour(13)
	pl := []gfx.SpritePlacement{
		{Sprite: 0, X: 60, Y: 80},
		{Sprite: 2, X: 120, Y: 90},
		{Sprite: 4, X: 200, Y: 100},
		{Sprite: 6, X: 190, Y: 110}, // a plain sprite over the third pair
		{Sprite: 7, X: 70, Y: 90},
	}
	return set, pl
}

// showStatic runs a static displayer and compares the screen.
func showStatic(t *testing.T, cfg vice.Config, prg []byte, labels map[string]int, want []uint8) {
	t.Helper()
	r := startPRG(t, cfg, prg)
	r.at(labels["loop"], 1, func(int) {})
	if err := r.s.Client().Resume(r.ctx()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second) // a few whole frames
	if n, rows := r.grab().diff(want); n != 0 {
		t.Fatalf("%d pixels differ:%s", n, rows)
	}
}

// TestRealStatic shows synthetic pictures in every static mode with their
// displayers and checks that VICE shows exactly the reference render.
func TestRealStatic(t *testing.T) {
	cfg := realConfig(t)
	for _, multi := range []bool{false, true} {
		name := "bitmap-hires"
		if multi {
			name = "bitmap-multi"
		}
		t.Run(name, func(t *testing.T) {
			b := synthBitmap(t, multi)
			prg, labels, err := bitmapProgram(b)
			if err != nil {
				t.Fatal(err)
			}
			showStatic(t, cfg, prg, labels, gfx.RenderBitmap(b))
		})
	}
	for _, mode := range []gfx.TextMode{gfx.TextStandard, gfx.TextMulticolour, gfx.TextECM} {
		t.Run(mode.String(), func(t *testing.T) {
			s, cs := synthText(t, mode), synthCharset(t, 5)
			prg, labels, err := textProgram(s, cs)
			if err != nil {
				t.Fatal(err)
			}
			showStatic(t, cfg, prg, labels, gfx.RenderText(s, cs))
		})
	}
	t.Run("sprites", func(t *testing.T) {
		set, pl := synthSprites(t)
		prg, labels, err := spritesProgram(set, pl, 14, 6)
		if err != nil {
			t.Fatal(err)
		}
		showStatic(t, cfg, prg, labels, gfx.RenderSprites(set, pl, 6))
	})
	t.Run("sprites-overlay", func(t *testing.T) {
		set, pl := synthOverlaySprites(t)
		prg, labels, err := spritesProgram(set, pl, 14, 6)
		if err != nil {
			t.Fatal(err)
		}
		showStatic(t, cfg, prg, labels, gfx.RenderSprites(set, pl, 6))
	})
	for _, mode := range []gfx.TileMode{gfx.TileHires, gfx.TileMulti, gfx.TileECM} {
		t.Run([]string{"tilemap-hires", "tilemap-multi", "tilemap-ecm"}[mode], func(t *testing.T) {
			tm := synthTileMap(t, mode)
			prg, labels, err := tileMapProgram(tm, 5, 2)
			if err != nil {
				t.Fatal(err)
			}
			showStatic(t, cfg, prg, labels, tileWindow(t, tm, 5, 2))
		})
	}
}

// synthTileMap is a 24x14 map of 2x2 tiles (48x28 characters) with 150
// characters and 30 tiles; colour per character in hires and ECM, per tile
// in multicolour.
func synthTileMap(t *testing.T, mode gfx.TileMode) *gfx.TileMap {
	t.Helper()
	tm, err := gfx.NewTileMap(mode, 2, 2, 24, 14)
	if err != nil {
		t.Fatal(err)
	}
	r := rng(77 + int(mode))
	method := gfx.ColourPerChar
	if mode == gfx.TileMulti {
		method = gfx.ColourPerTile
	}
	if err := tm.SetMethod(method); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetColours([5]uint8{11, 2, 7, 4, 1}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 150; i++ {
		if _, err := tm.AddChar(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 150; i++ {
		var g [8]byte
		copy(g[:], r.bytes(8))
		if err := tm.SetGlyph(i, g); err != nil {
			t.Fatal(err)
		}
		if method == gfx.ColourPerChar {
			if err := tm.SetCharAttr(i, byte(r.next()&15)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 1; i < 30; i++ {
		if _, err := tm.AddTile(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 30; i++ {
		for k := 0; k < 4; k++ {
			if err := tm.SetTileCell(i, k%2, k/2, r.next()%150); err != nil {
				t.Fatal(err)
			}
		}
		if method == gfx.ColourPerTile {
			if err := tm.SetTileColour(i, r.next()&15); err != nil {
				t.Fatal(err)
			}
		}
	}
	for y := 0; y < 14; y++ {
		for x := 0; x < 24; x++ {
			if err := tm.SetMapCell(x, y, r.next()%30); err != nil {
				t.Fatal(err)
			}
		}
	}
	return tm
}

// tileWindow is the 320x200 picture of the project from character (cx, cy),
// cut from the render of the whole map.
func tileWindow(t *testing.T, tm *gfx.TileMap, cx, cy int) []uint8 {
	t.Helper()
	mw, mh := tm.MapSize()
	pix, w, _ := tm.RenderMap(0, 0, mw, mh)
	out := make([]uint8, gfx.PicW*gfx.PicH)
	for y := 0; y < gfx.PicH; y++ {
		copy(out[y*gfx.PicW:(y+1)*gfx.PicW], pix[(cy*8+y)*w+cx*8:])
	}
	return out
}

func TestStaticPRGsAreStable(t *testing.T) {
	// The same picture gives the same bytes, and every displayer starts
	// with the BASIC stub at $0801.
	b := synthBitmap(t, true)
	p1, err := Bitmap(b)
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := Bitmap(b)
	if !bytes.Equal(p1, p2) {
		t.Error("the displayer is not deterministic")
	}
	if p1[0] != 0x01 || p1[1] != 0x08 {
		t.Errorf("load address $%02x%02x", p1[1], p1[0])
	}
	s, cs := synthText(t, gfx.TextECM), synthCharset(t, 1)
	if p, err := Text(s, cs); err != nil || p[0] != 1 || p[1] != 8 {
		t.Errorf("text: %v", err)
	}
	set, pl := synthSprites(t)
	if p, err := Sprites(set, pl, 0, 0); err != nil || p[1] != 8 {
		t.Errorf("sprites: %v", err)
	}
	if _, err := Sprites(set, append(pl, pl...), 0, 0); err == nil {
		t.Error("more than 8 sprites accepted")
	}
	if _, err := Sprites(set, []gfx.SpritePlacement{{Sprite: 9}}, 0, 0); err == nil {
		t.Error("unknown sprite accepted")
	}
	if _, err := Sprites(set, []gfx.SpritePlacement{{Sprite: 0, X: 512}}, 0, 0); err == nil {
		t.Error("X 512 accepted")
	}
	tm := synthTileMap(t, gfx.TileHires)
	if _, err := TileMap(tm, 5, 2); err != nil {
		t.Error(err)
	}
	if _, err := Bitmap(nil); err == nil {
		t.Error("nil bitmap accepted")
	}
}
