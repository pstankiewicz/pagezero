package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// LineBoxSpy (tests only) sees the rectangle of a field and the box its
// line of text got.
var LineBoxSpy func(field, line image.Rectangle)

// LineHeight is the height of one line of the editor style m, in pixels: the
// height Gio's editor gives a single line.
func LineHeight(gtx layout.Context, th *material.Theme, m material.EditorStyle) int {
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	col := op.Record(gtx.Ops)
	c := col.Stop()
	macro := op.Record(gtx.Ops)
	l := widget.Label{MaxLines: 1, LineHeight: m.LineHeight, LineHeightScale: m.LineHeightScale}
	dims := l.Layout(g, th.Shaper, m.Font, m.TextSize, "Ag", c)
	macro.Stop()
	return dims.Size.Y
}

// LineEditor lays the single-line editor m out in the field r (in the
// coordinates of gtx), with padX pixels at each side. Gio draws a line at
// the top of its constraints, so the editor gets exactly one line of height
// and sits in the vertical middle of r; the caret and the text are then
// centred in the field whatever its height. A field too low for a line
// keeps the editor at its top. The fill and the outline are the caller's.
func LineEditor(gtx layout.Context, th *material.Theme, m material.EditorStyle, r image.Rectangle, padX int) image.Rectangle {
	lh := min(LineHeight(gtx, th, m), r.Dy())
	box := image.Rect(r.Min.X+padX, r.Min.Y+(r.Dy()-lh)/2, max(r.Max.X-padX, r.Min.X+padX), 0)
	box.Max.Y = box.Min.Y + lh
	if f := LineBoxSpy; f != nil {
		f(r, box)
	}
	defer op.Offset(box.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(box.Size())
	m.Layout(g)
	return box
}
