package ui

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"pagezero/internal/ide"
)

// dockSplitDp is the height of the splitter between the editors and the dock.
const dockSplitDp = 5

// dockDoubleClick is the longest time between two presses of the splitter
// that make a double click.
const dockDoubleClick = 400 * time.Millisecond

// layoutDockBar draws the splitter on top of the dock: drag it to trade
// editor lines for dock rows, double-click it for the default height, or
// focus it and press Up and Down (Shift for four rows at a time).
func (s *state) layoutDockBar(gtx layout.Context) layout.Dimensions {
	d := s.dbg
	h := gtx.Dp(dockSplitDp)
	size := image.Pt(gtx.Constraints.Max.X, h)
	bar := image.Rectangle{Max: size}
	fill(gtx, bar, tok().Border)

	// What the dock is now: the splitter moves it from there.
	cur := d.curH
	if cur == 0 {
		d.measure(gtx, s.th, unit.Sp(12))
		cur = d.defaultHeight()
	}
	// set gives the dock px pixels, within the limits of the last frame, and
	// returns what it got.
	set := func(px int) int {
		if d.hiH > 0 {
			px = min(max(px, d.loH), d.hiH)
		}
		dp := min(max(int(float32(px)/gtx.Metric.PxPerDp), 1), ide.MaxDockHeight)
		if dp != s.dockHeightDp {
			s.dockHeightDp = dp
			s.touch()
		}
		return px
	}
	// Every drag position of one frame is relative to the bar as it was drawn
	// then, so each gives the height from this frame's own start, not from
	// the height an earlier event of the frame already set.
	start := cur
	evs := areaS(gtx, &d.bar.tag, bar, pointer.Press|pointer.Drag|pointer.Release|pointer.Cancel|pointer.Enter|pointer.Leave, pointer.CursorRowResize, btnSem(s.tr.T("a11y_dock_splitter")))
	for _, pe := range evs {
		switch pe.Kind {
		case pointer.Enter:
			d.barHover = true
		case pointer.Leave:
			d.barHover = false
		case pointer.Press:
			d.bar.active, d.bar.press = true, pe.Position.Y
			d.barStartDp = s.dockHeightDp
			if !d.barPress.IsZero() && gtx.Now.Sub(d.barPress) < dockDoubleClick {
				d.bar.active = false
				d.barPress = time.Time{}
				if s.dockHeightDp != 0 {
					s.dockHeightDp = 0
					s.touch()
				}
			} else {
				d.barPress = gtx.Now
			}
		case pointer.Drag:
			if d.bar.active {
				if dy := int(pe.Position.Y - d.bar.press); dy != 0 {
					cur = set(start - dy)
				}
			}
		case pointer.Release:
			if d.bar.active {
				d.bar.active = false
				s.touch()
			}
		case pointer.Cancel:
			d.bar.cancel = d.bar.cancel || d.bar.active
		}
	}
	if d.bar.cancel {
		// Escape or a system cancel: the height is what it was at the press.
		d.bar.cancel = false
		if d.bar.active {
			d.bar.active = false
			if s.dockHeightDp != d.barStartDp {
				s.dockHeightDp = d.barStartDp
			}
			cur = start
			s.touch()
		}
	}

	// The keyboard: the same tag as the pointer area, which is the only
	// handler of the bar.
	fs := []event.Filter{
		key.FocusFilter{Target: &d.bar.tag},
		key.Filter{Focus: &d.bar.tag, Name: key.NameUpArrow, Optional: key.ModShift},
		key.Filter{Focus: &d.bar.tag, Name: key.NameDownArrow, Optional: key.ModShift},
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			d.barFocus = e.Focus
		case key.Event:
			if e.State != key.Press {
				break
			}
			step := d.rowH
			if e.Modifiers.Contain(key.ModShift) {
				step *= 4
			}
			if e.Name == key.NameDownArrow {
				step = -step
			}
			cur = set(cur + step)
		}
	}
	if (d.barHover || d.bar.active) && !d.barFocus {
		// The grip: three dots say that the bar can be dragged.
		dot, gap := max(gtx.Dp(2), 1), gtx.Dp(5)
		x0, y0 := size.X/2-dot/2-gap-dot, (h-dot)/2
		c := tok().TextSecondary
		for i := 0; i < 3; i++ {
			x := x0 + i*(dot+gap)
			fill(gtx, image.Rect(x, y0, x+dot, y0+dot), c)
		}
	}
	if d.barFocus {
		fill(gtx, image.Rect(size.X/2-gtx.Dp(30), 0, size.X/2+gtx.Dp(30), h), tok().Accent)
	}
	return layout.Dimensions{Size: size}
}
