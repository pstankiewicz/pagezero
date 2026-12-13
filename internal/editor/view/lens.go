package view

import (
	"image"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// maxLensChips bounds the chips of one line.
const maxLensChips = 8

// lensHit is the area of one chip of the last layout, in the editor's
// coordinates.
type lensHit struct {
	rect  image.Rectangle
	line  int
	index int
}

// drawLens draws the chips of a line after its text, from x, and remembers
// their areas for the clicks.
func (e *Editor) drawLens(gtx, tgtx layout.Context, label widget.Label, mat op.CallOp, line int, labels []string, x, y, right int) {
	adv := max(int(e.advance)/64, 1)
	pad := adv
	bg := e.Style.Selection
	bg.A = 0x60
	for i, l := range labels {
		if i >= maxLensChips {
			break
		}
		w := utf8.RuneCountInString(l)*adv + 2*pad
		rc := image.Rect(x, y+1, x+w, y+e.lineH-1)
		if rc.Max.X > right {
			return // no room left in the view
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect(rc).Op())
		e.drawText(tgtx, label, l, float32(x+pad), y, mat)
		e.lensHits = append(e.lensHits, lensHit{rect: rc, line: line, index: i})
		x += w + adv
	}
}

// lensAt finds the chip under pt, if any.
func (e *Editor) lensAt(pt image.Point) (line, index int, ok bool) {
	for _, h := range e.lensHits {
		if pt.In(h.rect) {
			return h.line, h.index, true
		}
	}
	return 0, 0, false
}
