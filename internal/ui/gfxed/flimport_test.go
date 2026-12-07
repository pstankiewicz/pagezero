package gfxed

import (
	"context"
	"image"
	"math"
	"testing"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/convert"
)

// stripes is a 320x200 source where every line has its own colours.
func stripes() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := screen.Pepto[(y*3+1)&15]
			if x/4%2 == 1 {
				c = screen.Pepto[(y*7+2)&15]
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 0xFF
		}
	}
	return img
}

// meanErr is the mean RGB distance between the source and a 320x200 picture
// of colours.
func meanErr(src *image.NRGBA, colours []uint8) float64 {
	var sum float64
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			o := src.PixOffset(x, y)
			c := screen.Pepto[colours[y*320+x]&15]
			dr, dg, db := float64(src.Pix[o])-float64(c.R), float64(src.Pix[o+1])-float64(c.G), float64(src.Pix[o+2])-float64(c.B)
			sum += math.Sqrt(dr*dr + dg*dg + db*db)
		}
	}
	return sum / (320 * 200)
}

func TestImportedFLIIsPlacedAndBeatsBitmapThenPlace(t *testing.T) {
	src := stripes()
	ctx := context.Background()
	r, err := convert.ConvertFLI(ctx, src, convert.FLIHires, convert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ed, bad, err := NewFromFLIFrames(tr(t), TargetAFLI, r.Frames, r.Background)
	if err != nil {
		t.Fatal(err)
	}
	// Only the bug columns may be left out.
	for _, c := range bad {
		if !gfx.BugCell(c.CellX) {
			t.Fatalf("conflict outside the bug columns: %+v", c)
		}
	}
	img, _ := ed.Colours320()
	direct := meanErr(src, img)

	bm, err := convert.ConvertHiresBitmap(ctx, src, convert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := gfx.NewBitmapFrom(false, bm.Bitmap.Bitmap[:], bm.Bitmap.Screen[:], bm.Bitmap.Colour[:], 14, bm.Bitmap.Background)
	if err != nil {
		t.Fatal(err)
	}
	old, _, err := NewFromColours(tr(t), TargetAFLI, BitmapColours(b))
	if err != nil {
		t.Fatal(err)
	}
	oi, _ := old.Colours320()
	if o := meanErr(src, oi); direct >= o {
		t.Fatalf("quantizer error %.1f not below bitmap-then-place %.1f", direct, o)
	} else {
		t.Logf("AFLI error %.1f, bitmap then place %.1f, %d bug cells", direct, o, len(bad))
	}
}

func TestImportedMulticolourFLIPlaces(t *testing.T) {
	src := stripes()
	for _, tg := range []struct {
		t FLITarget
		k convert.FLIKind
	}{{TargetFLI, convert.FLIMulti}, {TargetIFLI, convert.FLIInterlaced}} {
		r, err := convert.ConvertFLI(context.Background(), src, tg.k, convert.Options{})
		if err != nil {
			t.Fatal(err)
		}
		_, bad, err := NewFromFLIFrames(tr(t), tg.t, r.Frames, r.Background)
		if err != nil {
			t.Fatal(err)
		}
		// A few cells may stay empty where two frames cannot share the colour
		// RAM colour; most of the picture must be placed.
		t.Logf("%v: %d conflicts of %d cells", tg.k, len(bad), gfx.Cells)
		if len(bad) > gfx.Cells/10 {
			t.Fatalf("%d cells left empty", len(bad))
		}
	}
}
