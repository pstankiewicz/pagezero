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
// It tells whether it used the key.
func (e *Editor) ringKey(gtx layout.Context, ke key.Event) bool {
	n := len(e.ringList)
	switch ke.Name {
	case key.NameTab:
		if n == 0 {
			return true
		}
		if ke.Modifiers.Contain(key.ModShift) {
			e.ring--
			if e.ring < -1 {
				e.ring = n - 1
			}
		} else {
			e.ring++
			if e.ring >= n {
				e.ring = -1
			}
		}
		gtx.Execute(op.InvalidateCmd{})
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
