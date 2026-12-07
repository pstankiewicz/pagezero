package view

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// ChangeMark is what the change column of the gutter shows for a line,
// relative to a base text (git HEAD). The bits are those of the marks of the
// gitdiff package.
type ChangeMark uint8

// Change marks. A line may have a bar and a deletion triangle together.
const (
	ChangeAdded    ChangeMark = 1 << iota // a bar: a new line
	ChangeModified                        // a bar in the other colour: a changed line
	ChangeDelAbove                        // a triangle on the line's top edge: lines were deleted here
	ChangeDelBelow                        // a triangle on the line's bottom edge (end of the text)
	ChangeRemoved                         // a bar of the base side: the line is gone from the buffer
)

// drawChange paints the change marks of the line at pixel row y: a thin bar
// at the left edge of the line number area and a small triangle between
// lines for deleted ones.
func (e *Editor) drawChange(gtx layout.Context, m ChangeMark, y int) {
	if m == 0 {
		return
	}
	x := e.markW + gtx.Dp(1)
	w := max(gtx.Dp(3), 2)
	switch {
	case m&ChangeAdded != 0:
		paint.FillShape(gtx.Ops, e.Style.ChangeAdded, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+e.lineH)}.Op())
	case m&ChangeModified != 0:
		paint.FillShape(gtx.Ops, e.Style.ChangeModified, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+e.lineH)}.Op())
	case m&ChangeRemoved != 0:
		paint.FillShape(gtx.Ops, e.Style.ChangeDeleted, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+e.lineH)}.Op())
	}
	if m&ChangeDelAbove != 0 {
		e.drawDeleted(gtx, x, y)
	}
	if m&ChangeDelBelow != 0 {
		e.drawDeleted(gtx, x, y+e.lineH)
	}
}

// drawDeleted paints a small triangle pointing right, centred on the line
// boundary at pixel row y, starting at x.
func (e *Editor) drawDeleted(gtx layout.Context, x, y int) {
	h := float32(max(gtx.Dp(3), 2))
	w := float32(max(gtx.Dp(5), 3))
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(float32(x), float32(y)-h))
	p.LineTo(f32.Pt(float32(x)+w, float32(y)))
	p.LineTo(f32.Pt(float32(x), float32(y)+h))
	p.Close()
	paint.FillShape(gtx.Ops, e.Style.ChangeDeleted, clip.Outline{Path: p.End()}.Op())
}
