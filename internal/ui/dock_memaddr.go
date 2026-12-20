package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
)

// The address field in the header of the Memory panel: type an address
// ($hex, decimal or a label) and press Enter. Page Up and Page Down move
// the view by a page, Home and End by a row (with the editing cursor) or to
// the first and the last page.

// memHeaderRows is the rows the Memory panel keeps for its header.
const memHeaderRows = 1

// addrField is the state of the address field.
type addrField struct {
	ed    widget.Editor
	focus bool // ask for the keyboard focus in the next frame
	init  bool
	rect  image.Rectangle // in dock coordinates, as of the last frame
}

// memRows is the number of rows of bytes the Memory panel shows: the
// panel's rows without the header.
func (d *debugUI) memRows() int { return max(d.rows()-memHeaderRows, 1) }

// memPageBytes is the number of bytes of a page of the Memory panel.
func (d *debugUI) memPageBytes() int { return d.memRows() * 16 }

// memNav moves the view of the Memory panel for Page Up, Page Down, Home and
// End; it reports whether the key was one of them.
func (d *debugUI) memNav(n key.Name) bool {
	a := int(d.memAddr)
	switch n {
	case key.NamePageUp:
		a -= d.memPageBytes()
	case key.NamePageDown:
		a += d.memPageBytes()
	case key.NameHome:
		a = 0
	case key.NameEnd:
		a = 0x10000 - d.memPageBytes()
	default:
		return false
	}
	d.memAddr = uint16(max(0, min(a, 0xFFFF)) &^ 15)
	d.memMoved = true
	return true
}

// gotoMemAddr moves the Memory panel to the address a user typed; a text
// that is no address is reported and the view stays.
func (s *state) gotoMemAddr(text string) bool {
	v, err := ide.ParseAddr(s.debugInfo(), text)
	if err != nil {
		s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": strings.TrimSpace(text)})
		return false
	}
	s.dbg.note = ""
	s.dbg.memAddr, s.dbg.memMoved = v, true
	return true
}

// askMemAddr puts the keyboard in the address field.
func (s *state) askMemAddr() {
	f := &s.dbg.addr
	f.focus = true
	f.ed.SetText(fmt.Sprintf("$%04X", s.dbg.memAddr))
	f.ed.SetCaret(0, len(f.ed.Text()))
}

// layoutMemHeader draws the header row of the Memory panel: the label and
// the address field, which follows the view until it is edited.
func (s *state) layoutMemHeader(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	f := &d.addr
	if !f.init {
		f.init = true
		f.ed.SingleLine, f.ed.Submit = true, true
	}
	gtx := pp.gtx
	for {
		ev, ok := f.ed.Update(gtx)
		if !ok {
			break
		}
		if se, ok := ev.(widget.SubmitEvent); ok {
			if s.gotoMemAddr(se.Text) {
				f.ed.SetText(fmt.Sprintf("$%04X", d.memAddr))
			}
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.ed, Name: key.NameEscape},
			key.Filter{Focus: &f.ed, Name: key.NamePageUp},
			key.Filter{Focus: &f.ed, Name: key.NamePageDown})
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if ke.Name == key.NameEscape {
			f.ed.SetText(fmt.Sprintf("$%04X", d.memAddr))
			s.focus = true
			d.note = ""
		} else {
			d.memNav(ke.Name)
		}
	}
	if f.focus {
		f.focus = false
		gtx.Execute(key.FocusCmd{Tag: &f.ed})
	}
	if !gtx.Focused(&f.ed) {
		if want := fmt.Sprintf("$%04X", d.memAddr); f.ed.Text() != want {
			f.ed.SetText(want)
		}
	}
	label := s.tr.T("dbg_mem_addr")
	lw := (len([]rune(label)) + 1) * d.cw
	pp.text(0, 0, lw, label, tok().Accent)
	fw := 9 * d.cw
	field := image.Rect(lw, 0, lw+fw, d.rowH)
	pp.fill(field, tok().Chrome)
	f.rect = field.Add(pp.org)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(fw, d.rowH))
	func() {
		defer op.Offset(pp.org.Add(field.Min)).Push(gtx.Ops).Pop()
		ed := material.Editor(s.th, &f.ed, "")
		ed.TextSize = 12
		ed.Font = view.MonoFont
		ed.Color = tok().Text
		f.ed.SemanticLabel = s.tr.T("a11y_memory_address")
		ed.Layout(g)
	}()
	if d.note != "" {
		pp.text(lw+fw+d.cw, 0, max(r.Dx()-lw-fw-d.cw, 0), d.note, tok().Error)
	} else {
		// What the view is: the CPU's, so a ROM area shows (and patches) the ROM.
		// The short hint fits a 600 px dock; the tooltip has the whole text.
		hint := image.Rect(lw+fw+d.cw, 0, r.Dx(), d.rowH)
		pp.text(hint.Min.X, 0, max(hint.Dx(), 0), s.tr.T("dbg_mem_hint"), tok().TextSecondary)
		full := s.tr.T("dbg_mem_hint_tip")
		s.dockTip(pp, hint.Add(pp.org), d.mouse.In(hint.Add(pp.org)), full)
		semOnly(pp.gtx, hint.Add(pp.org), sem{label: full})
	}
}
