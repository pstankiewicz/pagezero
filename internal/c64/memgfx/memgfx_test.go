package memgfx

import (
	"image/color"
	"testing"

	"pagezero/internal/c64/screen"
)

func px(t *testing.T, o Options, mem []byte, x, y int) color.NRGBA {
	t.Helper()
	return Render(mem, o).NRGBAAt(x, y)
}

func TestSizesAndNeed(t *testing.T) {
	cases := []struct {
		o          Options
		w, h, need int
	}{
		{Options{Mode: Chars}, 128, 64, 16 * 8 * 8},
		{Options{Mode: Chars, Cols: 4, Rows: 2}, 32, 16, 64},
		{Options{Mode: Sprites}, 192, 42, 8 * 2 * 64},
		{Options{Mode: SpritesMulti, Cols: 1, Rows: 1}, 24, 21, 64},
		{Options{Mode: Bitmap}, 320, 200, 8000},
		{Options{Mode: BitmapMulti}, 320, 200, 8000},
		{Options{Mode: Chars, Cols: 999, Rows: 999}, 256, 256, 8192},
	}
	for _, c := range cases {
		s := Size(c.o)
		if s.X != c.w || s.Y != c.h || Need(c.o) != c.need {
			t.Errorf("%+v: %v need %d, want %dx%d need %d", c.o, s, Need(c.o), c.w, c.h, c.need)
		}
	}
}

func TestHiresChar(t *testing.T) {
	mem := []byte{0x80, 0x01, 0, 0, 0, 0, 0, 0}
	o := Options{Mode: Chars, Cols: 1, Rows: 1, FG: 1, BG: 0}
	if px(t, o, mem, 0, 0) != screen.Pepto[1] || px(t, o, mem, 1, 0) != screen.Pepto[0] || px(t, o, mem, 7, 1) != screen.Pepto[1] {
		t.Error("hires pixels")
	}
}

func TestMultiChar(t *testing.T) {
	// pairs 00 01 10 11
	mem := []byte{0x1B, 0, 0, 0, 0, 0, 0, 0}
	o := Options{Mode: CharsMulti, Cols: 1, Rows: 1, BG: 0, MC1: 2, FG: 5, MC2: 6}
	want := []uint8{0, 2, 5, 6}
	for k, w := range want {
		for dx := 0; dx < 2; dx++ {
			if got := px(t, o, mem, k*2+dx, 0); got != screen.Pepto[w] {
				t.Errorf("pair %d pixel %d: %v", k, dx, got)
			}
		}
	}
}

func TestSpriteLayout(t *testing.T) {
	mem := make([]byte, 128)
	mem[0] = 0x80  // sprite 0, row 0, left pixel
	mem[64+62] = 1 // sprite 1, row 20, byte 2: right pixel
	o := Options{Mode: Sprites, Cols: 2, Rows: 1, FG: 7}
	img := Render(mem, o)
	if img.NRGBAAt(0, 0) != screen.Pepto[7] || img.NRGBAAt(24+23, 20) != screen.Pepto[7] || img.NRGBAAt(1, 0) != screen.Pepto[0] {
		t.Error("sprite pixels")
	}
}

func TestBitmapColours(t *testing.T) {
	mem := make([]byte, 8000)
	mem[0] = 0xC0
	scr := make([]byte, 1000)
	scr[0] = 0x25 // fg 2, bg 5
	o := Options{Mode: Bitmap, Screen: scr}
	if px(t, o, mem, 0, 0) != screen.Pepto[2] || px(t, o, mem, 2, 0) != screen.Pepto[5] {
		t.Error("hires bitmap colours from the screen matrix")
	}
	mem[0] = 0x1B
	col := make([]byte, 1000)
	col[0] = 0x0D
	scr[0] = 0x34 // 01 -> 3, 10 -> 4
	m := Options{Mode: BitmapMulti, Screen: scr, Color: col, BG: 6}
	want := []uint8{6, 3, 4, 13}
	for k, w := range want {
		if got := px(t, m, mem, k*2, 0); got != screen.Pepto[w] {
			t.Errorf("multicolour pair %d: %v", k, got)
		}
	}
}

func TestShortMemoryIsZero(t *testing.T) {
	o := Options{Mode: Bitmap}
	img := Render([]byte{0xFF}, o)
	if img.NRGBAAt(0, 0) != screen.Pepto[0] || img.NRGBAAt(300, 190) != screen.Pepto[0] {
		// FG defaults to colour 0 as well; the point is that nothing panics.
		t.Error("unexpected colour")
	}
}
