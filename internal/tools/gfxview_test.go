package tools

import "testing"

func TestGfxTiles(t *testing.T) {
	ch := GfxTiles(GfxChars, []byte{0x80, 0x01, 0, 0, 0, 0, 0, 0xFF, 0xAA}, 10)
	if len(ch) != 2 || ch[0].Px[0] != 1 || ch[0].Px[8+7] != 1 || ch[0].Px[7*8+3] != 1 || ch[1].Px[0] != 1 || ch[1].Px[1] != 0 {
		t.Fatalf("chars %+v", ch)
	}
	mc := GfxTiles(GfxCharsMC, []byte{0x6C}, 1) // 01 10 11 00
	if got := mc[0].Px[:8]; got[0] != 1 || got[1] != 1 || got[2] != 2 || got[3] != 2 || got[4] != 3 || got[6] != 0 {
		t.Fatalf("mc %v", got)
	}
	sp := GfxTiles(GfxSprites, make([]byte, 130), 5)
	if len(sp) != 3 || sp[0].W != 24 || sp[0].H != 21 {
		t.Fatalf("sprites %d", len(sp))
	}
	d := make([]byte, 8000)
	d[8] = 0x80 // second cell, first row
	bm := GfxTiles(GfxBitmap, d, 1)
	if len(bm) != 1 || bm[0].Px[8] != 1 || bm[0].Px[0] != 0 {
		t.Fatal("bitmap")
	}
	if GfxTiles(GfxOff, d, 1) != nil || NextGfx(GfxBitmapMC) != GfxOff {
		t.Fatal("off")
	}
	if got := GfxTiles(GfxChars, d, 3); len(got) != 3 {
		t.Fatal("max")
	}
}
