package gfxed

import (
	"context"
	"image"
	"image/color"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/convert"
)

// ramp is a 320x200 source with a smooth colour gradient and a few hard
// edges, which a 3-colour-per-block mode has to approximate.
func ramp() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := color.NRGBA{uint8(x * 255 / 319), uint8(y * 255 / 199), uint8((x/40 + y/25) * 30), 255}
			if (x/50+y/50)%2 == 1 {
				c.R, c.B = c.B, c.R
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestImportedNUFLIBeatsBitmapThenPlace(t *testing.T) {
	for name, src := range map[string]*image.NRGBA{"ramp": ramp()} {
		ctx := context.Background()
		r, err := convert.ConvertNUFLI(ctx, src, convert.Options{})
		if err != nil {
			t.Fatal(err)
		}
		direct := meanErr(src, r.Model.Render())

		bm, err := convert.ConvertHiresBitmap(ctx, src, convert.Options{})
		if err != nil {
			t.Fatal(err)
		}
		b, err := gfx.NewBitmapFrom(false, bm.Bitmap.Bitmap[:], bm.Bitmap.Screen[:], bm.Bitmap.Colour[:], 14, bm.Bitmap.Background)
		if err != nil {
			t.Fatal(err)
		}
		old, _, err := NewFromColours(tr(t), TargetNUFLI, BitmapColours(b))
		if err != nil {
			t.Fatal(err)
		}
		oi, _ := old.Colours320()
		if o := meanErr(src, oi); direct >= o {
			t.Errorf("%s: quantizer error %.1f not below bitmap-then-place %.1f", name, direct, o)
		} else {
			t.Logf("%s: NUFLI error %.1f, bitmap then place %.1f, %d unplaced", name, direct, o, r.Unplaced)
		}
		// The picture is an editor's model that can be opened and saved.
		if _, err := NewEditor(tr(t), r.Model); err != nil {
			t.Fatal(err)
		}
	}
}
