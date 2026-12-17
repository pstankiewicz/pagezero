package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// dlgRing is the keyboard focus ring of a dialog: Tab and Shift+Tab walk
// every stop (text fields and buttons) in drawing order, the stop that has
// the keyboard shows its ring, and Enter or Space presses a focused button.
// A list that the arrow keys move belongs to the stop of its field.
//
// The dialog draws its stops in reading order every frame: field for a text
// box, button for a button. A text box stop gets the real focus. A button
// stop parks the focus on the ring's own tag, so typing does not change a
// field the ring has left. The dialog feeds the key events of its filters()
// to handle.
type dlgRing struct {
	cur   int // the stop that has the keyboard
	n     int // how many stops the last frame had
	next  int // the stops drawn so far this frame
	moved bool
	fire  bool
	park  byte
}

// reset puts the ring on the first stop, as a dialog opens.
func (r *dlgRing) reset() { r.cur, r.moved, r.fire = 0, false, false }

// filters are the keys the ring needs: Tab on the tags of the fields, and on
// its own tag the keys of a focused button and the ones a dialog reads.
func (r *dlgRing) filters(tags ...event.Tag) []event.Filter {
	var fs []event.Filter
	for _, t := range append([]event.Tag{&r.park}, tags...) {
		fs = append(fs, key.Filter{Focus: t, Name: key.NameTab, Optional: key.ModShift})
	}
	fs = append(fs, key.FocusFilter{Target: &r.park})
	for _, n := range []key.Name{key.NameReturn, key.NameEnter, key.NameSpace, key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &r.park, Name: n})
	}
	return fs
}

// handle takes the keys of the ring: Tab moves it, Enter and Space press the
// focused button. It reports whether the key was used.
func (r *dlgRing) handle(gtx layout.Context, ke key.Event) bool {
	switch ke.Name {
	case key.NameTab:
		if r.n > 0 {
			d := 1
			if ke.Modifiers.Contain(key.ModShift) {
				d = r.n - 1
			}
			r.cur = (r.cur + d) % r.n
			r.moved = true
		}
		return true
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if gtx.Focused(&r.park) {
			r.fire = true
			return true
		}
	}
	return false
}

// field registers a text box stop.
func (r *dlgRing) field(gtx layout.Context, tag event.Tag) {
	i := r.next
	r.next++
	if r.moved && r.cur == i {
		r.moved = false
		gtx.Execute(key.FocusCmd{Tag: tag})
	} else if !r.moved && gtx.Focused(tag) {
		r.cur = i // a click put the keyboard here
	}
}

// button registers a button stop. It says whether the ring is on it and
// whether Enter or Space pressed it.
func (r *dlgRing) button(gtx layout.Context) (focused, pressed bool) {
	i := r.next
	r.next++
	if r.moved && r.cur == i {
		r.moved = false
		gtx.Execute(key.FocusCmd{Tag: &r.park})
	}
	if r.cur != i || !gtx.Focused(&r.park) {
		return false, false
	}
	pressed, r.fire = r.fire, false
	return true, pressed
}

// end closes a frame of drawing.
func (r *dlgRing) end(gtx layout.Context) {
	// The parking tag is on screen, so it can hold the focus: a 1 px area.
	cl := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &r.park)
	cl.Pop()
	r.n, r.next, r.fire = r.next, 0, false
	if r.cur >= r.n {
		r.cur = 0
	}
}
