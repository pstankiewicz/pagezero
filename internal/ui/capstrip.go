package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// capWantDp is the height a panel that was just opened or expanded asks for:
// when less is left, the older stacked panels collapse to their strips.
const capWantDp = 150

// capState is what the capped bottom panels (Scratchpad, the result tabs,
// Git) keep between frames. When the editors would drop under their floor the
// lower panel collapses to a strip; a click, its tab or the command that
// opens the panel expands it again and collapses the older one (V60C-P16).
type capState struct {
	collapsed map[string]bool
	// prev and cur hold the stamp of every panel drawn in the last and in
	// this frame; a panel new in cur, or with another stamp, is raised.
	prev, cur map[string]string
	makeRoom  string // the panel that was raised and needs room
	// at is the column height a panel was collapsed at: the app collapses
	// them all, and one expands by itself when the column has grown by
	// capWantDp.
	at     map[string]int
	strips map[string]*capStrip
	// focusStrip is the panel that was collapsed while it had the keyboard:
	// its strip takes the keyboard when it is drawn.
	focusStrip string
}

// capStrip is the pointer and keyboard state of one collapsed strip.
type capStrip struct {
	btn, closeBtn btnState
	tag           hit
}

// raise expands a panel and asks for room for it.
func (c *capState) raise(key string) {
	delete(c.collapsed, key)
	delete(c.at, key)
	c.makeRoom = key
}

// collapse collapses a panel because the column is colH high.
func (c *capState) collapse(key string, colH int) {
	c.collapsed[key] = true
	c.at[key] = colH
}

func (c *capState) strip(key string) *capStrip {
	if c.strips == nil {
		c.strips = map[string]*capStrip{}
	}
	st := c.strips[key]
	if st == nil {
		st = &capStrip{}
		c.strips[key] = st
	}
	return st
}

// layoutCapStrip draws a collapsed panel: its name with a chevron, a close
// button, and a keyboard stop of the Tab ring. Enter, Space and a click
// expand it.
func (s *state) layoutCapStrip(gtx layout.Context, cp cappedPanel) layout.Dimensions {
	c := &s.capst
	st := c.strip(cp.key)
	w, h := gtx.Constraints.Max.X, gtx.Dp(panelRowDp)
	t := theme.Active()
	fill(gtx, image.Rect(0, 0, w, h), t.Base)
	fill(gtx, image.Rect(0, 0, w, 1), t.Border)
	closeW := h
	// Expanding hands the keyboard to the panel, as opening it by command
	// does.
	expand := func() {
		c.raise(cp.key)
		if cp.focus != nil {
			cp.focus()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	r := image.Rect(0, 1, max(w-closeW, 1), h)
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &st.tag},
			key.Filter{Focus: &st.tag, Name: key.NameReturn},
			key.Filter{Focus: &st.tag, Name: key.NameEnter},
			key.Filter{Focus: &st.tag, Name: key.NameSpace},
		)
		if !ok {
			break
		}
		if ke, isKey := ev.(key.Event); isKey && ke.State == key.Press {
			expand()
		}
	}
	if c.focusStrip == cp.key {
		c.focusStrip = ""
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
	}
	foc := gtx.Source.Focused(&st.tag)
	func() {
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.tag)
	}()
	b := btnSpec{label: cp.name, icon: icons.ChevronUp, variant: kit.Ghost, size: kit.Small, left: true,
		tip: s.tr.T("btn_expand"), tipAbove: true, focused: foc,
		semName: s.tr.TF("btn_expand_panel", map[string]any{"Name": cp.name})}
	if s.btn(gtx, &st.btn, r, b) {
		expand()
	}
	xr := image.Rect(w-closeW, 1, w, h)
	if s.btn(gtx, &st.closeBtn, xr, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close"), tipAbove: true}) {
		cp.close()
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}
