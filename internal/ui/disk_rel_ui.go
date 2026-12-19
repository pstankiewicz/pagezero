package ui

import (
	"errors"
	"fmt"
	"image"
	"pagezero/internal/ui/kit"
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
)

// 1581 partitions and relative (REL) files in the disk tab: creating them, and
// the record editor. Every change goes through diskTab.edit, so it is undone
// with the undo button and written by Save like any other.

// diskNew asks what to create: a partition (on the root of a .d81) or a
// relative file.
func (s *state) diskNew(t *diskTab) {
	if !t.imgWritable() {
		s.diskFail(disk.ErrReadOnly)
		return
	}
	var btns []askButton
	if im := t.image(); im.Format() == disk.D81 && len(t.trail) == 0 {
		btns = append(btns, askButton{label: s.tr.T("disk_new_partition"), act: func() { s.diskNewPartition(t) }})
	}
	btns = append(btns, askButton{label: s.tr.T("disk_new_rel"), act: func() { s.diskNewREL(t) }})
	s.ask(s.tr.T("disk_new_choose"), "", btns, nil)
}

// askNumber asks for a number between lo and hi and calls then with it.
func (s *state) askNumber(label, initial string, lo, hi int, then func(int)) {
	s.ask(label, initial, nil, func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < lo || n > hi {
			s.status = s.tr.TF("disk_bad_number", map[string]any{"Min": lo, "Max": hi})
			return
		}
		then(n)
	})
}

func (s *state) diskNewPartition(t *diskTab) {
	s.ask(s.tr.T("disk_prompt_part_name"), "", nil, func(text string) {
		name, err := disk.ParseName(text)
		if err != nil {
			s.diskFail(err)
			return
		}
		s.askNumber(s.tr.T("disk_prompt_part_tracks"), "10", disk.MinPartitionTracks, disk.MaxPartitionTracks, func(n int) {
			at := -1
			err := t.edit(func(im *disk.Image) error {
				i, err := im.CreatePartition(name, n, 0)
				at = i
				return err
			})
			if err != nil {
				s.diskFail(err)
				return
			}
			t.sel = at
			s.status = s.tr.TF("disk_part_created", map[string]any{"Name": disk.ASCII(name), "Tracks": n})
			s.diskChanged(t)
		})
	})
}

// diskNewREL opens the one form that asks for the name, the record length and
// the number of records (disk_rel_form.go).
func (s *state) diskNewREL(t *diskTab) {
	r := &s.disk.rel
	r.t, r.creating, r.note = t, true, ""
	r.field = 0
	for i := range r.form {
		r.form[i].SingleLine, r.form[i].Submit = true, true
	}
	r.form[0].SetText("")
	r.form[1].SetText("64")
	r.form[2].SetText("100")
	r.open, r.focus = true, true
}

// ---- the record editor ----

type relUI struct {
	open       bool
	t          *diskTab
	entry      int // index of the REL entry in the image's directory
	n          int // record shown (0-based); records means a new one past the end
	recLen     int
	records    int
	rec        []byte
	ed         widget.Editor
	note       string
	focus      bool
	scrim, box hit
	prev, next hit
	write, cls hit
	ring       dlgRing // Tab ring of the create form
	recRing    dlgRing // Tab ring of the record editor

	// The create form (disk_rel_form.go): name, record length, records.
	creating bool
	field    int
	form     [3]widget.Editor
	ok, no   hit
}

// diskRecords opens the record editor on the selected REL entry.
func (s *state) diskRecords(t *diskTab) {
	e, ok := s.selEntry(t)
	if !ok || e.Type != disk.REL {
		return
	}
	r := &s.disk.rel
	r.t, r.entry, r.n, r.note = t, e.Index, 0, ""
	r.ed.SingleLine, r.ed.Submit = true, true
	r.open, r.focus = true, true
	s.relLoad()
}

func (s *state) closeRecords() {
	s.disk.rel.open = false
	s.refocus()
}

// relLoad reads the record shown and puts it in the field as hex.
func (s *state) relLoad() {
	r := &s.disk.rel
	im := r.t.image()
	info, err := im.RELInfo(r.entry)
	if err != nil {
		r.note = s.diskErr(err)
		r.rec = nil
		return
	}
	r.recLen, r.records = info.RecordLen, info.Records
	r.n = min(max(r.n, 0), r.records)
	rec, err := im.ReadRecord(r.entry, r.n)
	if err != nil {
		rec = make([]byte, r.recLen) // past the end: a new record
		for i := range rec {
			rec[i] = 0
		}
		rec[0] = 0xFF
	}
	r.rec = rec
	r.ed.SetText(hexOf(rec))
}

func hexOf(b []byte) string {
	var sb strings.Builder
	for i, c := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", c)
	}
	return sb.String()
}

// textOf shows the bytes as ASCII with dots for what does not print.
func textOf(b []byte) string {
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 0x20 && c < 0x7F {
			out[i] = c
		} else {
			out[i] = '.'
		}
	}
	return string(out)
}

// parseRecord reads what the field holds: hex bytes ("48 45 4C"), or text when
// it starts with a double quote ("HELLO). At most max bytes.
func parseRecord(text string, max int) ([]byte, error) {
	text = strings.TrimSpace(text)
	var out []byte
	if strings.HasPrefix(text, `"`) {
		for _, r := range text[1:] {
			if r > 0x7E || r < 0x20 {
				return nil, errors.New("text records are ASCII")
			}
			out = append(out, byte(r))
		}
	} else {
		clean := strings.NewReplacer(" ", "", "$", "", ",", "").Replace(text)
		if len(clean)%2 != 0 {
			return nil, errors.New("odd number of hex digits")
		}
		for i := 0; i < len(clean); i += 2 {
			v, err := strconv.ParseUint(clean[i:i+2], 16, 8)
			if err != nil {
				return nil, errors.New("not a hex byte: " + clean[i:i+2])
			}
			out = append(out, byte(v))
		}
	}
	if len(out) > max {
		return nil, disk.ErrRecordLen
	}
	return out, nil
}

// relWrite stores the field in the record shown.
func (s *state) relWrite() {
	r := &s.disk.rel
	data, err := parseRecord(r.ed.Text(), r.recLen)
	if err != nil {
		r.note = s.tr.TF("disk_rec_bad", map[string]any{"Err": s.diskErr(err)})
		return
	}
	err = r.t.edit(func(im *disk.Image) error { return im.WriteRecord(r.entry, r.n, data) })
	if err != nil {
		r.note = s.diskErr(err)
		return
	}
	s.diskChanged(r.t)
	r.note = s.tr.TF("disk_rec_written", map[string]any{"N": r.n + 1})
	s.relLoad()
}

func (s *state) relStep(d int) {
	r := &s.disk.rel
	r.n += d
	r.note = ""
	s.relLoad()
}

func (s *state) layoutRecords(gtx layout.Context) {
	r := &s.disk.rel
	if !r.open {
		return
	}
	if r.creating {
		s.layoutRelForm(gtx)
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &r.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room
	defer r.recRing.end(gtx)
	if r.focus {
		r.focus = false
		r.recRing.cur, r.recRing.moved = 0, true
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &r.ed, Name: n})
	}
	fs = append(fs, r.recRing.filters(&r.ed)...)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if r.recRing.handle(gtx, ke) {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			s.closeRecords()
			return
		case key.NameUpArrow, key.NamePageUp:
			s.relStep(-1)
		case key.NameDownArrow, key.NamePageDown:
			s.relStep(1)
		}
	}
	for {
		ev, ok := r.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			s.relWrite()
		}
	}

	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	fieldH, btnH := gtx.Dp(26), gtx.Dp(28)
	boxW := min(gtx.Dp(720), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	// The dump has a line per 16 bytes (up to 16 lines) and a blank line. A
	// low window shows fewer lines and ends the dump with "..."; the field
	// below holds every byte.
	lineH := s.textH(gtx, bodySp)
	dump := (len(r.rec) + 15) / 16
	fixedH := pad + s.textH(gtx, titleSp) + gap + lineH + gap + lineH + gap + fieldH + gap + lineH + gap + btnH + pad
	dumpShown := min(dump, max((win.Y-gtx.Dp(8)-fixedH)/max(lineH, 1)-1, 2))
	lines := 1 + dumpShown
	boxH := fixedH - lineH + lines*lineH
	top := max((win.Y-boxH)/4, 0)
	box := image.Rect((win.X-boxW)/2, top, (win.X+boxW)/2, top+boxH)
	_ = areaS(gtx, &r.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("disk_rec_title")))
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card
	s.toasts.dlg = s.toasts.dlg.Union(box)

	x0, y := box.Min.X+pad, box.Min.Y+pad
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("disk_rec_title"), titleSp, tok().Text, innerW)
	y += s.textH(gtx, titleSp) + gap
	pos := s.tr.TF("disk_rec_pos", map[string]any{"N": r.n + 1, "Of": r.records, "Len": r.recLen})
	if r.n >= r.records {
		pos = s.tr.TF("disk_rec_new", map[string]any{"N": r.n + 1, "Len": r.recLen})
	}
	s.drawText(gtx, image.Pt(x0, y), pos, bodySp, tok().Text, innerW)
	y += s.textH(gtx, bodySp) + gap
	for i := 0; i < dumpShown*16 && i < len(r.rec); i += 16 {
		end := min(i+16, len(r.rec))
		line := fmt.Sprintf("%04X  %-47s  %s", i, hexOf(r.rec[i:end]), textOf(r.rec[i:end]))
		if dumpShown < dump && i+16 >= dumpShown*16 {
			line = "..."
		}
		s.drawText(gtx, image.Pt(x0, y), line, bodySp, tok().TextSecondary, innerW)
		y += s.textH(gtx, bodySp)
	}
	y += s.textH(gtx, bodySp) + gap // the blank line counted in boxH
	in := image.Rect(x0, y, box.Max.X-pad, y+fieldH)
	r.recRing.field(gtx, &r.ed)
	fill(gtx, in, tok().Base)
	outline(gtx, in, tok().Focus)
	func() {
		defer op.Offset(in.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(in.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(6))))
		r.ed.SemanticLabel = s.tr.T("disk_rec_title")
		m := material.Editor(s.th, &r.ed, "")
		m.TextSize, m.Color = bodySp, tok().Text
		m.Layout(g)
	}()
	y += fieldH + gap
	if r.note != "" {
		s.drawText(gtx, image.Pt(x0, y), r.note, bodySp, tok().TextSecondary, innerW)
	}
	y += s.textH(gtx, bodySp) + gap

	type btn struct {
		hit   *hit
		label string
		act   func()
	}
	btns := []btn{
		{&r.prev, s.tr.T("disk_rec_prev"), func() { s.relStep(-1) }},
		{&r.next, s.tr.T("disk_rec_next"), func() { s.relStep(1) }},
		{&r.write, s.tr.T("disk_rec_write"), s.relWrite},
		{&r.cls, s.tr.T("btn_close"), s.closeRecords},
	}
	x := box.Max.X - pad + gap
	for _, b := range btns {
		x -= s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14) + gap
	}
	for _, b := range btns {
		w := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14)
		br := image.Rect(x, y, x+w, y+btnH)
		x += w + gap
		s.ringDialogBtn(gtx, &r.recRing, b.hit, br, b.label, bodySp, b.hit == &r.write, b.act)
		if !r.open {
			return
		}
	}
}
