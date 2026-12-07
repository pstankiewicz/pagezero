package convert

import (
	"image"
	"image/color"
	"math/rand/v2"
	"testing"

	"pagezero/internal/c64/screen"
)

func newRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)) }

func palColour(pal *Palette, i int) color.NRGBA { return pal[i&15] }

func fill(img *image.NRGBA, x0, y0, w, h int, c color.NRGBA) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

// noiseImage is a smooth-ish random picture, a stand-in for a photograph.
func noiseImage(w, h int, seed uint64) *image.NRGBA {
	rng := newRand(seed)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var f [3][4]float64
	for c := range f {
		for k := range f[c] {
			f[c][k] = rng.Float64()*6 + 1
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u, v := float64(x)/float64(w), float64(y)/float64(h)
			px := [3]uint8{}
			for c := range px {
				s := fsin(u*f[c][0]+v*f[c][1]) + fsin(u*f[c][2]-v*f[c][3]) + (rng.Float64()-0.5)*0.4
				px[c] = uint8(clampInt(int(128+s*60), 0, 255))
			}
			img.SetNRGBA(x, y, color.NRGBA{px[0], px[1], px[2], 255})
		}
	}
	return img
}

func fsin(x float64) float64 {
	// A cheap periodic wave, enough for test pictures.
	x -= float64(int(x/6.2831853)) * 6.2831853
	if x < 0 {
		x += 6.2831853
	}
	if x > 3.1415926 {
		return -(x - 3.1415926) * (6.2831853 - x) / 2.4674
	}
	return x * (3.1415926 - x) / 2.4674
}

// testCharset has 256 distinct glyphs: 0 is blank, 1 is full, the rest are
// pseudo random.
func testCharset() []byte {
	rng := newRand(77)
	cs := make([]byte, CharsetSize)
	for i := 8; i < 16; i++ {
		cs[i] = 0xFF
	}
	for i := 16; i < len(cs); i++ {
		cs[i] = byte(rng.UintN(256))
	}
	return cs
}

func paletteIndex(pal *Palette) map[color.NRGBA]int {
	m := map[color.NRGBA]int{}
	for i, c := range pal {
		m[c] = i
	}
	return m
}

// cellColourSet returns the palette indices used in a rectangle of img.
func cellColourSet(t *testing.T, img *image.NRGBA, idx map[color.NRGBA]int, x0, y0, w, h int) map[int]bool {
	t.Helper()
	set := map[int]bool{}
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			c := img.NRGBAAt(x, y)
			i, ok := idx[c]
			if !ok {
				t.Fatalf("pixel %d,%d colour %v is not in the palette", x, y, c)
			}
			set[i] = true
		}
	}
	return set
}

func samePix(a, b *image.NRGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.NRGBAAt(x, y) != b.NRGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

var allPalettes = []*Palette{&screen.Pepto, &screen.Colodore, &screen.VICE}
