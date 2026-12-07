package convert

import (
	"context"
	"image"
	"testing"
	"time"

	"pagezero/internal/c64/screen"
)

// flipic draws a 320x200 picture from f(x, y), the palette colour of a pixel.
func flipic(f func(x, y int) int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := screen.Pepto[f(x, y)&15]
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 0xFF
		}
	}
	return img
}

func checkLimits(t *testing.T, r *FLIResult) {
	t.Helper()
	pw, cw := 320, 8
	if r.Kind != FLIHires {
		pw, cw = 160, 4
	}
	for fi, fr := range r.Frames {
		if len(fr) != pw*200 {
			t.Fatalf("frame %d has %d pixels", fi, len(fr))
		}
		for y := 0; y < 200; y++ {
			for cx := 0; cx < pw/cw; cx++ {
				var seen [16]bool
				n := 0
				for k := 0; k < cw; k++ {
					c := fr[y*pw+cx*cw+k]
					if r.Kind != FLIHires && c == r.Background {
						continue
					}
					if !seen[c] {
						seen[c] = true
						n++
					}
				}
				limit := 2
				if r.Kind != FLIHires {
					limit = 3
				}
				if n > limit {
					t.Fatalf("frame %d line %d cell %d shows %d colours", fi, y, cx, n)
				}
			}
		}
	}
}

func TestConvertAFLIBeatsTheBitmapConverter(t *testing.T) {
	// Every line has its own two colours: an 8x8 cell cannot hold that.
	img := flipic(func(x, y int) int {
		if x/3%2 == 0 {
			return y*3 + 1
		}
		return y*7 + 2
	})
	ctx := context.Background()
	start := time.Now()
	r, err := ConvertFLI(ctx, img, FLIHires, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("AFLI %v", time.Since(start))
	checkLimits(t, r)
	bm, err := ConvertHiresBitmap(ctx, img, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("AFLI error %.2f, bitmap %.2f", r.Error, bm.Error)
	if r.Error > 1 || r.Error*3 > bm.Error {
		t.Fatalf("AFLI error %.2f not below the bitmap's %.2f", r.Error, bm.Error)
	}
	if r.Preview == nil || r.Preview.Rect.Dx() != 320 {
		t.Fatal("no preview")
	}
}

func TestConvertFLIBeatsTheBitmapConverter(t *testing.T) {
	// Background 0, one colour per cell, two other colours per line.
	img := flipic(func(x, y int) int {
		cx, cy := x/8, y/8
		c3 := 1 + (cx*5+cy*3)%15
		hi, lo := 1+(y*3)%15, 1+(y*5+2)%15
		switch ((x / 2) + y) % 4 {
		case 0:
			return 0
		case 1:
			return hi
		case 2:
			return lo
		}
		return c3
	})
	ctx := context.Background()
	start := time.Now()
	r, err := ConvertFLI(ctx, img, FLIMulti, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("FLI %v", time.Since(start))
	checkLimits(t, r)
	bm, err := ConvertMulticolourBitmap(ctx, img, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("FLI error %.2f, bitmap %.2f, bg %d", r.Error, bm.Error, r.Background)
	if r.Error*2 > bm.Error {
		t.Fatalf("FLI error %.2f not well below the bitmap's %.2f", r.Error, bm.Error)
	}
}

func TestConvertIFLIBlendsTwoFrames(t *testing.T) {
	// A solid tone that is the average of two palette colours: no single
	// colour is near it, but two frames blend to it.
	a, b := screen.Pepto[2], screen.Pepto[5]
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = uint8((int(a.R) + int(b.R)) / 2)
		img.Pix[i+1] = uint8((int(a.G) + int(b.G)) / 2)
		img.Pix[i+2] = uint8((int(a.B) + int(b.B)) / 2)
		img.Pix[i+3] = 0xFF
	}
	ctx := context.Background()
	fli, err := ConvertFLI(ctx, img, FLIMulti, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ifli, err := ConvertFLI(ctx, img, FLIInterlaced, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ifli.Frames) != 2 {
		t.Fatalf("%d frames", len(ifli.Frames))
	}
	checkLimits(t, ifli)
	t.Logf("FLI %.2f IFLI %.2f", fli.Error, ifli.Error)
	if ifli.Error*2 > fli.Error {
		t.Fatalf("IFLI error %.2f not well below FLI's %.2f", ifli.Error, fli.Error)
	}
}

func TestConvertFLIFixedBackgroundAndCancel(t *testing.T) {
	img := flipic(func(x, y int) int { return x/16 + y/8 })
	r, err := ConvertFLI(context.Background(), img, FLIMulti, Options{FixedBackground: true, Background: 6})
	if err != nil || r.Background != 6 {
		t.Fatalf("background %d, %v", r.Background, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ConvertFLI(ctx, img, FLIMulti, Options{}); err == nil {
		t.Fatal("cancelled conversion succeeded")
	}
}
