package view

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// drawBulb paints the lightbulb of a line with quick fixes in the bulb
// column, at pixel row y: a round glass over a small base.
func (e *Editor) drawBulb(gtx layout.Context, y int) {
	w := e.bulbW
	if w < 6 {
		return
	}
	cx := float32(e.markW) + float32(w)/2
	r := float32(w) * 0.28
	cy := float32(y) + float32(e.lineH)*0.42
	const k = 0.5523
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(cx+r, cy))
	p.CubeTo(f32.Pt(cx+r, cy+k*r), f32.Pt(cx+k*r, cy+r), f32.Pt(cx, cy+r))
	p.CubeTo(f32.Pt(cx-k*r, cy+r), f32.Pt(cx-r, cy+k*r), f32.Pt(cx-r, cy))
	p.CubeTo(f32.Pt(cx-r, cy-k*r), f32.Pt(cx-k*r, cy-r), f32.Pt(cx, cy-r))
	p.CubeTo(f32.Pt(cx+k*r, cy-r), f32.Pt(cx+r, cy-k*r), f32.Pt(cx+r, cy))
	p.Close()
	paint.FillShape(gtx.Ops, e.Style.Bulb, clip.Outline{Path: p.End()}.Op())
	bw := max(int(r), 2)
	top := int(cy + r*0.8)
	base := image.Rect(int(cx)-bw/2, top, int(cx)-bw/2+bw, top+max(int(r*0.7), 2))
	paint.FillShape(gtx.Ops, e.Style.GutterText, clip.Rect(base).Op())
}
