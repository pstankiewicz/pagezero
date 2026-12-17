package ui

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/disk"
	"pagezero/internal/ui/kit"
)

// The create form of a relative file: name, record length and record count in
// one dialog. Tab moves between the fields, Enter creates, Escape cancels. A
// mistake is shown in the dialog, which stays open. After the file is made
// the record editor opens on it.

const (
	relFieldName = iota
	relFieldLen
	relFieldCount
)

func (s *state) closeRelForm() {
	s.disk.rel.open, s.disk.rel.creating = false, false
	s.refocus()
}

// relFormMove puts the keyboard on the next (d=1) or previous (d=-1) field.
func (s *state) relFormMove(d int) {
	r := &s.disk.rel
	r.field = (r.field + d + len(r.form)) % len(r.form)
	r.focus = true
}

// relFormCreate checks the three fields and makes the file.
func (s *state) relFormCreate() {
	r := &s.disk.rel
	t := r.t
	name, err := disk.ParseName(r.form[relFieldName].Text())
	if err != nil {
		r.note, r.field, r.focus = s.diskErr(err), relFieldName, true
		return
	}
	num := func(f, lo, hi int) (int, bool) {
		n, err := strconv.Atoi(strings.TrimSpace(r.form[f].Text()))
		if err != nil || n < lo || n > hi {
			r.note = s.tr.TF("disk_bad_number", map[string]any{"Min": lo, "Max": hi})
			r.field, r.focus = f, true
			return 0, false
		}
		return n, true
	}
	recLen, ok := num(relFieldLen, 1, 254)
	if !ok {
		return
	}
	count, ok := num(relFieldCount, 1, 100000)
	if !ok {
		return
	}
	at := -1
	err = t.edit(func(im *disk.Image) error {
		i, err := im.CreateREL(name, recLen, count)
		at = i
		return err
	})
	if err != nil {
		r.note = s.diskErr(err)
		return
	}
	t.sel = at
	s.status = s.tr.TF("disk_rel_created", map[string]any{"Name": disk.ASCII(name), "Len": recLen, "Count": count})
	s.diskChanged(t)
	r.creating, r.open = false, false
	s.diskRecords(t) // straight on to the records
}

func (s *state) layoutRelForm(gtx layout.Context) {
	r := &s.disk.rel
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &r.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room
	// A click in a field moves the field marker with it (unless a move is
	// still waiting to be executed).
	if !r.focus {
		for i := range r.form {
			if gtx.Focused(&r.form[i]) {
				r.field = i
			}
		}
	}
	if r.focus {
		r.focus = false
		gtx.Execute(key.FocusCmd{Tag: &r.form[r.field]})
	}
	var fs []event.Filter
	for i := range r.form {
		for _, n := range []key.Name{key.NameEscape, key.NameTab} {
			fs = append(fs, key.Filter{Focus: &r.form[i], Name: n}, key.Filter{Focus: &r.form[i], Name: n, Required: key.ModShift})
		}
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			s.closeRelForm()
			return
		case key.NameTab:
			if ke.Modifiers.Contain(key.ModShift) {
				s.relFormMove(-1)
			} else {
				s.relFormMove(1)
			}
		}
	}
	for i := range r.form {
		for {
			ev, ok := r.form[i].Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				s.relFormCreate()
				if !r.creating {
					return
				}
			}
		}
	}
	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	fieldH, btnH := gtx.Dp(26), gtx.Dp(28)
	boxW := min(gtx.Dp(460), win.X-2*gtx.Dp(20))
	labels := []string{s.tr.T("disk_rel_form_name"), s.tr.T("disk_rel_form_len"), s.tr.T("disk_rel_form_count")}
	labW := 0
	for _, l := range labels {
		labW = max(labW, s.textW(gtx, l, bodySp))
	}
	boxH := pad + s.textH(gtx, titleSp) + gap + len(labels)*(fieldH+gap) + s.textH(gtx, bodySp) + gap + btnH + pad
	top := max((win.Y-boxH)/4, 0)
	box := image.Rect((win.X-boxW)/2, top, (win.X+boxW)/2, top+boxH)
	_ = areaS(gtx, &r.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("disk_rel_form_title")))
	kit.Card(gtx.Ops, gtx, box)
	s.toasts.dlg = s.toasts.dlg.Union(box)

	x0, y := box.Min.X+pad, box.Min.Y+pad
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("disk_rel_form_title"), titleSp, tok().Text, boxW-2*pad)
	y += s.textH(gtx, titleSp) + gap
	for i, l := range labels {
		s.drawText(gtx, image.Pt(x0, y+(fieldH-s.textH(gtx, bodySp))/2), l, bodySp, tok().TextSecondary, labW)
		in := image.Rect(x0+labW+gap, y, box.Max.X-pad, y+fieldH)
		fill(gtx, in, tok().Base)
		outline(gtx, in, tok().Focus)
		func() {
			defer op.Offset(in.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(in.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(6))))
			r.form[i].SemanticLabel = l
			m := material.Editor(s.th, &r.form[i], "")
			m.TextSize, m.Color = bodySp, tok().Text
			m.Layout(g)
		}()
		y += fieldH + gap
	}
	if r.note != "" {
		s.drawText(gtx, image.Pt(x0, y), r.note, bodySp, tok().TextSecondary, boxW-2*pad)
	}
	y += s.textH(gtx, bodySp) + gap
	x := box.Max.X - pad
	for _, b := range []struct {
		hit   *hit
		label string
		act   func()
	}{
		{&r.no, s.tr.T("btn_cancel"), s.closeRelForm},
		{&r.ok, s.tr.T("disk_rel_form_create"), s.relFormCreate},
	} {
		w := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14)
		br := image.Rect(x-w, y, x, y+btnH)
		x -= w + gap
		s.dialogBtn(gtx, b.hit, br, b.label, bodySp, b.hit == &r.ok, b.act)
		if !r.creating {
			return
		}
	}
}
