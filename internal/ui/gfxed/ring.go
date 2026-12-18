package gfxed

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/theme"
)

// The keyboard ring of the chrome is a list of groups, like the toolbars of
// common UI guidelines (roving focus): Tab and Shift+Tab move between the
// groups (the history buttons, the tools, the colour slots, the swatches,
// the options of the kind, a stepper, ...), the arrows move inside a group,
// and the group remembers the control it was left on. A stepper is a group
// of its own, so its arrows keep changing the value. A group is a run of
// stops that were drawn with the same grp; a gap of a flow starts a new one.

// Groups are numbered by the part of the window they are drawn in; the gaps
// of a flow count up from the base.
const (
	grpTop      = 100 * (iota + 1) // the bar on top
	grpTools                       // the tool palette at the left
	grpSlots                       // the colour slots
	grpSwatches                    // the 16 colours
	grpKind                        // the options of the kind
	grpLive                        // live editing
	grpAnim                        // the animation bar
	grpMux                         // the multiplexer
	grpTiles                       // the bars of a tile/map project
	grpMeta                        // the name, tag and sizes of a tile
	grpTileLive                    // live editing of a tile/map project
	grpMapStop                     // the map of a tile/map project
	grpMuxList                     // the placements of the multiplexer
	grpMuxGraph                    // the raster lines of the multiplexer
)

// ringAdd puts the control into the ring, draws its focus ring when it is
// the one the keyboard is on, and scrolls it into view when the ring just
// moved to it.
func (e *Editor) ringAdd(gtx layout.Context, r image.Rectangle, c *ctl, width int) {
	cc := *c
	cc.grp = e.grp
	if c.kind == cStep && !c.join {
		cc.grp = -(len(e.ringBuild) + 1) // a stepper is a group of its own
	}
	if e.ring == len(e.ringBuild) {
		outline(gtx, r, theme.Active().Focus, width)
		e.ringAt, e.ringClip = r, image.Rectangle{}
		if e.scrollTo != nil {
			e.ringClip = e.scrollVis
		}
		e.revealRing(gtx, r)
	}
	e.ringBuild = append(e.ringBuild, cc)
}

// revealRing scrolls the panel the focused control is in so that the control
// is in view (once; the layout clamps the scroll).
func (e *Editor) revealRing(gtx layout.Context, r image.Rectangle) {
	if !e.ringReveal {
		return
	}
	e.ringReveal = false
	if e.scrollTo == nil {
		return
	}
	v, pad, d := e.scrollVis, gtx.Dp(8), 0
	switch {
	case r.Min.Y < v.Min.Y:
		d = r.Min.Y - v.Min.Y - pad
	case r.Max.Y > v.Max.Y:
		d = r.Max.Y - v.Max.Y + pad
	}
	if d != 0 {
		*e.scrollTo += d
		gtx.Execute(op.InvalidateCmd{})
	}
}

// setRing puts the ring on stop i (-1: the canvas) and remembers it.
func (e *Editor) setRing(i int) {
	e.ring = i
	e.ringReveal = i >= 0
	if i >= 0 {
		e.tiles.mapFocus = false // the map has the keys only on its own stop
	}
	e.ringID = ""
	if i >= 0 && i < len(e.ringList) {
		c := e.ringList[i]
		e.ringID = c.id
		if e.ringMem == nil {
			e.ringMem = map[int]string{}
		}
		e.ringMem[c.grp] = c.id
	}
}

// fixRing is called when the list of stops was rebuilt: the ring stays on
// the control it was on (the list may have shrunk or moved it), or on the
// nearest stop that is left.
func (e *Editor) fixRing() {
	n := len(e.ringList)
	if e.ring < 0 {
		return
	}
	if n == 0 {
		e.ring, e.ringID = -1, ""
		return
	}
	if e.ring < n && e.ringList[e.ring].id == e.ringID {
		return
	}
	if e.ringID != "" {
		for i := range e.ringList {
			if e.ringList[i].id == e.ringID {
				e.ring = i
				return
			}
		}
	}
	e.ring = min(e.ring, n-1)
	e.ringID = e.ringList[e.ring].id
}

// runOf is the first stop and the one after the last of the group stop i is
// in.
func (e *Editor) runOf(i int) (lo, hi int) {
	g := e.ringList[i].grp
	lo, hi = i, i+1
	for lo > 0 && e.ringList[lo-1].grp == g {
		lo--
	}
	for hi < len(e.ringList) && e.ringList[hi].grp == g {
		hi++
	}
	return lo, hi
}

// enterRun puts the ring on the control of the group at lo that the ring was
// on when it left the group, or on the first one.
func (e *Editor) enterRun(lo, hi int) {
	to := lo
	if id, ok := e.ringMem[e.ringList[lo].grp]; ok {
		for i := lo; i < hi; i++ {
			if e.ringList[i].id == id {
				to = i
				break
			}
		}
	}
	e.setRing(to)
}

// ringHasNext says whether Tab has a group to go to.
func (e *Editor) ringHasNext() bool {
	n := len(e.ringList)
	if n == 0 {
		return false
	}
	if e.ring < 0 {
		return true
	}
	if e.ring >= n {
		return false
	}
	_, hi := e.runOf(e.ring)
	return hi < n
}

// ringKey takes the keys of the chrome ring: Tab and Shift+Tab move it over
// the groups of controls (and back to the canvas), the arrows move inside a
// group, Enter or Space presses the control it is on (Shift presses a
// swatch's secondary action, the paper), Escape leaves it. The arrows change
// a stepper.
// It tells whether it used the key.
func (e *Editor) ringKey(gtx layout.Context, ke key.Event) bool {
	n := len(e.ringList)
	switch ke.Name {
	case key.NameTab:
		// The canvas is the first stop (-1), the groups follow in the
		// order they are drawn. Tab on the last group and Shift+Tab on the
		// canvas are not taken (the filters leave them out), so the window
		// moves the focus to the next or the previous pane.
		e.ring = min(e.ring, n-1)
		if ke.Modifiers.Contain(key.ModShift) {
			switch {
			case e.ring < 0:
				return false
			default:
				lo, _ := e.runOf(e.ring)
				if lo == 0 {
					e.setRing(-1)
				} else {
					plo, phi := e.runOf(lo - 1)
					e.enterRun(plo, phi)
				}
			}
		} else {
			if !e.ringHasNext() {
				return false
			}
			if e.ring < 0 {
				_, hi := e.runOf(0)
				e.enterRun(0, hi)
			} else {
				_, hi := e.runOf(e.ring)
				_, nhi := e.runOf(hi)
				e.enterRun(hi, nhi)
			}
		}
		gtx.Execute(op.InvalidateCmd{})
		return true
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd:
		if e.onMapStop() {
			return false // the map's own keys (mapkbd.go)
		}
		// On a stepper the arrows change the value; on any other control
		// they move inside its group and never move the pixel cursor.
		if e.ring < 0 || e.ring >= n {
			return false
		}
		c := e.ringList[e.ring]
		if c.kind == cMuxList || c.kind == cMuxGraph {
			e.muxKey(gtx, c.kind, ke.Name)
			return true
		}
		if c.kind == cStep && c.join {
			// A stepper among others: Up and Down move between the
			// controls of the group, Left and Right change the value.
			switch ke.Name {
			case key.NameLeftArrow, key.NameRightArrow:
				if c.act != nil && !c.off {
					d := 1
					if ke.Name == key.NameLeftArrow {
						d = -1
					}
					c.act(e, d)
					gtx.Execute(op.InvalidateCmd{})
				}
				return true
			}
		}
		if c.kind == cStep && !c.join {
			if c.act != nil && !c.off && ke.Name != key.NameHome && ke.Name != key.NameEnd {
				d := 1
				if ke.Name == key.NameLeftArrow || ke.Name == key.NameDownArrow {
					d = -1
				}
				c.act(e, d)
				gtx.Execute(op.InvalidateCmd{})
			}
			return true
		}
		lo, hi := e.runOf(e.ring)
		to := e.ring
		switch ke.Name {
		case key.NameLeftArrow, key.NameUpArrow:
			to = max(e.ring-1, lo)
		case key.NameRightArrow, key.NameDownArrow:
			to = min(e.ring+1, hi-1)
		case key.NameHome:
			to = lo
		case key.NameEnd:
			to = hi - 1
		}
		if to != e.ring {
			e.setRing(to)
			gtx.Execute(op.InvalidateCmd{})
		}
		return true
	case key.NameEscape:
		if e.ring >= 0 && !e.strokeOn() {
			e.setRing(-1)
			gtx.Execute(op.InvalidateCmd{})
			return true
		}
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if e.ring >= 0 && e.ring < n && !e.onMapStop() {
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

// strokeOn says a stroke or a shape is being made (Escape ends it first).
func (e *Editor) strokeOn() bool {
	return e.drawing || (e.Kind == KindTiles && (e.tiles.painting != 0 || e.tiles.kbdPaint))
}
