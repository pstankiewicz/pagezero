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

	// Groups (roving focus, optional): a page that calls newGroup has its
	// stops in groups. Tab and Shift+Tab move between the groups (each
	// remembers its stop), the arrows move inside one. cur may be -1: the
	// ring has the keyboard but no stop (Enter is then the default action).
	grouped bool
	gcur    int   // the group being drawn
	gnew    []int // the group of each stop drawn so far this frame
	gof     []int // the group of each stop of the last frame
	gmem    map[int]int
}

// newGroup starts a group: the stops registered from now on until the next
// call belong to it. The first call turns the groups on.
func (r *dlgRing) newGroup() {
	r.grouped = true
	r.gcur++
}

// run is the first stop and the one after the last of the group of stop i.
func (r *dlgRing) run(i int) (lo, hi int) {
	g := r.gof[i]
	lo, hi = i, i+1
	for lo > 0 && r.gof[lo-1] == g {
		lo--
	}
	for hi < len(r.gof) && r.gof[hi] == g {
		hi++
	}
	return lo, hi
}

// enter puts the ring on the stop the group at lo was left on, or on lo.
func (r *dlgRing) enter(lo, hi int) {
	to := lo
	if m, ok := r.gmem[r.gof[lo]]; ok && m >= lo && m < hi {
		to = m
	}
	r.cur, r.moved = to, true
}

// remember keeps the stop the ring is on for its group.
func (r *dlgRing) remember() {
	if r.grouped && r.cur >= 0 && r.cur < len(r.gof) {
		if r.gmem == nil {
			r.gmem = map[int]int{}
		}
		r.gmem[r.gof[r.cur]] = r.cur
	}
}

// handleGrouped is handle for a ring with groups.
func (r *dlgRing) handleGrouped(ke key.Event) bool {
	n := len(r.gof)
	if n == 0 || n != r.n {
		return false
	}
	switch ke.Name {
	case key.NameTab:
		shift := ke.Modifiers.Contain(key.ModShift)
		switch {
		case r.cur < 0 && !shift:
			lo, hi := r.run(0)
			r.enter(lo, hi)
		case r.cur < 0:
			lo, hi := r.run(n - 1)
			r.enter(lo, hi)
		case shift:
			lo, _ := r.run(r.cur)
			if lo == 0 {
				lo = n
			}
			plo, phi := r.run(lo - 1)
			r.enter(plo, phi)
		default:
			_, hi := r.run(r.cur)
			if hi >= n {
				hi = 0
			}
			nlo, nhi := r.run(hi)
			r.enter(nlo, nhi)
		}
		r.remember()
		return true
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd:
		if r.cur < 0 || r.cur >= n {
			return true
		}
		lo, hi := r.run(r.cur)
		to := r.cur
		switch ke.Name {
		case key.NameLeftArrow, key.NameUpArrow:
			to = max(r.cur-1, lo)
		case key.NameRightArrow, key.NameDownArrow:
			to = min(r.cur+1, hi-1)
		case key.NameHome:
			to = lo
		case key.NameEnd:
			to = hi - 1
		}
		if to != r.cur {
			r.cur, r.moved = to, true
			r.remember()
		}
		return true
	}
	return false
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
	if r.grouped {
		for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameHome, key.NameEnd} {
			fs = append(fs, key.Filter{Focus: &r.park, Name: n})
		}
	}
	return fs
}

// handle takes the keys of the ring: Tab moves it, Enter and Space press the
// focused button. It reports whether the key was used.
func (r *dlgRing) handle(gtx layout.Context, ke key.Event) bool {
	if r.grouped && ke.Name != key.NameReturn && ke.Name != key.NameEnter && ke.Name != key.NameSpace {
		if r.handleGrouped(ke) {
			return true
		}
	}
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
	if r.grouped {
		r.gnew = append(r.gnew, r.gcur)
	}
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
	if r.grouped {
		r.gnew = append(r.gnew, r.gcur)
	}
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
	if r.grouped {
		r.gof, r.gnew = append(r.gof[:0], r.gnew...), r.gnew[:0]
		r.gcur = 0
	}
	if r.cur >= r.n {
		r.cur = 0
	}
}
