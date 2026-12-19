package ui

import (
	"image"
	"image/color"
	"pagezero/internal/ui/kit"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// A modal is a small question over the window: "Save changes?", "Delete?",
// the About box. It blocks the rest of the window until answered. Every
// confirmation has the same parts: a title, a sentence, and buttons at the
// right. The default button is primary (accent fill) and has the focus
// ring; a button that loses work or data (danger) has the theme's Error
// colour and is never the default, so Enter always takes the safe choice.
// Escape cancels; Tab, Shift+Tab and the arrows move the focus.

type modalBtn struct {
	label  string
	act    func() // nil: only closes the box
	def    bool   // Enter presses it
	cancel bool   // Escape presses it
	danger bool   // loses work or data: Error colour, never the default
	enter  bool   // a danger button that is the default anyway (Replace in Files)
}

type modalState struct {
	prev       event.Tag // the focus owner before the question opened
	title, msg string
	btns       []modalBtn
	sel        int
	hover      int // the button under the pointer, -1 for none
	focus      bool
	tag        *hit // its own allocation: a tag that points into the struct would keep the buttons' closures (and the tabs they name) alive after the box closed
	scrim      hit
	hits       []*hit
	// rows is an optional scrollable list under the message (the uses a
	// rename changes); top is its first visible row.
	rows   []modalRow
	top    int
	listAr hit
	msgAr  hit // the wheel over a message taller than the window
	msgTop int // how far that message is scrolled, px
	// msgKey is the scroll the keys asked for since the last frame: rows
	// (Up, Down) and pages (PageUp, PageDown); the layout knows the sizes.
	msgRows, msgPages int
	// opts are choice rows under the message (the Open .prg as Project
	// dialog): each shows its choices side by side. osel is the row the
	// arrow keys work on; Up and Down move it, Left and Right change its
	// choice.
	opts []*modalOpt
	osel int
}

// modalOpt is one row of choices of a modal: a label and the choices, one
// of them picked (sel).
type modalOpt struct {
	label   string
	choices []string
	sel     int
	hits    []*hit
}

// pick moves the choice by d, wrapping around.
func (o *modalOpt) pick(d int) {
	if n := len(o.choices); n > 0 {
		o.sel = (o.sel + d + n) % n
	}
}

// modalRow is one line of a modal's list: a muted prefix, the text, and the
// byte range of text to mark (hl[1] <= hl[0]: none).
type modalRow struct {
	prefix, text string
	hl           [2]int
}

// modalListRows is how many rows of the list show at once.
const modalListRows = 10

// showModal opens a question. The box closes before a button's action runs,
// so the action may open another.
func (s *state) showModal(title, msg string, btns ...modalBtn) {
	s.showModalList(title, msg, nil, btns...)
}

// showModalList is showModal with a scrollable list of rows under the message.
func (s *state) showModalList(title, msg string, rows []modalRow, btns ...modalBtn) {
	s.showModalFull(title, msg, rows, nil, btns...)
}

// showModalOpts is showModal with rows of choices under the message. The
// buttons' actions read the choices from opts.
func (s *state) showModalOpts(title, msg string, opts []*modalOpt, btns ...modalBtn) {
	s.showModalFull(title, msg, nil, opts, btns...)
}

func (s *state) showModalFull(title, msg string, rows []modalRow, opts []*modalOpt, btns ...modalBtn) {
	s.closeMenus()
	s.pal.open = false
	// The focus owner to give back: the one before the first question of a
	// chain (a button's action may open the next question at once).
	prev := s.focusNow
	if s.focusRestore != nil {
		prev, s.focusRestore = s.focusRestore, nil
	}
	m := &modalState{tag: new(hit), prev: prev, title: title, msg: msg, rows: rows, opts: opts, btns: btns, focus: true, hover: -1}
	for _, o := range opts {
		for range o.choices {
			o.hits = append(o.hits, new(hit))
		}
	}
	m.sel = modalDefault(btns)
	for range btns {
		m.hits = append(m.hits, new(hit))
	}
	s.modalTags[1] = s.modalTags[0]
	s.modalTags[0] = m.tag
	s.modal = m
}

// modalDefault is the button Enter presses first: the one marked def,
// unless it is a danger button; then the cancel button, else the first
// button that is not a danger.
func modalDefault(btns []modalBtn) int {
	for i, b := range btns {
		if b.def && (!b.danger || b.enter) {
			return i
		}
	}
	for i, b := range btns {
		if b.cancel && !b.danger {
			return i
		}
	}
	for i, b := range btns {
		if !b.danger {
			return i
		}
	}
	return 0
}

// modalVariant is the look of a button of the box: danger buttons in the
// Error colour, the default button primary, the others secondary.
func modalVariant(btns []modalBtn, i, def int) kit.Variant {
	switch {
	case btns[i].danger:
		return kit.Danger
	case i == def:
		return kit.Primary
	}
	return kit.Secondary
}

func (s *state) answerModal(i int) {
	m := s.modal
	if m == nil || i < 0 || i >= len(m.btns) {
		return
	}
	s.modal = nil
	s.focusRestore = m.prev
	if act := m.btns[i].act; act != nil {
		act()
	}
}

func (s *state) cancelModal() {
	m := s.modal
	for i, b := range m.btns {
		if b.cancel {
			s.answerModal(i)
			return
		}
	}
	s.modal = nil
	s.focusRestore = m.prev
}

// focusFrame runs at the start of a frame. It tracks who owns the keyboard
// (never the question box itself), gives the focus back to that owner after
// a question closed, and when that owner is gone falls back to refocusUnder.
func (s *state) focusFrame(gtx layout.Context) {
	if t := s.focusCheck; t != nil {
		s.focusCheck = nil
		if !gtx.Source.Focused(t) {
			s.refocusUnder()
		}
	}
	cur := gtx.Source.FocusTag()
	isModal := cur != nil && (cur == s.modalTags[0] || cur == s.modalTags[1])
	if !isModal {
		s.focusNow = cur
	}
	if s.softCheck {
		s.softCheck = false
		if cur == nil && s.modal == nil {
			s.refocus() // the remembered owner is gone
		}
	}
	if t := s.softRestore; t != nil {
		s.softRestore = nil
		// Only when nothing else asked for the keyboard in the meantime.
		if cur == nil || cur == &s.menu.tag || cur == &s.toasts.tag {
			gtx.Execute(key.FocusCmd{Tag: t})
			s.softCheck = true
		}
	}
	if s.modal == nil && s.focusRestore != nil {
		t := s.focusRestore
		s.focusRestore = nil
		if t == s.modalTags[0] || t == s.modalTags[1] {
			s.refocusUnder()
			return
		}
		gtx.Execute(key.FocusCmd{Tag: t})
		s.focusCheck = t
	} else if s.modal == nil && s.focusRestore == nil && isModal {
		s.refocusUnder() // a question closed without a known owner
	}
}

// returnFocus gives the keyboard back to the owner it had before a menu or
// the toast stack took it (ux-principles 6.2): the Problems panel, a list,
// an editor. With no known owner it goes to the editor. It is skipped when
// something else asks for the keyboard in the next frame.
func (s *state) returnFocus(t event.Tag) {
	if t == nil {
		s.refocus()
		return
	}
	s.softRestore = t // if the owner no longer exists, focusFrame falls back to the editor
}

// refocusUnder gives the keyboard back after a question closed: to the
// dialog that was open under it (the topmost, in drawing order), else to
// the editor. Dialogs keep their own focus requests, so this asks each one.
func (s *state) refocusUnder() {
	switch {
	case s.td != nil:
		s.td.req = true
	case s.disk.rel.open:
		s.disk.rel.focus = true
	case s.setd.open:
		s.setd.focus = true
	case s.xt.open:
		s.xt.focus = true
	case s.rw.open:
		s.rw.focusReq = true
	case s.exw.open:
		s.exw.focus = true
	case s.np.open:
		s.np.focus = true
	default:
		s.refocus()
	}
}

// layoutModal draws the box over the window.
func (s *state) layoutModal(gtx layout.Context) {
	m := s.modal
	if m == nil {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &m.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room

	if m.focus {
		m.focus = false
		gtx.Execute(key.FocusCmd{Tag: m.tag})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameReturn, key.NameEnter, key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameTab, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: m.tag, Name: n, Optional: key.ModShift})
	}
	fs = append(fs, key.FocusFilter{Target: m.tag})
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		n := len(m.btns)
		switch ke.Name {
		case key.NameEscape:
			s.cancelModal()
			return
		case key.NameReturn, key.NameEnter, key.NameSpace:
			s.answerModal(m.sel)
			return
		case key.NameLeftArrow, key.NameRightArrow:
			d := 1
			if ke.Name == key.NameLeftArrow {
				d = -1
			}
			if len(m.opts) > 0 {
				m.opts[m.osel].pick(d)
			} else {
				m.sel = (m.sel + n + d) % n
			}
		case key.NameUpArrow, key.NameDownArrow:
			if k := len(m.opts); k > 0 {
				if ke.Name == key.NameUpArrow {
					m.osel = (m.osel + k - 1) % k
				} else {
					m.osel = (m.osel + 1) % k
				}
			} else if ke.Name == key.NameUpArrow {
				m.msgRows--
			} else {
				m.msgRows++
			}
		case key.NamePageUp:
			m.msgPages--
		case key.NamePageDown:
			m.msgPages++
		case key.NameTab:
			if ke.Modifiers&key.ModShift != 0 {
				m.sel = (m.sel + n - 1) % n
			} else {
				m.sel = (m.sel + 1) % n
			}
		}
	}

	pad := gtx.Dp(16)
	wantW := unit.Dp(460)
	if len(m.rows) > 0 {
		wantW = 640
	}
	if len(m.opts) > 0 {
		wantW = 600
	}
	boxW := min(gtx.Dp(wantW), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	titleSp, bodySp := unit.Sp(14), unit.Sp(13)

	// The message wraps: measure its height.
	msg := material.Label(s.th, bodySp, m.msg)
	msg.Color = tok().Text
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(innerW, 1<<16)}
	rec := op.Record(gtx.Ops)
	md := msg.Layout(g)
	rec.Stop()

	titleH := s.textH(gtx, titleSp)
	btnH, gap := gtx.Dp(28), gtx.Dp(12)
	rowH := s.textH(gtx, bodySp) + gtx.Dp(2)
	listN := min(len(m.rows), modalListRows)
	listH := 0
	if listN > 0 {
		listH = listN*rowH + gap
	}
	chipH := gtx.Dp(26)
	optsH := 0
	if len(m.opts) > 0 {
		optsH = gap
		for _, o := range m.opts {
			optsH += s.modalOptLines(gtx, o, s.modalOptLabelW(gtx, m), innerW).rows * (chipH + gtx.Dp(6))
		}
	}
	// A message taller than the window scrolls inside its box.
	msgH := md.Size.Y
	if over := pad + titleH + gap + msgH + listH + optsH + gap*2 + btnH + pad - (win.Y - 2*gtx.Dp(12)); over > 0 {
		msgH = max(msgH-over, 2*rowH)
	}
	boxH := pad + titleH + gap + msgH + listH + optsH + gap*2 + btnH + pad
	box := image.Rect((win.X-boxW)/2, max((win.Y-boxH)/3, 0), (win.X+boxW)/2, max((win.Y-boxH)/3, 0)+boxH)
	_ = areaS(gtx, m.tag, box, pointer.Press, pointer.CursorDefault, s.dlgSem(m.title)) // also takes the key focus
	kit.Card(gtx.Ops, gtx, box)
	s.toasts.dlg = s.toasts.dlg.Union(box)

	s.drawRunFont(gtx, image.Pt(box.Min.X+pad, box.Min.Y+pad), m.title, titleSp, tok().Text, innerW, font.Font{Typeface: s.th.Face, Weight: font.Bold})
	func() {
		mr := image.Rect(box.Min.X+pad, box.Min.Y+pad+titleH+gap, box.Max.X-pad, box.Min.Y+pad+titleH+gap+msgH)
		m.msgTop = min(max(m.msgTop+m.msgRows*rowH+m.msgPages*max(msgH-2*rowH, rowH), 0), md.Size.Y-msgH)
		m.msgRows, m.msgPages = 0, 0
		if msgH < md.Size.Y {
			for _, ev := range area(gtx, &m.msgAr, mr, pointer.Scroll, pointer.CursorDefault) {
				if ev.Kind == pointer.Scroll {
					m.msgTop = min(max(m.msgTop+int(ev.Scroll.Y)*rowH, 0), md.Size.Y-msgH)
				}
			}
			defer clip.Rect(mr).Push(gtx.Ops).Pop()
		}
		defer op.Offset(image.Pt(mr.Min.X, mr.Min.Y-m.msgTop)).Push(gtx.Ops).Pop()
		msg.Layout(g)
	}()
	// A cue under a message with more text below the box.
	if m.msgTop < md.Size.Y-msgH {
		// With choice rows Up and Down move the rows; the wheel, PageUp and PageDown
		// scroll, and the cue names PageDown.
		cue := s.tr.T("modal_more")
		if len(m.opts) > 0 {
			cue = s.tr.T("modal_more_opts")
		}
		cy := box.Min.Y + pad + titleH + gap + msgH - rowH
		fill(gtx, image.Rect(box.Min.X+pad, cy, box.Max.X-pad, cy+rowH), tok().Overlay)
		s.drawText(gtx, image.Pt(box.Min.X+pad, cy+s.vcenter(gtx, bodySp, rowH)), cue, bodySp, tok().Accent, innerW)
	}

	if listN > 0 {
		m.top = min(max(m.top, 0), len(m.rows)-listN)
		lr := image.Rect(box.Min.X+pad, box.Min.Y+pad+titleH+gap+msgH+gap, box.Max.X-pad, box.Min.Y+pad+titleH+gap+msgH+gap+listN*rowH)
		fill(gtx, lr, tok().Base)
		for _, ev := range area(gtx, &m.listAr, lr, pointer.Scroll, pointer.CursorDefault) {
			if ev.Kind == pointer.Scroll {
				switch {
				case ev.Scroll.Y > 0:
					m.top += 3
				case ev.Scroll.Y < 0:
					m.top -= 3
				}
			}
		}
		m.top = min(max(m.top, 0), len(m.rows)-listN)
		for i := 0; i < listN; i++ {
			r := m.rows[m.top+i]
			x, y := lr.Min.X+gtx.Dp(4), lr.Min.Y+i*rowH
			maxW := lr.Max.X - gtx.Dp(8) - x
			seg := func(t string, c color.NRGBA, bold bool) {
				if t == "" || maxW <= 0 {
					return
				}
				w := s.textW(gtx, t, bodySp)
				f := font.Font{Typeface: s.th.Face}
				if bold {
					f.Weight = font.Bold
				}
				s.drawRunFont(gtx, image.Pt(x, y), t, bodySp, c, maxW, f)
				x += w
				maxW -= w
			}
			seg(r.prefix, tok().TextSecondary, false)
			if r.hl[1] > r.hl[0] && r.hl[1] <= len(r.text) {
				seg(r.text[:r.hl[0]], tok().Text, false)
				seg(r.text[r.hl[0]:r.hl[1]], tok().Accent, true)
				seg(r.text[r.hl[1]:], tok().Text, false)
			} else {
				seg(r.text, tok().Text, false)
			}
		}
		if len(m.rows) > listN {
			track := lr.Dy()
			bar := max(track*listN/len(m.rows), gtx.Dp(8))
			by := lr.Min.Y + (track-bar)*m.top/max(len(m.rows)-listN, 1)
			fill(gtx, image.Rect(lr.Max.X-gtx.Dp(3), by, lr.Max.X, by+bar), tok().TextSecondary)
		}
	}

	if len(m.opts) > 0 {
		s.layoutModalOpts(gtx, m, image.Pt(box.Min.X+pad, box.Min.Y+pad+titleH+gap+msgH+gap+listH), chipH, innerW)
	}

	// Buttons, right-aligned.
	bw := make([]int, len(m.btns))
	total := 0
	for i, b := range m.btns {
		bw[i] = s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14)
		total += bw[i] + gtx.Dp(8)
	}
	x := box.Max.X - pad - total + gtx.Dp(8)
	y := box.Max.Y - pad - btnH
	for i, b := range m.btns {
		r := image.Rect(x, y, x+bw[i], y+btnH)
		for _, pe := range areaS(gtx, m.hits[i], r, pointer.Press|pointer.Enter|pointer.Leave|pointer.Cancel, pointer.CursorPointer, sem{role: roleButton, label: b.label, selected: m.sel == i}) {
			switch pe.Kind {
			case pointer.Enter:
				m.hover = i
			case pointer.Leave, pointer.Cancel:
				if m.hover == i {
					m.hover = -1
				}
			case pointer.Press:
				s.answerModal(i)
				gtx.Execute(op.InvalidateCmd{})
				return
			}
		}
		// The choice Enter takes has the focus ring.
		spec := btnSpec{label: b.label, textSp: bodySp, variant: modalVariant(m.btns, i, m.def()), focused: m.sel == i}
		s.paintBtn(gtx, r, spec, m.hover == i, false)
		x += bw[i] + gtx.Dp(8)
	}
}

// def is the box's default button.
func (m *modalState) def() int { return modalDefault(m.btns) }

// modalOptLabelW is the width of the label column of the choice rows.
func (s *state) modalOptLabelW(gtx layout.Context, m *modalState) int {
	labelW := 0
	for _, o := range m.opts {
		labelW = max(labelW, s.textW(gtx, o.label, unit.Sp(13)))
	}
	return labelW + gtx.Dp(12)
}

// optPlace is where the choices of a row go: the line of each choice, the
// x of each (from the left edge of the row) and the number of lines.
type optPlace struct {
	line, x []int
	rows    int
}

// modalOptLines puts the choices of a row side by side after the label and
// wraps them to the next line (indented under the first choice) when the
// next one would pass innerW (ux-principles 5.3: button rows wrap).
func (s *state) modalOptLines(gtx layout.Context, o *modalOpt, labelW, innerW int) optPlace {
	p := optPlace{line: make([]int, len(o.choices)), x: make([]int, len(o.choices)), rows: 1}
	x, line := labelW, 0
	for i, c := range o.choices {
		cw := s.textW(gtx, c, unit.Sp(13)) + 2*gtx.Dp(12)
		if x > labelW && x+cw > innerW {
			x, line = labelW, line+1
		}
		p.line[i], p.x[i] = line, x
		x += cw + gtx.Dp(6)
	}
	p.rows = line + 1
	return p
}

// layoutModalOpts draws the rows of choices of a modal at p: the label at
// the left and a button for each choice, the picked one in the primary look.
func (s *state) layoutModalOpts(gtx layout.Context, m *modalState, p image.Point, chipH, innerW int) {
	bodySp := unit.Sp(13)
	labelW := s.modalOptLabelW(gtx, m)
	y := p.Y
	for oi, o := range m.opts {
		s.drawText(gtx, image.Pt(p.X, y+s.vcenter(gtx, bodySp, chipH)), o.label, bodySp, tok().Text, labelW)
		pl := s.modalOptLines(gtx, o, labelW, innerW)
		for ci, c := range o.choices {
			cw := s.textW(gtx, c, bodySp) + 2*gtx.Dp(12)
			x, cy := p.X+pl.x[ci], y+pl.line[ci]*(chipH+gtx.Dp(6))
			r := image.Rect(x, cy, x+cw, cy+chipH)
			for _, pe := range areaS(gtx, o.hits[ci], r, pointer.Press, pointer.CursorPointer, sem{role: roleButton, label: o.label + ": " + c, selected: o.sel == ci}) {
				if pe.Kind == pointer.Press {
					o.sel, m.osel = ci, oi
					gtx.Execute(op.InvalidateCmd{})
				}
			}
			v := kit.Secondary
			if o.sel == ci {
				v = kit.Primary
			}
			s.paintBtn(gtx, r, btnSpec{label: c, textSp: bodySp, variant: v, focused: m.osel == oi && o.sel == ci, noTip: true}, false, false)
		}
		y += pl.rows * (chipH + gtx.Dp(6))
	}
}
