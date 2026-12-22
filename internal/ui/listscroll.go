package ui

import (
	"image"
	"image/color"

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
	bar       scrollBar
}

// drawBar draws the draggable scroll bar of the list at the right edge of lr
// (n rows, per in view, the first at first) and applies what the user did to
// it; unit is the pixels of wheel travel per row. A drag does not move the
// selection.
func (l *listScroll) drawBar(gtx layout.Context, lr image.Rectangle, n, per, first, unit int) {
	if f, ok := l.bar.draw(gtx, lr, lr.Max.X-gtx.Dp(5), n, per, first, unit); ok {
		l.top = f
	}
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

// scrollBar is the state of a draggable scroll bar. The bar looks like a thin
// indicator (3 dp), but its pointer area is wider (scrollHitDp) so it is easy
// to hit; the indicator grows while the pointer is over it or drags it.
type scrollBar struct {
	tag  hit
	grab int // pixels between the pointer and the top of the thumb
	drag bool
	hov  bool
	acc  float32
	// trackC is the colour of the track; the zero value is the selection
	// colour.
	trackC color.NRGBA
}

// scrollBarLabel is the accessible name of every scroll bar, set each frame
// from the translations.
var scrollBarLabel = "Scroll bar"

// scrollHitDp is the width of the area that takes the mouse at the right
// edge of a scrolling list.
const scrollHitDp = 12

// draw paints the bar of a list of n units with per in view and the first
// one at offset first, in the track rectangle track (the bar sits bx from
// the left, 3 dp wide). It returns the offset the user asked for by a drag, a
// click in the track or the wheel over the bar, and whether there was one.
// unit is the pixels of wheel travel per unit of offset. Call it after the
// rows are registered: its area is on top of them. A list that fits shows no
// bar.
func (b *scrollBar) draw(gtx layout.Context, track image.Rectangle, bx, n, per, first, unit int) (int, bool) {
	if n <= per || per <= 0 {
		b.drag, b.hov = false, false
		return first, false
	}
	trackH := track.Dy()
	thumbH := min(max(trackH*per/n, gtx.Dp(16)), trackH)
	span := max(trackH-thumbH, 1)
	thumbY := track.Min.Y + span*first/max(n-per, 1)
	hit := image.Rect(bx+gtx.Dp(3)-gtx.Dp(scrollHitDp), track.Min.Y, bx+gtx.Dp(3)+gtx.Dp(2), track.Max.Y)
	want, moved := first, false
	// offsetAt maps a pointer y (relative to the track) to an offset.
	offsetAt := func(y int) int {
		return min(max(y*(n-per)/span, 0), n-per)
	}
	for _, pe := range areaS(gtx, &b.tag, hit, pointer.Press|pointer.Drag|pointer.Release|pointer.Cancel|pointer.Enter|pointer.Leave|pointer.Scroll, pointer.CursorDefault, btnSem(scrollBarLabel)) {
		y := int(pe.Position.Y)
		switch pe.Kind {
		case pointer.Enter:
			b.hov = true
		case pointer.Leave:
			b.hov = false
		case pointer.Press:
			if pe.Buttons != pointer.ButtonPrimary {
				break
			}
			b.drag = true
			if y >= thumbY-track.Min.Y && y < thumbY-track.Min.Y+thumbH {
				b.grab = y - (thumbY - track.Min.Y)
			} else {
				// A click in the track puts the thumb's middle there.
				b.grab = thumbH / 2
			}
			want, moved = offsetAt(y-b.grab), true
		case pointer.Drag:
			if b.drag {
				want, moved = offsetAt(y-b.grab), true
			}
		case pointer.Release, pointer.Cancel:
			b.drag = false
		case pointer.Scroll:
			b.acc += pe.Scroll.Y
			if d := int(b.acc) / max(unit, 1); d != 0 {
				b.acc -= float32(d * max(unit, 1))
				want, moved = min(max(want+d, 0), n-per), true
			}
		}
	}
	if moved {
		first = want
		thumbY = track.Min.Y + span*first/max(n-per, 1)
		gtx.Execute(op.InvalidateCmd{})
	}
	w := gtx.Dp(3)
	if b.hov || b.drag {
		w = gtx.Dp(5)
	}
	x := bx + gtx.Dp(3) - w
	tc := b.trackC
	if tc == (color.NRGBA{}) {
		tc = tok().Selection
	}
	kit.FillRRect(gtx.Ops, image.Rect(x, track.Min.Y, x+w, track.Max.Y), gtx.Dp(2), tc)
	kit.FillRRect(gtx.Ops, image.Rect(x, thumbY, x+w, thumbY+thumbH), gtx.Dp(2), tok().TextSecondary)
	return first, moved
}
