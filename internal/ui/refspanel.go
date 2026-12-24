package ui

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/syntax"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The references panel is a bottom panel that lists where a name is used,
// grouped by file. Unlike a pick list it stays open: a click or Enter on a
// use jumps there and the list stays, so the next use is one key away. While
// it is hidden nothing is drawn and nothing runs.

// refRow is a row of the panel: a file heading (item < 0) or one use.
type refRow struct {
	head string // the file of a heading
	n    int    // the number of uses under a heading
	item int    // index into refsPanel.items
}

type refsPanel struct {
	visible bool
	vis     int // list rows that fit now; 0 means panelRows
	title   string
	items   []palItem
	rows    []refRow
	// own is the file shown when the references were asked for, the one the
	// uses without a file belong to.
	own      string
	sel      int // index into rows, always a use
	top      int
	focusReq bool
	closeReq bool
	// menuReq asks for the context menu at menuAt (panel coordinates); yOff is
	// the panel's offset in the stack of bottom panels.
	menuReq bool
	menuAt  image.Point
	yOff    int
	// activated is the row to jump to, or -1.
	activated int
	clicks    rowClicks

	rowH, headerH int
	closeBtn      btnState
	chrome        listChrome

	// mouse is where the pointer rests (panel coordinates), for the tooltip of
	// a row whose text is cut; tip is that tooltip's state and tipRow the row
	// it belongs to.
	mouse   image.Point
	mouseIn bool
	tip     btnState
	tipRow  int
}

// maxRefRows bounds the rows the panel keeps.
const maxRefRows = 5000

// showRefs fills the panel and opens it. Rows without a file belong to own.
func (s *state) showRefs(title, own string, items []palItem) {
	r := &s.refs
	if len(items) > maxRefRows {
		items = items[:maxRefRows]
	}
	r.visible, r.title, r.items, r.own = true, title, items, own
	s.revealResult(resRefs)
	r.build()
	r.top, r.activated, r.focusReq, r.closeReq = 0, -1, true, false
	s.closeMenus()
}

// build groups the uses by file, in the order the files first appear.
func (r *refsPanel) build() {
	r.rows = r.rows[:0]
	groups := map[string]int{} // file -> index of its heading in rows
	var order []string
	byFile := map[string][]int{}
	for i, it := range r.items {
		f := it.file
		if f == "" {
			f = "\x00own"
		}
		if _, ok := groups[f]; !ok {
			groups[f] = len(order)
			order = append(order, f)
		}
		byFile[f] = append(byFile[f], i)
	}
	for _, f := range order {
		head := f
		if f == "\x00own" {
			head = r.ownName()
		}
		r.rows = append(r.rows, refRow{head: head, n: len(byFile[f]), item: -1})
		for _, i := range byFile[f] {
			r.rows = append(r.rows, refRow{item: i})
		}
	}
	r.sel = -1
	r.move(1)
}

func (r *refsPanel) ownName() string {
	for i := len(r.own) - 1; i >= 0; i-- {
		if r.own[i] == '/' || r.own[i] == '\\' {
			return r.own[i+1:]
		}
	}
	return r.own
}

// move selects the next use in a direction (-1 or 1), skipping headings.
func (r *refsPanel) move(d int) {
	for i := r.sel + d; i >= 0 && i < len(r.rows); i += d {
		if r.rows[i].item >= 0 {
			r.sel = i
			r.reveal()
			return
		}
	}
}

// selectEdge selects the first (first true) or the last use.
func (r *refsPanel) selectEdge(first bool) {
	if first {
		r.sel = -1
		r.move(1)
		return
	}
	r.sel = len(r.rows)
	r.move(-1)
}

func (r *refsPanel) reveal() {
	if r.sel < 0 {
		return
	}
	if r.sel < r.top {
		r.top = r.sel
		// Keep the heading in view when the first use of a file is selected.
		if r.top > 0 && r.rows[r.top-1].item < 0 {
			r.top--
		}
	}
	if r.sel >= r.top+r.nrows() {
		r.top = r.sel - r.nrows() + 1
	}
}

// nrows is how many list rows fit now.
func (r *refsPanel) nrows() int {
	if r.vis <= 0 {
		return panelRows
	}
	return r.vis
}

func (r *refsPanel) hide() {
	r.visible, r.items, r.rows, r.title = false, nil, nil, ""
}

// refsFrameKeys runs what the panel asked for: the jump to a use and the
// closing. It runs before the layout, once per frame.
func (s *state) refsPanelFrame() {
	r := &s.refs
	if !r.visible {
		return
	}
	if r.closeReq {
		r.closeReq = false
		r.hide()
		s.focus = true
		return
	}
	i := r.activated
	r.activated = -1
	if i < 0 || i >= len(r.rows) || r.rows[i].item < 0 {
		return
	}
	it := r.items[r.rows[i].item]
	switch {
	case it.file != "":
		s.openFileLine(it.file, it.line+1, it.col)
	case r.own != "":
		if s.openPath(r.own) {
			if t := s.fgroup().cur(); t != nil && t.od != nil {
				gotoPos(t.ed, it.line, it.col)
			}
		}
	}
	r.focusReq, s.focus = true, false // the list keeps the keyboard, for the next use
}

func (r *refsPanel) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: r},
		pointer.Filter{Target: r, Kinds: pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
		key.NameReturn, key.NameEnter, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: r, Name: n})
	}
	return fs
}

// click is a primary click at y (panel coordinates): it selects the row; a
// double click jumps, as Enter does.
func (r *refsPanel) click(y int, now time.Time) {
	if row := (y-r.headerH)/r.rowH + r.top; row >= 0 && row < len(r.rows) && r.rows[row].item >= 0 {
		r.sel = row
		if r.clicks.click(row, now) {
			r.activated = row
		}
	}
}

func (r *refsPanel) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(r.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				r.move(-1)
			case key.NameDownArrow:
				r.move(1)
			case key.NamePageUp:
				for range r.nrows() {
					r.move(-1)
				}
			case key.NamePageDown:
				for range r.nrows() {
					r.move(1)
				}
			case key.NameHome:
				r.selectEdge(true)
			case key.NameEnd:
				r.selectEdge(false)
			case key.NameReturn, key.NameEnter:
				r.activated = r.sel
			case key.NameEscape:
				r.closeReq = true
			}
		case pointer.Event:
			switch ev.Kind {
			case pointer.Move, pointer.Enter:
				r.mouse, r.mouseIn = ev.Position.Round(), true
			case pointer.Leave, pointer.Cancel:
				r.mouseIn = false
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: r})
				if ev.Buttons == pointer.ButtonSecondary && r.rowH > 0 && ev.Position.Y >= float32(r.headerH) {
					// A right click selects the row under the pointer and asks for a menu.
					if row := (ev.Position.Round().Y-r.headerH)/r.rowH + r.top; row >= 0 && row < len(r.rows) && r.rows[row].item >= 0 {
						r.sel = row
						r.menuReq, r.menuAt = true, ev.Position.Round()
						r.clicks.reset()
					}
					continue
				}
				if ev.Buttons != pointer.ButtonPrimary || r.rowH == 0 || ev.Position.Y < float32(r.headerH) {
					continue
				}
				r.click(ev.Position.Round().Y, gtx.Now)
			case pointer.Scroll:
				switch {
				case ev.Scroll.Y > 0:
					r.top += 3
				case ev.Scroll.Y < 0:
					r.top -= 3
				}
			}
		}
	}
}

// layoutRefs draws the panel.
func (s *state) layoutRefs(gtx layout.Context) layout.Dimensions {
	r := &s.refs
	r.rowH = gtx.Dp(20)
	r.headerH = r.rowH + gtx.Dp(2)
	r.vis = min(max((gtx.Constraints.Max.Y-r.headerH)/r.rowH, 1), panelRows)
	size := image.Pt(gtx.Constraints.Max.X, r.headerH+r.vis*r.rowH)
	if r.focusReq {
		r.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: r})
	}
	r.update(gtx)
	if r.menuReq {
		r.menuReq = false
		sel := r.sel
		s.openContext([]menuItem{{label: s.tr.T("problems_goto"), act: func() { r.activated = sel }}}, s.stackAt(r.yOff, r.menuAt))
		gtx.Execute(op.InvalidateCmd{})
	}
	r.top = min(max(r.top, 0), max(len(r.rows)-r.vis, 0))
	r.reveal()

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := tok().Editor
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, r.headerH)}.Op())
	panelSem(r.title, s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, r)
	selColor := r.chrome.begin(gtx, r, size)

	label := func(x, y, w int, txt string, c color.NRGBA) {
		if textSpy != nil {
			textSpy(txt)
		}
		lb := material.Label(s.th, unit.Sp(12), txt)
		lb.Color, lb.MaxLines = c, 1
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 1), r.rowH))
		defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
		lb.Layout(g)
	}
	pad := gtx.Dp(8)
	btnW := r.headerH - gtx.Dp(4)
	label(pad, 0, size.X-btnW-2*pad, r.title, (st.Kinds[syntax.Plain]))
	cb := image.Rect(size.X-btnW-gtx.Dp(4), gtx.Dp(2), size.X-gtx.Dp(4), gtx.Dp(2)+btnW)
	if s.ownClose() && s.btn(gtx, &r.closeBtn, cb, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("refs_close")}) {
		r.closeReq = true
	}

	gutW := gtx.Dp(56)
	tipped := false
	for i := 0; i < r.vis && r.top+i < len(r.rows); i++ {
		idx := r.top + i
		rw := r.rows[idx]
		y := r.headerH + i*r.rowH
		if rw.item < 0 {
			head := rw.head + "  (" + strconv.Itoa(rw.n) + ")"
			semOnly(gtx, image.Rect(0, y, size.X, y+r.rowH), sem{label: head})
			label(pad, y, size.X-2*pad, head, (st.Kinds[syntax.Label]))
			continue
		}
		if idx == r.sel {
			paint.FillShape(gtx.Ops, selColor, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+r.rowH)}.Op())
		}
		it := r.items[rw.item]
		semOnly(gtx, image.Rect(0, y, size.X, y+r.rowH), listRowSem(strconv.Itoa(it.line+1)+", "+it.title, idx == r.sel))
		label(2*pad, y, gutW, strconv.Itoa(it.line+1), (st.GutterText))
		tw := size.X - 2*pad - gutW - pad
		label(2*pad+gutW, y, tw, it.title, (st.Kinds[syntax.Plain]))
		if tw > 0 && s.textW(gtx, it.title, unit.Sp(12)) > tw {
			// Cut with an ellipsis: the whole text in a tooltip.
			cr := image.Rect(2*pad+gutW, y, 2*pad+gutW+tw, y+r.rowH)
			if r.mouseIn && r.mouse.In(cr) {
				if !r.tip.hover || r.tipRow != idx {
					r.tip.since = gtx.Now
				}
				r.tip.hover, r.tipRow, tipped = true, idx, true
				s.hoverTip(gtx, &r.tip, cr, it.title, "", false)
			}
		}
	}
	if !tipped {
		r.tip.hover = false
	}
	return layout.Dimensions{Size: size}
}

// stepRef jumps to the next (1) or previous (-1) use of the References panel,
// wrapping round at the ends. The editor keeps the keyboard.
func (s *state) stepRef(d int) {
	r := &s.refs
	if !r.visible || len(r.rows) == 0 {
		return
	}
	before := r.sel
	r.move(d)
	if r.sel == before { // at an end: wrap
		r.selectEdge(d > 0)
	}
	r.activated = r.sel
	s.refsPanelFrame()
	r.focusReq, s.focus = false, true
	s.showResult(resRefs) // the selected use shows in its tab
}
