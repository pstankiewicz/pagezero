package ui

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/ui/kit"
)

// listScroll is the wheel offset of a list of equal rows whose row areas are
// rowS areas. The offset follows the selection only when the selection has
// moved since the last frame, so the wheel never moves the selection.
type listScroll struct {
	top, seen int
	acc       float32
	area      hit
}

// wheel takes the scroll events over the list rectangle lr.
func (l *listScroll) wheel(gtx layout.Context, lr image.Rectangle, rowH int) {
	for _, pe := range areaS(gtx, &l.area, lr, pointer.Scroll, pointer.CursorDefault, sem{}) {
		if pe.Kind == pointer.Scroll {
			l.acc += pe.Scroll.Y
			if d := int(l.acc) / rowH; d != 0 {
				l.top += d
				l.acc -= float32(d * rowH)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

// fit returns the first visible row of a list of n rows with per rows in
// view, and keeps the offset in range.
func (l *listScroll) fit(sel, n, per int) int {
	per = max(per, 1)
	if sel != l.seen {
		l.seen = sel
		if sel < l.top {
			l.top = sel
		} else if sel >= l.top+per {
			l.top = sel - per + 1
		}
	}
	l.top = min(max(l.top, 0), max(n-per, 0))
	return l.top
}

// bar draws the thin scroll bar of the lists when they overflow.
func listBar(gtx layout.Context, lr image.Rectangle, n, per, first int) {
	if n <= per {
		return
	}
	trackH := lr.Dy()
	thumbH := max(trackH*per/n, gtx.Dp(16))
	thumbY := lr.Min.Y + (trackH-thumbH)*first/max(n-per, 1)
	bx := lr.Max.X - gtx.Dp(5)
	kit.FillRRect(gtx.Ops, image.Rect(bx, lr.Min.Y, bx+gtx.Dp(3), lr.Max.Y), gtx.Dp(2), tok().Selection)
	kit.FillRRect(gtx.Ops, image.Rect(bx, thumbY, bx+gtx.Dp(3), thumbY+thumbH), gtx.Dp(2), tok().TextSecondary)
}
