package view

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// CoverMark is the code coverage state of a line.
type CoverMark uint8

const (
	// CoverNone: no code on the line, nothing is drawn.
	CoverNone CoverMark = iota
	// CoverHit: the line ran.
	CoverHit
	// CoverMiss: the line has code that never ran.
	CoverMiss
)

// drawCoverage paints the marker of a line at pixel row y: a thin bar in the
// gap between the line number and the text, right of the heat bar.
func (e *Editor) drawCoverage(gtx layout.Context, m CoverMark, y int) {
	c := e.Style.CoverHit
	if m == CoverMiss {
		c = e.Style.CoverMiss
	}
	x := e.gutterW - e.foldColW() - e.infoW() - gtx.Dp(2)
	w := max(gtx.Dp(2), 2)
	paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+e.lineH)}.Op())
}
