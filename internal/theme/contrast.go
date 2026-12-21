package theme

import (
	"image/color"
	"math"
)

// WCAG 2 contrast: body text needs AA, 4.5:1; large text and the parts of
// a control (borders, icons) need 3:1.
const (
	AABody = 4.5
	AAUI   = 3.0
)

// Luminance is the relative luminance of an sRGB colour (WCAG 2), 0 to 1.
// The alpha is ignored.
func Luminance(c color.NRGBA) float64 {
	ch := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

// Contrast is the WCAG contrast ratio of two colours, 1 to 21.
func Contrast(a, b color.NRGBA) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Over composes a translucent colour over an opaque one.
func Over(fg, bg color.NRGBA) color.NRGBA {
	a := int(fg.A)
	mix := func(f, b uint8) uint8 { return uint8((int(f)*a + int(b)*(255-a) + 127) / 255) }
	return color.NRGBA{R: mix(fg.R, bg.R), G: mix(fg.G, bg.G), B: mix(fg.B, bg.B), A: 0xff}
}

// Mix returns a + (b-a)*t, opaque, for t from 0 (a) to 1 (b).
func Mix(a, b color.NRGBA, t float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: 0xff}
}

// minContrast is the lowest contrast of fg against the backgrounds.
func minContrast(fg color.NRGBA, bgs []color.NRGBA) float64 {
	m := 21.0
	for _, bg := range bgs {
		m = min(m, Contrast(fg, Over(bg, color.NRGBA{A: 0xff})))
	}
	return m
}

// ensure moves fg towards white (on dark backgrounds) or black (on light
// ones) in small steps until it has at least the ratio against every
// background. A colour that already has it is returned as it is, so a
// palette keeps its own values where they are good enough.
func ensure(fg color.NRGBA, ratio float64, dark bool, bgs ...color.NRGBA) color.NRGBA {
	if minContrast(fg, bgs) >= ratio {
		return fg
	}
	to := color.NRGBA{A: 0xff}
	if dark {
		to = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	}
	for t := 0.02; t <= 1; t += 0.02 {
		c := Mix(fg, to, t)
		c.A = fg.A
		if minContrast(c, bgs) >= ratio {
			return c
		}
	}
	to.A = fg.A
	return to
}

// OnSelection returns c moved, when it must be, until it has AA body
// contrast against the selected-row fill. Semantic colours (error, symbol,
// accent and the like) are tuned for the plain surfaces; a selected row uses
// this variant of them.
func (t *Theme) OnSelection(c color.NRGBA) color.NRGBA {
	return ensure(c, AABody, t.Dark, t.Selection)
}

// OnPCRow is OnSelection for the row of the program counter (PCRow).
func (t *Theme) OnPCRow(c color.NRGBA) color.NRGBA {
	return ensure(c, AABody, t.Dark, t.PCRow)
}
