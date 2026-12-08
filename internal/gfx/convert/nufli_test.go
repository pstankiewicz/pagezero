package convert

import (
	"context"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

func TestConvertNUFLIConstraints(t *testing.T) {
	for _, d := range []Dither{DitherNone, DitherFloydSteinberg, DitherBayer4} {
		res, err := ConvertNUFLI(context.Background(), noiseImage(320, 200, 7), Options{Dither: d})
		if err != nil {
			t.Fatal(err)
		}
		n := res.Model
		img := n.Image()
		bad := 0
		for y := 0; y < 200; y++ {
			sc := n.SpriteColours(y)
			for x := 24; x < 320; x++ {
				col := x >> 3
				b := img[gfx.NUFLIScreen(y)-gfx.NUFLILoad+(y&^7)*5+col]
				c := uint8(n.At(x, y))
				ok := c == b>>4 || c == b&15
				if col < 39 && c == sc[(3+col)/6]&15 {
					ok = true
				}
				if !ok {
					bad++
				}
			}
		}
		if bad != 0 {
			t.Errorf("%v: %d pixels outside ink, paper and sprite colour", d, bad)
		}
		// Only pixels over the bug cells may lose colours (under 1 percent).
		if res.Unplaced > 640 {
			t.Errorf("%v: %d pixels unplaced", d, res.Unplaced)
		}
		t.Logf("%v: error %.2f, unplaced %d", d, res.Error, res.Unplaced)
	}
}

func TestConvertNUFLIFileRoundTrip(t *testing.T) {
	res, err := ConvertNUFLI(context.Background(), noiseImage(320, 200, 3), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b := gfxfile.WriteNUFLI(res.Model)
	back, err := gfxfile.ReadNUFLI(b)
	if err != nil {
		t.Fatal(err)
	}
	want, got := res.Model.Render(), back.Render()
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("pixel %d: %d after the round trip, was %d", i, got[i], want[i])
		}
	}
}

// A picture made of the layers' own colours is reproduced closely.
func TestConvertNUFLIExact(t *testing.T) {
	img := flipic(func(x, y int) int {
		if x < 24 {
			return 15
		}
		return []int{2, 5, 8}[(x/16+y/4)%3]
	})
	res, err := ConvertNUFLI(context.Background(), img, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error > 1 {
		t.Errorf("error %.2f", res.Error)
	}
}

func TestConvertNUFLICancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ConvertNUFLI(ctx, noiseImage(320, 200, 1), Options{}); err == nil {
		t.Error("cancelled conversion succeeded")
	}
}
