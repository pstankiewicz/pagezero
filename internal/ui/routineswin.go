package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"pagezero/internal/routines"
	"pagezero/internal/ui/kit"
)

// The Game Routines window (Help > Game Routines): a list of ready 6502
// routines with a filter, a preview of the help, the code or the unit test,
// the zero page base to use, and two actions: insert the routine at the
// cursor (one undo step) or add it to the project as lib/<name>.asm with its
// test file. The content is package routines.

// Preview views.
const (
	rtViewHelp = iota
	rtViewCode
	rtViewTest
	rtViews
)

// rtBlock is a piece of the preview: prose that wraps, or a code line.
type rtBlock struct {
	text string
	mono bool
	head bool
	dim  bool
	gap  bool // a half line of space, no text
	ind  bool // indented: belongs to the entry point above
	fn   bool // an entry point name: code on its chip
}

type rtWin struct {
	open       bool
	all, shown []routines.Routine
	sel        int
	search, zp widget.Editor
	ring       dlgRing
	zpID       string // the routine the zero page field was filled for
	view       int
	dial       int // index into routines.Dialects(), -1: from the target
	focusReq   bool
	top        int // first preview line shown
	blocks     []rtBlock
	blocksKey  string
	lines      []rtBlock // blocks after wrapping
	linesKey   string

	scrim, box, bView, bDial, bInsert, bAdd, bClose, scroll hit
	rows                                                    []*hit
	list                                                    listScroll
}

func (s *state) openRoutines() {
	w := &s.rw
	s.closeMenus()
	s.pal.open = false
	if w.all == nil {
		w.all = routines.All()
		w.search.SingleLine = true
		w.zp.SingleLine = true
		w.dial = -1
		for range w.all {
			w.rows = append(w.rows, new(hit))
		}
	}
	w.open, w.focusReq, w.dial, w.top = true, true, -1, 0
	w.ring.reset()
	w.refilter()
}

func (s *state) closeRoutines() {
	s.rw.open = false
	s.refocus()
}

func (w *rtWin) refilter() {
	q := strings.ToLower(strings.TrimSpace(w.search.Text()))
	w.shown = w.shown[:0]
	for _, r := range w.all {
		if q != "" {
			hay := strings.ToLower(r.ID + " " + r.TitleEN + " " + r.TitlePL + " " + r.SummaryEN + " " + r.SummaryPL + " " + strings.Join(r.Tags, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		w.shown = append(w.shown, r)
	}
	w.sel = clampSel(w.sel, len(w.shown))
	w.blocksKey, w.top = "", 0
}

func (w *rtWin) cur() (routines.Routine, bool) {
	if w.sel < len(w.shown) {
		return w.shown[w.sel], true
	}
	return routines.Routine{}, false
}

// rtDialect is the dialect to write: the one the user picked, else the one of
// the target that builds the shown file. unsupported names the assembler of
// the target when it has no routines (ACME syntax is used then).
func (s *state) rtDialect() (d routines.Dialect, unsupported string) {
	if i := s.rw.dial; i >= 0 && i < len(routines.Dialects()) {
		return routines.Dialects()[i], ""
	}
	asm := s.curAssembler()
	if d, ok := routines.DialectFor(asm); ok {
		return d, ""
	}
	return routines.ACME, asm
}

// rtZP reads the zero page field; ok is false for a bad or misplaced base.
func (s *state) rtZP(r routines.Routine) (int, bool) {
	if r.ZPSize == 0 {
		return 0, true
	}
	n, ok := routines.ParseNumber(s.rw.zp.Text())
	if !ok || routines.ValidZP(r, n) != nil {
		return 0, false
	}
	return n, true
}

// rtEditor is the editor tab text goes to, nil when none can take it.
func (s *state) rtEditor() *tab {
	t := s.fgroup().cur()
	if t == nil || t.od == nil || t.od.doc.Buf.ReadOnly() {
		return nil
	}
	return t
}

// rtWhy says why an action is not possible ("" when it is).
func (s *state) rtWhy(add bool) string {
	r, ok := s.rw.cur()
	switch {
	case !ok:
		return s.tr.T("routines_why_none")
	case !s.rtZPOK(r):
		return s.tr.TF("routines_zp_bad", map[string]any{"Bytes": s.bytesText(r.ZPSize)})
	case add && (s.ws.Project == nil || !s.wsLoaded):
		return s.tr.T("routines_why_project")
	case !add && s.rtEditor() == nil:
		return s.tr.T("routines_why_editor")
	}
	return ""
}

func (s *state) rtZPOK(r routines.Routine) bool { _, ok := s.rtZP(r); return ok }

func (s *state) rtInsert() {
	if why := s.rtWhy(false); why != "" {
		s.status = why
		return
	}
	r, _ := s.rw.cur()
	zp, _ := s.rtZP(r)
	d, _ := s.rtDialect()
	t := s.rtEditor()
	text := routines.Source(r, d, zp)
	if t.od.doc.Buf.EOL().String() == "CRLF" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if off := t.ed.CaretOffset(); off > 0 && t.od.doc.Buf.Slice(off-1, off, nil)[0] != '\n' {
		text = "\n" + text
	}
	t.ed.InsertText(text)
	s.status = s.tr.TF("routines_inserted", map[string]any{"Name": r.Title(s.exLang()), "Dialect": d.Name()})
	s.rw.open = false
	s.focus = true
}

type rtFile struct{ rel, text string }

func (s *state) rtAdd() {
	if why := s.rtWhy(true); why != "" {
		s.status = why
		return
	}
	r, _ := s.rw.cur()
	zp, _ := s.rtZP(r)
	d, _ := s.rtDialect()
	files := []rtFile{
		{routines.FileName(r), routines.Source(r, d, zp)},
		{routines.TestFileName(r), routines.TestSource(r, d, zp)},
	}
	p := s.ws.Project
	var taken []string
	for _, f := range files {
		abs, err := p.Resolve(f.rel)
		if err != nil {
			s.status = s.tr.TF("routines_error", map[string]any{"Err": s.osErrText(err)})
			return
		}
		if _, err := os.Lstat(abs); err == nil {
			taken = append(taken, f.rel)
		}
	}
	if len(taken) > 0 {
		s.ask(s.tr.TF("routines_exists", map[string]any{"Files": strings.Join(taken, ", "), "Count": len(taken)}), "", []askButton{
			{label: s.tr.T("routines_overwrite"), act: func() { s.rtWrite(r, files, true) }},
			{label: s.tr.T("routines_cancel"), act: func() {}},
		}, nil)
		return
	}
	s.rtWrite(r, files, false)
}

// rtWrite writes the files inside the project root; without overwrite an
// existing file is an error.
func (s *state) rtWrite(r routines.Routine, files []rtFile, overwrite bool) {
	p := s.ws.Project
	if p == nil {
		return
	}
	eol := s.doc.Buf.EOL().String() == "CRLF"
	var first string
	for _, f := range files {
		abs, err := p.Resolve(f.rel)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(abs), 0o755)
		}
		if err == nil {
			text := f.text
			if eol {
				text = strings.ReplaceAll(text, "\n", "\r\n")
			}
			if _, lerr := os.Lstat(abs); lerr == nil && !overwrite {
				err = os.ErrExist
			} else {
				err = s.guardedWriteFile(abs, []byte(text), 0o644)
			}
		}
		if isWriteRefused(err) {
			return // the status line says why
		}
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				s.status = s.tr.TF("routines_exists", map[string]any{"Files": f.rel, "Count": 1})
			} else {
				s.status = s.tr.TF("routines_error", map[string]any{"Err": s.osErrText(err)})
			}
			return
		}
		if first == "" {
			first = abs
		}
		s.expReload(filepath.Dir(abs))
	}
	s.rw.open = false
	s.status = s.tr.TF("routines_added", map[string]any{"Lib": files[0].rel, "Test": files[1].rel})
	s.notify(notice{kind: toastSuccess, key: "routines", text: s.status})
	s.openPath(first)
}

// rtBlocks builds the preview of the selected routine for the current view.
func (s *state) rtBlocks(r routines.Routine, d routines.Dialect, zp int) []rtBlock {
	w := &s.rw
	lang := s.exLang()
	key := strings.Join([]string{r.ID, lang, string(d), routines.ZPText(zp), string(rune('0' + w.view))}, "|")
	if key == w.blocksKey {
		return w.blocks
	}
	w.blocksKey, w.linesKey, w.top = key, "", 0
	var bl []rtBlock
	code := func(text string) {
		for _, ln := range strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\t", "    "), "\n"), "\n") {
			bl = append(bl, rtBlock{text: ln, mono: true})
		}
	}
	switch w.view {
	case rtViewCode:
		code(routines.Source(r, d, zp))
	case rtViewTest:
		code(routines.TestSource(r, d, zp))
	default:
		gap := rtBlock{gap: true}
		bl = append(bl, rtBlock{text: r.Title(lang), head: true}, rtBlock{text: r.Summary(lang), dim: true})
		for _, para := range strings.Split(r.Help(lang), "\n\n") {
			bl = append(bl, gap, rtBlock{text: strings.ReplaceAll(para, "\n", " ")})
		}
		bl = append(bl, gap, rtBlock{text: s.tr.T("routines_h_entries"), head: true})
		for _, f := range r.Funcs {
			bl = append(bl, gap, rtBlock{text: f.Label, fn: true},
				rtBlock{text: s.tr.T("routines_in") + ": " + f.In(lang), ind: true},
				rtBlock{text: s.tr.T("routines_out") + ": " + f.Out(lang), ind: true},
				rtBlock{text: s.tr.T("routines_clobbers") + ": " + f.Clobbers, ind: true})
			for _, c := range f.Cycles {
				bl = append(bl, rtBlock{text: s.tr.TF("routines_cycles", map[string]any{"Cycles": s.plural("cycles", c.N), "What": c.Label(lang)}), dim: true, ind: true})
			}
			if f.Template {
				bl = append(bl, rtBlock{text: s.tr.T("routines_template"), dim: true, ind: true})
			}
		}
		bl = append(bl, gap, rtBlock{text: s.tr.T("routines_h_zp"), head: true})
		if r.ZPSize == 0 {
			bl = append(bl, rtBlock{text: s.tr.T("routines_zp_none")})
		} else {
			bl = append(bl, rtBlock{text: s.tr.TF("routines_zp_use", map[string]any{
				"Range": routines.ZPRange(zp, r.ZPSize), "Bytes": s.bytesText(r.ZPSize), "Default": routines.ZPText(r.ZPDefault), "Note": r.ZPNote(lang)})})
		}
	}
	w.blocks = bl
	return bl
}

func (s *state) layoutRoutines(gtx layout.Context) {
	w := &s.rw
	if !w.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &w.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room
	defer w.ring.end(gtx)
	if w.focusReq {
		w.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &w.search})
	}
	if r, ok := w.cur(); ok && w.zpID != r.ID {
		w.zpID = r.ID
		w.zp.SetText(routines.ZPText(r.ZPDefault))
	}
	var fs []event.Filter
	for _, tag := range []event.Tag{&w.search, &w.zp} {
		for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameReturn, key.NameEnter, key.NameTab} {
			fs = append(fs, key.Filter{Focus: tag, Name: n})
		}
		for _, n := range []key.Name{"V", "D", "F"} {
			fs = append(fs, key.Filter{Focus: tag, Name: n, Required: exDDMod()})
		}
	}
	fs = append(fs, w.ring.filters(&w.search, &w.zp)...)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if w.ring.handle(gtx, ke) {
			continue
		}
		if ke.Modifiers.Contain(exDDMod()) {
			switch ke.Name {
			case "V":
				w.view, w.top = (w.view+1)%rtViews, 0
			case "D":
				w.dial = (w.dial+2)%(len(routines.Dialects())+1) - 1
			case "F":
				s.rtAdd()
			}
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			s.closeRoutines()
			return
		case key.NameUpArrow:
			w.sel, w.top = clampSel(w.sel-1, len(w.shown)), 0
		case key.NameDownArrow:
			w.sel, w.top = clampSel(w.sel+1, len(w.shown)), 0
		case key.NamePageUp:
			w.top = max(w.top-8, 0)
		case key.NamePageDown:
			w.top += 8
		case key.NameReturn, key.NameEnter:
			s.rtInsert()
			if !w.open {
				return
			}
		}
	}
	for {
		ev, ok := w.search.Update(gtx)
		if !ok {
			break
		}
		if _, ch := ev.(widget.ChangeEvent); ch {
			w.refilter()
		}
	}
	for {
		if _, ok := w.zp.Update(gtx); !ok {
			break
		}
	}

	lang := s.exLang()
	titleSp, bodySp, smallSp := unit.Sp(14), unit.Sp(13), unit.Sp(12)
	pad, gap := gtx.Dp(14), gtx.Dp(8)
	rowH, btnH := gtx.Dp(22), gtx.Dp(26)
	boxW := min(gtx.Dp(940), win.X-2*gtx.Dp(16))
	boxH := min(gtx.Dp(640), win.Y-2*gtx.Dp(16))
	box := image.Rect((win.X-boxW)/2, (win.Y-boxH)/2, (win.X+boxW)/2, (win.Y+boxH)/2)
	_ = areaS(gtx, &w.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("routines_title")))
	kit.Card(gtx.Ops, gtx, box)
	s.toasts.dlg = s.toasts.dlg.Union(box)
	narrow := boxW < gtx.Dp(640)

	x0, y := box.Min.X+pad, box.Min.Y+pad
	inW := boxW - 2*pad
	s.drawDialogTitle(gtx, image.Pt(x0, y), s.tr.T("routines_title"), boxW)
	y += s.textH(gtx, titleSp) + gap
	sw := min(gtx.Dp(260), inW)
	w.ring.field(gtx, &w.search)
	s.barInput(gtx, &w.search, image.Rect(x0, y, x0+sw, y+btnH), s.tr.T("routines_search"), false)
	y += btnH + gap

	// The controls at the bottom flow into rows that wrap (narrow window).
	r, have := w.cur()
	d, unsup := s.rtDialect()
	zp, zpOK := 0, true
	if have {
		zp, zpOK = s.rtZP(r)
	}
	insWhy, addWhy := s.rtWhy(false), s.rtWhy(true)
	type ctl struct {
		w    int
		draw func(rc image.Rectangle)
	}
	btnW := func(label string) int { return s.textW(gtx, label, bodySp) + 2*gtx.Dp(14) }
	button := func(h *hit, label, why string, def bool, act func()) ctl {
		return ctl{btnW(label), func(rc image.Rectangle) {
			b := btnSpec{label: label, textSp: bodySp, off: why != "" || (!have && h == &w.bView), noTip: why == ""}
			if why != "" {
				b.tip = label + ": " + why
			}
			if def {
				b.variant = kit.Primary
			}
			if s.ringBtn(gtx, &w.ring, h, rc, b) {
				act()
			}
		}}
	}
	zpLabel := s.tr.T("routines_zp_label")
	var ctls []ctl
	if have && r.ZPSize > 0 {
		lw := s.textW(gtx, zpLabel, smallSp)
		ctls = append(ctls, ctl{lw + gap + gtx.Dp(80), func(rc image.Rectangle) {
			s.drawText(gtx, image.Pt(rc.Min.X, rc.Min.Y+s.vcenter(gtx, smallSp, rc.Dy())), zpLabel, smallSp, tok().TextSecondary, lw)
			w.ring.field(gtx, &w.zp)
			s.barInput(gtx, &w.zp, image.Rect(rc.Min.X+lw+gap, rc.Min.Y, rc.Max.X, rc.Max.Y), zpLabel, !zpOK)
		}})
	}
	viewLabel := s.tr.T("routines_view_code")
	switch w.view {
	case rtViewCode:
		viewLabel = s.tr.T("routines_view_test")
	case rtViewTest:
		viewLabel = s.tr.T("routines_view_help")
	}
	ctls = append(ctls,
		button(&w.bDial, s.tr.TF("routines_dialect", map[string]any{"Name": d.Name()}), "", false, func() { w.dial = (w.dial+2)%(len(routines.Dialects())+1) - 1 }),
		button(&w.bView, viewLabel, "", false, func() { w.view, w.top = (w.view+1)%rtViews, 0 }),
		button(&w.bAdd, s.tr.T("routines_add"), addWhy, false, s.rtAdd),
		button(&w.bInsert, s.tr.T("routines_insert"), insWhy, true, s.rtInsert),
		button(&w.bClose, s.tr.T("routines_close"), "", false, s.closeRoutines))
	type placed struct {
		rc image.Rectangle
		c  ctl
	}
	var pl []placed
	cx, cy := 0, 0
	for _, c := range ctls {
		if cx > 0 && cx+c.w > inW {
			cx, cy = 0, cy+btnH+gap
		}
		pl = append(pl, placed{image.Rect(x0+cx, cy, x0+cx+c.w, cy+btnH), c})
		cx += c.w + gap
	}
	ctlH := cy + btnH
	// Under the controls: why an action is off, and the keys.
	noteW := inW
	var notes []string
	switch {
	case insWhy != "":
		notes = append(notes, insWhy)
	case addWhy != "":
		notes = append(notes, addWhy)
	}
	if unsup != "" {
		notes = append(notes, s.tr.TF("routines_dialect_fallback", map[string]any{"Assembler": unsup}))
	}
	mod := "Alt"
	if exDDMod() == key.ModCtrl {
		mod = "Ctrl"
	}
	hint := s.wrapW(gtx, s.tr.TF("routines_hint", map[string]any{"Mod": mod}), smallSp, noteW, 3)
	for _, n := range notes {
		hint = append(s.wrapW(gtx, n, smallSp, noteW, 2), hint...)
	}
	lh := s.textH(gtx, smallSp)
	bottom := box.Max.Y - pad - ctlH - gap - len(hint)*lh - gap
	for i, ln := range hint {
		c := tok().TextSecondary
		if i < len(notes) && notes[0] != "" && i == 0 && (insWhy != "" || addWhy != "") {
			c = tok().Error
		}
		s.drawText(gtx, image.Pt(x0, bottom+gap+i*lh), ln, smallSp, c, noteW)
	}
	by := box.Max.Y - pad - ctlH
	for _, p := range pl {
		p.c.draw(p.rc.Add(image.Pt(0, by)))
	}

	// The list and the preview.
	var lr, pr image.Rectangle
	if narrow {
		lh := min(4*rowH+2, (bottom-y)/3)
		lr = image.Rect(x0, y, x0+inW, y+lh)
		pr = image.Rect(x0, y+lh+gap, x0+inW, bottom)
	} else {
		lw := inW * 2 / 5
		lr = image.Rect(x0, y, x0+lw-pad, bottom)
		pr = image.Rect(x0+lw, y, x0+inW, bottom)
	}
	outline(gtx, lr, tok().Border)
	per := max(lr.Dy()/rowH, 1)
	w.list.wheel(gtx, lr, rowH)
	top := w.list.fit(w.sel, len(w.shown), per)
	ry := lr.Min.Y
	for i := top; i < len(w.shown) && ry+rowH <= lr.Max.Y; i++ {
		title := w.shown[i].Title(lang)
		rr := image.Rect(lr.Min.X+1, ry, lr.Max.X-1, ry+rowH)
		for _, pe := range rowS(gtx, w.rows[i], rr, pointer.Press, pointer.CursorPointer, sem{role: roleTab, label: title, selected: i == w.sel}) {
			if pe.Kind == pointer.Press {
				w.sel, w.top = i, 0
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if i == w.sel {
			fill(gtx, rr, tok().Selection)
		}
		s.drawText(gtx, image.Pt(rr.Min.X+gtx.Dp(6), rr.Min.Y+s.vcenter(gtx, bodySp, rowH)), title, bodySp, tok().Text, rr.Dx()-gtx.Dp(8))
		ry += rowH
	}
	w.list.drawBar(gtx, lr, len(w.shown), per, top, rowH)
	if len(w.shown) == 0 {
		s.drawText(gtx, image.Pt(lr.Min.X+gtx.Dp(6), lr.Min.Y+gtx.Dp(6)), s.tr.T("routines_none"), bodySp, tok().TextSecondary, lr.Dx())
	}
	if !have {
		return
	}

	// The preview, wrapped to its width and scrolled by lines.
	for _, pe := range areaS(gtx, &w.scroll, pr, pointer.Scroll, pointer.CursorDefault, sem{}) {
		if pe.Kind == pointer.Scroll {
			switch {
			case pe.Scroll.Y > 0:
				w.top += 3
			case pe.Scroll.Y < 0:
				w.top = max(w.top-3, 0)
			}
		}
	}
	blocks := s.rtBlocks(r, d, zp)
	lk := w.blocksKey + "|" + string(rune(pr.Dx()))
	if lk != w.linesKey {
		w.linesKey = lk
		w.lines = w.lines[:0]
		for _, b := range blocks {
			if b.mono || b.gap || b.fn {
				w.lines = append(w.lines, b)
				continue
			}
			ww := pr.Dx()
			if b.ind {
				ww -= gtx.Dp(14)
			}
			for _, ln := range s.wrapW(gtx, b.text, smallSp, ww, 1000) {
				nb := b
				nb.text = ln
				w.lines = append(w.lines, nb)
			}
		}
	}
	lineH := gtx.Dp(proseLineDp) - gtx.Dp(2)
	n := max(pr.Dy()/lineH, 1)
	w.top = max(min(w.top, len(w.lines)-n), 0)
	py := pr.Min.Y
	for i := w.top; i < len(w.lines) && py+lineH <= pr.Max.Y; i++ {
		b := w.lines[i]
		if b.gap {
			py += lineH / 2
			continue
		}
		c := tok().Text
		if b.dim {
			c = tok().TextSecondary
		}
		x := pr.Min.X
		if b.ind {
			x += gtx.Dp(14)
		}
		switch {
		case b.head:
			s.drawProseSeg(gtx, x, py, lineH, encSeg{text: b.text}, true, false, c, pr.Max.X-x)
		case b.fn:
			s.drawProseSeg(gtx, x+gtx.Dp(2), py, lineH, encSeg{text: b.text, code: true}, false, false, c, pr.Max.X-x)
		default:
			s.drawTextFont(gtx, image.Pt(x, py+max((lineH-s.textH(gtx, smallSp))/2, 0)), b.text, smallSp, c, pr.Max.X-x, b.mono)
		}
		py += lineH
	}
}
