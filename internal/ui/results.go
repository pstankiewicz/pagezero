package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// resultKind is one of the result panels that share the bottom result area
// (V60B-P8): Find in Files, References, Bookmarks and Local history. They do
// not stack: each open one is a tab, and only the active tab is drawn.
type resultKind uint8

const (
	resFind resultKind = iota // the find bar in files mode, with its results
	resRefs
	resBookmarks
	resHistory
	resBasicProf // the BASIC line profile (bcpanel.go)
	resultKinds
)

// resultTabs is the state of the shared result area.
type resultTabs struct {
	// order holds the open result panels, in the order they were opened.
	order []resultKind
	// active is the panel the area shows.
	active resultKind
	// was says which panels were open at the last sync, to tell a newly
	// opened one.
	was [resultKinds]bool
	// want is a panel a command asked to show, plus one; 0 is none.
	want int
	// tabs and close are the tab buttons and their close buttons; rects are
	// where the tabs were drawn (area coordinates), for tests.
	tabs, close [resultKinds]btnState
	rects       [resultKinds]image.Rectangle
	closeR      [resultKinds]image.Rectangle // the close button of each tab, in tab row coordinates
	tabH        int                          // the height of the tab row; 0 with fewer than two tabs
	yOff        int                          // the area's offset in the stack of bottom panels
	// inTabs is set while the active panel is drawn under the tab row: the
	// tab's close button stands for the panel's own, which is not drawn.
	inTabs bool
}

// resultTabMin is how many open result panels bring up the tab row. One
// panel is drawn as it always was, with its own header.
const resultTabMin = 2

// showResult makes a result panel the active tab once it is open (a command
// asked for it).
func (s *state) showResult(k resultKind) { s.res.want = int(k) + 1 }

// revealResult is showResult for a command that opens the panel: a collapsed
// result area expands, as its tab may be the active one already, which the
// area's stamp would not notice. Stepping through matches keeps showResult, so
// it does not take back room the user gave up.
func (s *state) revealResult(k resultKind) {
	s.showResult(k)
	if s.capst.collapsed["results"] {
		s.capst.raise("results")
	}
}

// resultOpen says whether the result panel k is open.
func (s *state) resultOpen(k resultKind) bool {
	switch k {
	case resFind:
		return s.fb.open && s.fb.files
	case resRefs:
		return s.refs.visible
	case resBookmarks:
		return s.bm.visible
	case resHistory:
		return s.lh.p.visible
	case resBasicProf:
		return s.bc.panel.visible
	}
	return false
}

// resultName is the tab name of a result panel.
func (s *state) resultName(k resultKind) string {
	switch k {
	case resFind:
		return s.tr.T("cmd_edit_findInFiles")
	case resRefs:
		return s.tr.T("panel_name_refs")
	case resBookmarks:
		return s.tr.T("panel_name_bookmarks")
	case resHistory:
		return s.tr.T("panel_name_history")
	case resBasicProf:
		return s.tr.T("panel_name_basic_profile")
	}
	return ""
}

// syncResults follows the panels' own visibility: a newly opened panel gets
// a tab at the end and becomes active; a closed one loses its tab, and the
// most recently opened of the rest becomes active.
func (s *state) syncResults() {
	r := &s.res
	for k := range resultKinds {
		open := s.resultOpen(k)
		switch {
		case open && !r.was[k]:
			r.order = append(r.order, k)
			r.active = k
		case !open && r.was[k]:
			for i, o := range r.order {
				if o == k {
					r.order = append(r.order[:i], r.order[i+1:]...)
					break
				}
			}
		}
		r.was[k] = open
	}
	if r.want > 0 {
		if k := resultKind(r.want - 1); s.resultOpen(k) {
			r.active = k
		}
		r.want = 0
	}
	if !s.resultOpen(r.active) && len(r.order) > 0 {
		r.active = r.order[len(r.order)-1]
	}
}

// ownClose says a result panel draws its own close button: it is not shown
// as a tab, whose close button would say the same.
func (s *state) ownClose() bool { return !s.res.inTabs }

// focusResult moves the keyboard into the result panel k.
func (s *state) focusResult(k resultKind) {
	switch k {
	case resFind:
		s.fb.focusFind = true
	case resRefs:
		s.refs.focusReq = true
	case resBookmarks:
		s.bm.focusReq = true
	case resHistory:
		s.lh.p.focusReq = true
	case resBasicProf:
		s.bc.panel.focusReq = true
	}
	s.focus = false
}

// closeResult closes the result panel k as its own close button does: the
// keyboard goes back to the editor.
func (s *state) closeResult(k resultKind) {
	switch k {
	case resFind:
		s.closeFind()
	case resRefs:
		s.refs.closeReq = true
	case resBookmarks:
		s.bm.closeReq = true
	case resHistory:
		s.lh.p.closeReq = true
	case resBasicProf:
		s.bc.panel.closeReq = true
	}
}

// hideResult closes the result panel k at once, without moving the keyboard
// (the editor floor needs the room this frame).
func (s *state) hideResult(k resultKind) {
	switch k {
	case resFind:
		s.closeFind()
	case resRefs:
		s.refs.hide()
	case resBookmarks:
		s.bm.hide()
	case resHistory:
		s.lh.p.hide()
	case resBasicProf:
		s.bc.panel.hide()
	}
}

// resultsFocused says the keyboard is in the result area.
func (s *state) resultsFocused() bool {
	if s.gtx.Ops == nil {
		return false
	}
	src := s.gtx.Source
	switch s.res.active {
	case resFind:
		b := &s.fb
		return src.Focused(&b.find) || src.Focused(&b.rep) || src.Focused(&b.glob) || src.Focused(&b.list)
	case resRefs:
		return src.Focused(&s.refs)
	case resBookmarks:
		return src.Focused(&s.bm)
	case resHistory:
		return src.Focused(&s.lh.p)
	case resBasicProf:
		return src.Focused(&s.bc.panel)
	}
	return false
}

// stepResultTab shows the next (1) or previous (-1) result tab, wrapping
// round, and keeps the keyboard in the area. It is what the tab order keys
// (Ctrl+PageDown, Ctrl+PageUp) do while the keyboard is in the result area.
func (s *state) stepResultTab(dir int) bool {
	r := &s.res
	n := len(r.order)
	if n < resultTabMin || !s.resultsFocused() {
		return false
	}
	at := 0
	for i, k := range r.order {
		if k == r.active {
			at = i
		}
	}
	r.active = r.order[((at+dir)%n+n)%n]
	s.focusResult(r.active)
	return true
}

// layoutResults draws the result area: the tab row when two or more result
// panels are open, then the active panel. yOff is the area's offset in the
// stack of bottom panels.
func (s *state) layoutResults(gtx layout.Context, yOff int) layout.Dimensions {
	r := &s.res
	r.tabH, r.yOff = 0, yOff
	r.rects = [resultKinds]image.Rectangle{}
	w := gtx.Constraints.Max.X
	if len(r.order) >= resultTabMin {
		r.tabH = gtx.Dp(panelRowDp)
		s.layoutResultTabs(gtx, w)
	}
	g := gtx
	g.Constraints.Min.Y = 0
	g.Constraints.Max.Y = max(gtx.Constraints.Max.Y-r.tabH, 0)
	yOff += r.tabH
	var d layout.Dimensions
	r.inTabs = r.tabH > 0
	defer func() { r.inTabs = false }()
	func() {
		defer op.Offset(image.Pt(0, r.tabH)).Push(gtx.Ops).Pop()
		switch r.active {
		case resFind:
			d = s.layoutFindBar(g)
		case resRefs:
			s.refs.yOff = yOff
			d = s.layoutRefs(g)
		case resBookmarks:
			s.bm.yOff = yOff
			d = s.layoutBookmarks(g)
		case resHistory:
			s.lh.p.yOff = yOff
			d = s.layoutLocalHistory(g)
		case resBasicProf:
			s.bc.panel.yOff = yOff
			d = s.layoutBasicProfile(g)
		}
	}()
	return layout.Dimensions{Size: image.Pt(w, r.tabH+d.Size.Y)}
}

// layoutResultTabs draws the tab row of the result area in the look of the
// debug dock's panel tabs: the active tab on the selection colour, a hover
// tint on the others, and a close button on every tab.
func (s *state) layoutResultTabs(gtx layout.Context, width int) {
	r := &s.res
	t := theme.Active()
	h := r.tabH
	fill(gtx, image.Rect(0, 0, width, h), t.Base)
	fill(gtx, image.Rect(0, h-1, width, h), t.Border)
	panelSem(s.tr.T("results_tabs"), s.tr.T("a11y_panel")).add(gtx.Ops)
	pad, gap := gtx.Dp(6), gtx.Dp(2)
	th := kit.Height(gtx, kit.Small)
	cy := (h - 1) / 2
	xs := th // the close button is square
	n := len(r.order)
	// Every tab gets its name's width, or an even share of the row when the
	// names do not all fit; a cut name ends with an ellipsis.
	share := max((width-2*pad-(n-1)*gap)/max(n, 1), xs+gtx.Dp(24))
	x := pad
	for _, k := range r.order {
		name := s.resultName(k)
		tw := gtx.Dp(10) + s.textW(gtx, name, dockChromeSp) + gtx.Dp(4) + xs
		tw = min(tw, share)
		rect := image.Rect(x, cy-th/2, x+tw, cy-th/2+th)
		r.rects[k] = rect
		on := k == r.active
		st := &r.tabs[k]
		fg := t.TextSecondary
		switch {
		case on:
			kit.FillRRect(gtx.Ops, rect, gtx.Dp(theme.RadiusButton-2), t.Selection)
			fg = t.OnSelection(t.Text)
		case st.hover:
			kit.FillRRect(gtx.Ops, rect, gtx.Dp(theme.RadiusButton-2), t.Hover)
			fg = t.Text
		}
		if s.pressArea(gtx, st, rect, false, sem{role: roleTab, label: name, selected: on}) {
			r.active = k
			s.focusResult(k)
			gtx.Execute(op.InvalidateCmd{})
		}
		s.drawText(gtx, image.Pt(rect.Min.X+gtx.Dp(10), cy-s.textH(gtx, dockChromeSp)/2), name, dockChromeSp, fg, max(tw-gtx.Dp(14)-xs, 1))
		xr := image.Rect(rect.Max.X-xs, rect.Min.Y, rect.Max.X, rect.Max.Y)
		r.closeR[k] = xr
		if s.btn(gtx, &r.close[k], xr, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close"), tipAbove: true}) {
			s.closeResult(k)
			gtx.Execute(op.InvalidateCmd{})
		}
		x += tw + gap
	}
}
