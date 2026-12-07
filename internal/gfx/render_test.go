package gfx

import "testing"

func TestRenderBitmapHiresAndMulti(t *testing.T) {
	b := NewBitmap(false)
	if err := b.Set(3, 2, 1); err != nil {
		t.Fatal(err)
	}
	px := RenderBitmap(b)
	if len(px) != PicW*PicH || px[2*PicW+3] != 1 || px[2*PicW+4] != 0 {
		t.Errorf("hires: %d px, pixel %d", len(px), px[2*PicW+3])
	}
	m := NewBitmap(true)
	if err := m.Set(5, 1, 1); err != nil {
		t.Fatal(err)
	}
	px = RenderBitmap(m)
	if px[PicW+10] != 1 || px[PicW+11] != 1 || px[PicW+12] != 0 {
		t.Errorf("multi pixels are not doubled: %d %d %d", px[PicW+10], px[PicW+11], px[PicW+12])
	}
}

func TestRenderTextModes(t *testing.T) {
	cs := NewCharset(false)
	if err := cs.SetGlyph(1, [8]byte{0xff, 0x80, 0x40, 0xc0, 0x1b, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []TextMode{TextStandard, TextMulticolour, TextECM} {
		s := NewTextScreen(mode)
		if err := s.SetCell(0, 0, Cell{Code: 1, Colour: 10}); err != nil {
			t.Fatal(err)
		}
		px := RenderText(s, cs)
		switch mode {
		case TextStandard, TextECM:
			if px[0] != 10 || px[PicW+0] != 10 || px[PicW+1] != s.Background(0) {
				t.Errorf("%s: %d %d", mode, px[0], px[PicW])
			}
		case TextMulticolour:
			// colour 10 is multicolour with colour 2; 0xff = pair 3 = 2
			if px[0] != 2 || px[PicW+0] != s.Background(2) {
				t.Errorf("%s: %d %d", mode, px[0], px[PicW])
			}
		}
	}
	// ECM: the top bits of the screen byte pick the background.
	s := NewTextScreen(TextECM)
	for i := 0; i < 4; i++ {
		_ = s.SetBackground(i, uint8(3+i))
	}
	if err := s.Set(1, 0, 2<<6|0|10<<8); err != nil {
		t.Fatal(err)
	}
	px := RenderText(s, cs)
	if px[8] != 5 {
		t.Errorf("ECM background %d, want 5", px[8])
	}
}

func TestRenderSprites(t *testing.T) {
	set := NewSpriteSet(2)
	sp := set.Sprite(0)
	if err := sp.Set(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	_ = sp.SetColour(5)
	sp1 := set.Sprite(1)
	_ = sp1.Set(0, 0, 1)
	_ = sp1.SetColour(9)
	pl := []SpritePlacement{{0, SpriteOriginX, SpriteOriginY}, {1, SpriteOriginX, SpriteOriginY}}
	px := RenderSprites(set, pl, 6)
	if px[0] != 5 || px[1] != 6 {
		t.Errorf("sprite 0 must be in front: %d %d", px[0], px[1])
	}
	sp.SetExpand(true, true)
	px = RenderSprites(set, pl[:1], 6)
	if px[0] != 5 || px[1] != 5 || px[PicW] != 5 || px[2] != 6 {
		t.Errorf("expansion: %d %d %d %d", px[0], px[1], px[PicW], px[2])
	}
	// Clipped at the left and top edges, no panic far outside.
	px = RenderSprites(set, []SpritePlacement{{0, 0, 0}, {1, 511, 255}}, 0)
	if len(px) != PicW*PicH {
		t.Fatal("size")
	}
	if err := set.CheckPlacements([]SpritePlacement{{0, 512, 0}}); err == nil {
		t.Error("X 512 accepted")
	}
	if err := set.CheckPlacements(make([]SpritePlacement, 9)); err == nil {
		t.Error("9 sprites accepted")
	}
}

func TestTileMapScreenAt(t *testing.T) {
	tm, err := NewTileMap(TileHires, 2, 2, 30, 20)
	if err != nil {
		t.Fatal(err)
	}
	_ = tm.SetTileCell(0, 1, 1, 0)
	if err := tm.SetMapCell(21, 12, 0); err != nil {
		t.Fatal(err)
	}
	w, h := tm.CharSize()
	if w != 60 || h != 40 {
		t.Errorf("char size %dx%d", w, h)
	}
	if _, _, ok := tm.CharAt(60, 0); ok {
		t.Error("cell beyond the map")
	}
	if _, _, ok := tm.CharAt(-1, 0); ok {
		t.Error("negative cell")
	}
	scr, col, err := tm.ScreenAt(50, 30) // mostly outside
	if err != nil || len(scr) != Cells || len(col) != Cells {
		t.Fatal(err)
	}
}
