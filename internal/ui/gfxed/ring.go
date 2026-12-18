package gfxed

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

// ringKey takes the keys of the chrome ring: Tab and Shift+Tab move it over
// the controls (colour slots, swatches, shift, mode and the other buttons)
// and back to the canvas, Enter or Space presses the control it is on
// (Shift presses a swatch's secondary action, the paper), Escape leaves it.
// The arrows change a stepper.
// It tells whether it used the key.
func (e *Editor) ringKey(gtx layout.Context, ke key.Event) bool {
	n := len(e.ringList)
	switch ke.Name {
	case key.NameTab:
		// The canvas is the first stop (-1), the controls follow in the
		// order they are drawn. Tab on the last and Shift+Tab on the first
		// are not taken (the filters leave them out), so the window moves
		// the focus to the next or the previous pane.
		e.ring = min(e.ring, n-1)
		if ke.Modifiers.Contain(key.ModShift) {
			if e.ring < 0 {
				return false
			}
			e.ring--
		} else {
			if e.ring >= n-1 {
				return false
			}
			e.ring++
		}
		gtx.Execute(op.InvalidateCmd{})
		return true
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow:
		// On a stepper the arrows change the value; on any control the
		// arrows do not move the pixel cursor.
		if e.ring < 0 || e.ring >= n {
			return false
		}
		if c := e.ringList[e.ring]; c.kind == cStep && c.act != nil && !c.off {
			d := 1
			if ke.Name == key.NameLeftArrow || ke.Name == key.NameDownArrow {
				d = -1
			}
			c.act(e, d)
			gtx.Execute(op.InvalidateCmd{})
		}
		return true
	case key.NameEscape:
		if e.ring >= 0 {
			e.ring = -1
			gtx.Execute(op.InvalidateCmd{})
			return true
		}
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if e.ring >= 0 && e.ring < n {
			c := e.ringList[e.ring]
			switch {
			case c.kind == cStep:
				// The arrows change a stepper.
			case ke.Modifiers.Contain(key.ModShift) && c.right != nil:
				c.right(e, c.arg)
			case c.act != nil:
				c.act(e, c.arg)
			}
			gtx.Execute(op.InvalidateCmd{})
			return true
		}
	}
	return false
}
