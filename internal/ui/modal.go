package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// A modal is a small question over the window: "Save changes?", "Delete?",
// the About box. It blocks the rest of the window until answered.

type modalBtn struct {
	label  string
	act    func() // nil: only closes the box
	def    bool   // Enter presses it
	cancel bool   // Escape presses it
}

type modalState struct {
	title, msg string
	btns       []modalBtn
	sel        int
	focus      bool
	tag, scrim hit
	hits       []*hit
}

// showModal opens a question. The box closes before a button's action runs,
// so the action may open another.
func (s *state) showModal(title, msg string, btns ...modalBtn) {
	s.closeMenus()
	s.pal.open = false
	m := &modalState{title: title, msg: msg, btns: btns, focus: true}
	for i, b := range btns {
		if b.def {
			m.sel = i
		}
		m.hits = append(m.hits, new(hit))
	}
	s.modal = m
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
	fill(gtx, box, tok().Overlay)
	outline(gtx, box, tok().Border)

	s.drawText(gtx, image.Pt(box.Min.X+pad, box.Min.Y+pad), m.title, titleSp, tok().Text, innerW)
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
		for _, pe := range areaS(gtx, m.hits[i], r, pointer.Press|pointer.Enter, pointer.CursorPointer, sem{role: roleButton, label: b.label, selected: m.sel == i}) {
			switch pe.Kind {
			case pointer.Enter:
				m.sel = i
			case pointer.Press:
				s.answerModal(i)
				gtx.Execute(op.InvalidateCmd{})
				return
			}
		}
		bg := tok().Hover
		if m.sel == i {
			bg = tok().AccentFill
		}
		fill(gtx, r, bg)
		if m.sel == i {
			outline(gtx, r, tok().Focus)
		}
		s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(14), r.Min.Y+s.vcenter(gtx, bodySp, btnH)), b.label, bodySp, tok().Text, 0)
		x += bw[i] + gtx.Dp(8)
	}
}
