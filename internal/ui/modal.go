package ui

import (
	"image"
	"pagezero/internal/ui/kit"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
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
	title, msg string
	btns       []modalBtn
	sel        int
	hover      int // the button under the pointer, -1 for none
	focus      bool
	tag, scrim hit
	hits       []*hit
}

// showModal opens a question. The box closes before a button's action runs,
// so the action may open another.
func (s *state) showModal(title, msg string, btns ...modalBtn) {
	s.closeMenus()
	s.pal.open = false
	m := &modalState{title: title, msg: msg, btns: btns, focus: true, hover: -1}
	m.sel = modalDefault(btns)
	for range btns {
		m.hits = append(m.hits, new(hit))
	}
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
	s.refocus()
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
	s.refocus()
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

	if m.focus {
		m.focus = false
		gtx.Execute(key.FocusCmd{Tag: &m.tag})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameReturn, key.NameEnter, key.NameLeftArrow, key.NameRightArrow, key.NameTab, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: &m.tag, Name: n, Optional: key.ModShift})
	}
	fs = append(fs, key.FocusFilter{Target: &m.tag})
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
		case key.NameLeftArrow:
			m.sel = (m.sel + n - 1) % n
		case key.NameRightArrow:
			m.sel = (m.sel + 1) % n
		case key.NameTab:
			if ke.Modifiers&key.ModShift != 0 {
				m.sel = (m.sel + n - 1) % n
			} else {
				m.sel = (m.sel + 1) % n
			}
		}
	}

	pad := gtx.Dp(16)
	boxW := min(gtx.Dp(460), win.X-2*gtx.Dp(20))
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
	boxH := pad + titleH + gap + md.Size.Y + gap*2 + btnH + pad
	box := image.Rect((win.X-boxW)/2, max((win.Y-boxH)/3, 0), (win.X+boxW)/2, max((win.Y-boxH)/3, 0)+boxH)
	_ = areaS(gtx, &m.tag, box, pointer.Press, pointer.CursorDefault, s.dlgSem(m.title)) // also takes the key focus
	kit.Card(gtx.Ops, gtx, box)

	s.drawRunFont(gtx, image.Pt(box.Min.X+pad, box.Min.Y+pad), m.title, titleSp, tok().Text, innerW, font.Font{Typeface: s.th.Face, Weight: font.Bold})
	func() {
		defer op.Offset(image.Pt(box.Min.X+pad, box.Min.Y+pad+titleH+gap)).Push(gtx.Ops).Pop()
		msg.Layout(g)
	}()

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
