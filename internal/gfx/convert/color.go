package convert

import (
	"math"
	"strings"

	"pagezero/internal/c64/screen"
)

// Palette is a set of the 16 C64 colours.
type Palette = screen.Palette

// PaletteByName returns one of the built-in palettes: "pepto", "colodore" or
// "vice" (case does not matter).
func PaletteByName(name string) (*Palette, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "pepto":
		return &screen.Pepto, true
	case "colodore":
		return &screen.Colodore, true
	case "vice":
		return &screen.VICE, true
	}
	return nil, false
}

// Colour metric: CIELAB (D65) with the plain Euclidean distance (CIE76).
// It is perceptually far better than RGB for a palette this coarse (dark
// blues and browns are not confused with each other the way RGB distance
// confuses them), and, unlike CIEDE2000, cheap enough to evaluate millions
// of times: the palette is converted once, every source pixel once, and the
// distance from each pixel to each of the 16 colours is a table lookup
// afterwards. Only the error-diffusion path converts adjusted pixels again.

type lab [3]float32

// linearLUT maps an 8-bit sRGB value to linear light.
var linearLUT [256]float32

func init() {
	for i := range linearLUT {
		v := float64(i) / 255
		if v <= 0.04045 {
			linearLUT[i] = float32(v / 12.92)
		} else {
			linearLUT[i] = float32(math.Pow((v+0.055)/1.055, 2.4))
		}
	}
}

func labF(t float32) float32 {
	const eps = 216.0 / 24389.0
	if t > eps {
		return float32(math.Cbrt(float64(t)))
	}
	return (24389.0/27.0*t + 16) / 116
}

func labFromRGB8(r, g, b uint8) lab {
	lr, lg, lb := linearLUT[r], linearLUT[g], linearLUT[b]
	x := (0.4124564*lr + 0.3575761*lg + 0.1804375*lb) / 0.95047
	y := 0.2126729*lr + 0.7151522*lg + 0.0721750*lb
	z := (0.0193339*lr + 0.1191920*lg + 0.9503041*lb) / 1.08883
	fx, fy, fz := labF(x), labF(y), labF(z)
	return lab{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

func clamp8(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func labFromRGBf(r, g, b float32) lab { return labFromRGB8(clamp8(r), clamp8(g), clamp8(b)) }

func dist2(a, b lab) float32 {
	d0, d1, d2 := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return d0*d0 + d1*d1 + d2*d2
}

// palInfo is a palette prepared for matching.
type palInfo struct {
	rgb [16][3]float32
	lab [16]lab
}

func newPalInfo(p *Palette) *palInfo {
	var pi palInfo
	for i, c := range p {
		pi.rgb[i] = [3]float32{float32(c.R), float32(c.G), float32(c.B)}
		pi.lab[i] = labFromRGB8(c.R, c.G, c.B)
	}
	return &pi
}
