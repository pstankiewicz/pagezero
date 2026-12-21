package kit

import (
	"image"
	"sync"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// LineBoxSpy (tests only) sees the rectangle of a field and the box its
// line of text got.
var LineBoxSpy func(field, line image.Rectangle)

// lineKey is what a line's height depends on.
type lineKey struct {
	shaper *text.Shaper
	font   font.Font
	size   unit.Sp
	lh     unit.Sp
	scale  float32
	px     float32
}

var (
	lineMu    sync.Mutex
	lineCache = map[lineKey]int{}
)

// LineHeight is the height of one line of the editor style m, in pixels: the
// height Gio's editor gives a single line. It is measured once for each
// font, size and scale, so a field costs no allocation per frame.
func LineHeight(gtx layout.Context, th *material.Theme, m material.EditorStyle) int {
	k := lineKey{th.Shaper, m.Font, m.TextSize, m.LineHeight, m.LineHeightScale, gtx.Metric.PxPerSp}
	lineMu.Lock()
	h, ok := lineCache[k]
	lineMu.Unlock()
	if ok {
		return h
	}
	h = measureLine(gtx, th, m)
	lineMu.Lock()
	if len(lineCache) < 256 {
		lineCache[k] = h
	}
	lineMu.Unlock()
	return h
}

func measureLine(gtx layout.Context, th *material.Theme, m material.EditorStyle) int {
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	g.Ops = new(op.Ops) // scratch: the frame's own ops do not grow
	col := op.Record(g.Ops)
	c := col.Stop()
	macro := op.Record(g.Ops)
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
	y := r.Min.Y + (r.Dy()-lh)/2
	box := image.Rect(r.Min.X+padX, y, max(r.Max.X-padX, r.Min.X+padX), y+lh)
	if f := LineBoxSpy; f != nil {
		f(r, box)
	}
	defer op.Offset(box.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(box.Size())
	m.Layout(g)
	return box
}
