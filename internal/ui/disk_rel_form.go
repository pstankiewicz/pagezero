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
	defer r.ring.end(gtx)
	// The ring (Tab, Shift+Tab) walks the three fields and the buttons. A
	// mistake or a closed question puts the keyboard back on a field.
	if r.focus {
		r.focus = false
		r.ring.cur, r.ring.moved = r.field, true
	}
	var fs []event.Filter
	for i := range r.form {
		fs = append(fs, key.Filter{Focus: &r.form[i], Name: key.NameEscape})
	}
	fs = append(fs, r.ring.filters(&r.form[0], &r.form[1], &r.form[2])...)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if r.ring.handle(gtx, ke) {
			continue
		}
		if ke.Name == key.NameEscape {
			s.closeRelForm()
			return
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
		r.ring.field(gtx, &r.form[i])
		if r.ring.cur == i {
			r.field = i
		}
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
	// Create and Cancel, right-aligned, Create first in reading order.
	x := box.Max.X - pad
	bs := []struct {
		hit   *hit
		label string
		act   func()
	}{
		{&r.ok, s.tr.T("disk_rel_form_create"), s.relFormCreate},
		{&r.no, s.tr.T("btn_cancel"), s.closeRelForm},
	}
	for _, b := range bs {
		x -= s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14) + gap
	}
	x += gap
	for _, b := range bs {
		w := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14)
		br := image.Rect(x, y, x+w, y+btnH)
		x += w + gap
		s.ringDialogBtn(gtx, &r.ring, b.hit, br, b.label, bodySp, b.hit == &r.ok, b.act)
		if !r.creating {
			return
		}
	}
}
