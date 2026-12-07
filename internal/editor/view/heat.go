package view

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// heatColor is the colour of a heat value from 0 (cold) to 1 (hot), between
// the style's two heat colours, at the given opacity.
func (e *Editor) heatColor(h float32, alpha float32) color.NRGBA {
	h = min(max(h, 0), 1)
	mix := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*h + 0.5) }
	c := color.NRGBA{
		R: mix(e.Style.HeatCold.R, e.Style.HeatHot.R),
		G: mix(e.Style.HeatCold.G, e.Style.HeatHot.G),
		B: mix(e.Style.HeatCold.B, e.Style.HeatHot.B),
	}
	c.A = uint8(float32(255) * min(max(alpha, 0), 1))
	return c
}

// drawHeat paints the heat of the line at pixel row y: a bar next to the line
// number and a faint tint over the line, both stronger the hotter the line.
// The line number area ends 8 dp before the text, which is where the bar sits.
func (e *Editor) drawHeat(gtx layout.Context, h float32, y, textW int) {
	if h <= 0 {
		return
	}
	x1 := e.gutterW - e.foldColW() - e.infoW() - gtx.Dp(2)
	w := max(gtx.Dp(4), 3)
	paint.FillShape(gtx.Ops, e.heatColor(h, 0.95), clip.Rect{Min: image.Pt(x1-w, y), Max: image.Pt(x1, y+e.lineH)}.Op())
	paint.FillShape(gtx.Ops, e.heatColor(h, 0.05+0.2*h), clip.Rect{Min: image.Pt(e.gutterW, y), Max: image.Pt(textW, y+e.lineH)}.Op())
}
