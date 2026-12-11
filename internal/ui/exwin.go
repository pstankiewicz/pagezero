package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"pagezero/internal/examples"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
)

// The Examples window (Help > Examples): a list of small projects with a
// search box and filters by machine, language and topic, a preview of the
// README or the main source, and two actions: open the example as a project
// in a folder the user picks (a new subfolder when it is not empty), or run
// it from a temporary folder. The content is package examples.

const exPreviewLines = 22

// exShotH is the height of the screenshot slot in dp; the slot is there for
// every example, with a placeholder when an example has no picture.
const exShotH = 150

// exPic is a decoded screenshot; a nil op means the example has none.
type exPic struct {
	op   paint.ImageOp
	size image.Point
	ok   bool
}

type exWin struct {
	open    bool
	all     []examples.Example
	shown   []examples.Example
	sel     int
	search  widget.Editor
	mach    int // index into machines; 0 is "all"
	lang    int
	topic   int
	showSrc bool
	preview []string // wrapped lines of the preview
	prevKey string
	focus   bool
	pics    map[string]*exPic

	machines, langs, topics []string

	scrim, box, bMach, bLang, bTopic, bView, bOpen, bRun, bClose hit
	rows                                                         []*hit
}

func (s *state) openExamples() {
	w := &s.exw
	s.closeMenus()
	s.pal.open = false
	if w.all == nil {
		w.all = examples.All()
		w.machines = append([]string{""}, examples.Machines()...)
		w.langs = append([]string{""}, examples.Languages()...)
		w.topics = append([]string{""}, examples.Topics()...)
		w.search.SingleLine = true
		for range w.all {
			w.rows = append(w.rows, new(hit))
		}
	}
	w.open, w.focus = true, true
	w.refilter()
}

func (s *state) closeExamples() {
	s.exw.open = false
	s.refocus()
}

// refilter makes the shown list from the search text and the filters.
func (w *exWin) refilter() {
	q := strings.ToLower(strings.TrimSpace(w.search.Text()))
	w.shown = w.shown[:0]
	for _, e := range w.all {
		if w.mach > 0 && e.Machine != w.machines[w.mach] || w.lang > 0 && e.Language != w.langs[w.lang] {
			continue
		}
		if w.topic > 0 {
			ok := false
			for _, t := range e.Topics {
				ok = ok || t == w.topics[w.topic]
			}
			if !ok {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(e.ID+" "+e.TitleEN+" "+e.TitlePL+" "+e.DescEN+" "+e.DescPL), q) {
			continue
		}
		w.shown = append(w.shown, e)
	}
	w.sel = min(w.sel, len(w.shown)-1)
	w.sel = max(w.sel, 0)
	w.prevKey = ""
}

// exPreview loads the text to show for the selected example.
func (s *state) exPreviewLines() []string {
	w := &s.exw
	if w.sel >= len(w.shown) {
		return nil
	}
	e := w.shown[w.sel]
	k := e.ID
	if w.showSrc {
		k += "#src"
	}
	if k == w.prevKey {
		return w.preview
	}
	w.prevKey, w.preview = k, nil
	fl, err := examples.Files(e.ID)
	if err != nil {
		w.preview = []string{s.tr.TF("examples_error", map[string]any{"Err": err})}
		return w.preview
	}
	want := "README.md"
	if w.showSrc {
		want = e.Main
	}
	for _, f := range fl {
		if f.Path == want {
			w.preview = strings.Split(strings.ReplaceAll(string(f.Data), "\t", "    "), "\n")
		}
	}
	return w.preview
}

// exPicture returns the screenshot of an example, decoded once. ok is false
// for an example without one (or with a damaged or oversized file).
func (w *exWin) exPicture(id string) *exPic {
	if p, ok := w.pics[id]; ok {
		return p
	}
	if w.pics == nil {
		w.pics = map[string]*exPic{}
	}
	p := &exPic{}
	w.pics[id] = p
	b, ok := examples.Shot(id)
	if !ok {
		return p
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() > 1024 || img.Bounds().Dy() > 1024 || img.Bounds().Empty() {
		return p
	}
	p.op = paint.NewImageOp(img)
	p.op.Filter = paint.FilterNearest
	p.size, p.ok = img.Bounds().Size(), true
	return p
}

// exShot draws the screenshot slot of e in a box of at most maxW by slotH
// pixels at p and returns the height taken. Without a picture the slot holds
// the name of the machine and "no preview".
func (s *state) exShot(gtx layout.Context, e examples.Example, p image.Point, maxW, slotH int) int {
	pic := s.exw.exPicture(e.ID)
	if !pic.ok {
		r := image.Rect(p.X, p.Y, p.X+min(maxW, slotH*4/3), p.Y+slotH)
		fill(gtx, r, colHover)
		outline(gtx, r, colBorder)
		txt := s.tr.TF("examples_no_preview", map[string]any{"Machine": s.exMachineName(e.Machine)})
		sp := unit.Sp(12)
		s.drawText(gtx, image.Pt(r.Min.X+(r.Dx()-min(s.textW(gtx, txt, sp), r.Dx()))/2, r.Min.Y+s.vcenter(gtx, sp, r.Dy())), txt, sp, colDim, r.Dx())
		return slotH
	}
	// The largest whole-or-fractional scale that fits the slot.
	sc := min(float32(maxW)/float32(pic.size.X), float32(slotH)/float32(pic.size.Y))
	w, h := int(float32(pic.size.X)*sc), int(float32(pic.size.Y)*sc)
	r := image.Rect(p.X, p.Y, p.X+w, p.Y+h)
	st := clip.Rect(r).Push(gtx.Ops)
	off := op.Offset(p).Push(gtx.Ops)
	tr := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
	pic.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	tr.Pop()
	off.Pop()
	st.Pop()
	outline(gtx, r, colBorder)
	return h
}

// exMachineName is the display name of a machine ID of the catalogue.
func (s *state) exMachineName(id string) string {
	if m, ok := machine.Get(id); ok {
		return m.ShortName
	}
	return strings.ToUpper(id)
}

func (s *state) exLang() string { return s.tr.Language().String() }

// exOpenAsProject asks for a folder and puts the example in it.
func (s *state) exOpenAsProject() {
	w := &s.exw
	if w.sel >= len(w.shown) {
		return
	}
	id := w.shown[w.sel].ID
	s.ask1(s.dlg.chooseFolder, func(p string) {
		dir := exampleTarget(strings.TrimSpace(p), id)
		if dir == "" {
			return
		}
		if err := examples.Extract(id, dir); err != nil {
			s.status = s.tr.TF("examples_error", map[string]any{"Err": err})
			return
		}
		s.exw.open = false
		s.status = s.tr.TF("examples_opened", map[string]any{"Dir": dir})
		s.openFolderPath(dir)
	})
}

// exampleTarget is dir when it does not exist or is empty, else a new
// subfolder pagezero-example-<id> (with -2, -3, ... when taken).
func exampleTarget(dir, id string) string {
	if dir == "" || dirFree(dir) {
		return dir
	}
	sub := filepath.Join(dir, "pagezero-example-"+id)
	for i := 2; i < 50 && !dirFree(sub); i++ {
		sub = filepath.Join(dir, "pagezero-example-"+id+"-"+strconv.Itoa(i))
	}
	return sub
}

// exRun builds the example in a temporary folder and runs it.
func (s *state) exRun() {
	w := &s.exw
	if w.sel >= len(w.shown) {
		return
	}
	id := w.shown[w.sel].ID
	dir, err := os.MkdirTemp("", "pagezero-example-"+id+"-")
	if err == nil {
		err = examples.Extract(id, dir)
	}
	if err != nil {
		s.status = s.tr.TF("examples_error", map[string]any{"Err": err})
		return
	}
	w.open = false
	s.openFolderThen(dir, func() { s.disp.Do(ide.CmdRun) })
}

func (s *state) exButton(gtx layout.Context, h *hit, r image.Rectangle, label string, sp unit.Sp, def bool, act func()) {
	for _, pe := range areaS(gtx, h, r, pointer.Press, pointer.CursorPointer, btnSem(label)) {
		if pe.Kind == pointer.Press {
			act()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if def {
		fill(gtx, r, colAccentB)
		outline(gtx, r, colFocus)
	} else {
		fill(gtx, r, colHover)
	}
	s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(10), r.Min.Y+s.vcenter(gtx, sp, r.Dy())), label, sp, colText, r.Dx()-gtx.Dp(12))
}

func cycle(i, n int) int { return (i + 1) % n }

func (s *state) layoutExamples(gtx layout.Context) {
	w := &s.exw
	if !w.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, colScrim)
	_ = area(gtx, &w.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	if w.focus {
		w.focus = false
		gtx.Execute(key.FocusCmd{Tag: &w.search})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs, key.Filter{Focus: &w.search, Name: n})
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
			s.closeExamples()
			return
		case key.NameUpArrow:
			w.sel = max(w.sel-1, 0)
		case key.NameDownArrow:
			w.sel = min(w.sel+1, len(w.shown)-1)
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

	lang := s.exLang()
	titleSp, bodySp, smallSp := unit.Sp(14), unit.Sp(13), unit.Sp(12)
	pad, gap := gtx.Dp(14), gtx.Dp(8)
	rowH, btnH := gtx.Dp(22), gtx.Dp(26)
	boxW := min(gtx.Dp(940), win.X-2*gtx.Dp(16))
	boxH := min(gtx.Dp(620), win.Y-2*gtx.Dp(16))
	box := image.Rect((win.X-boxW)/2, (win.Y-boxH)/2, (win.X+boxW)/2, (win.Y+boxH)/2)
	_ = areaS(gtx, &w.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("examples_title")))
	fill(gtx, box, colPopup)
	outline(gtx, box, colBorder)

	x0, y := box.Min.X+pad, box.Min.Y+pad
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("examples_title"), titleSp, colText, boxW)
	y += s.textH(gtx, titleSp) + gap

	// Search and filters.
	all := s.tr.T("examples_all")
	name := func(list []string, i int) string {
		if i == 0 {
			return all
		}
		return list[i]
	}
	sr := image.Rect(x0, y, x0+gtx.Dp(240), y+btnH)

	s.barInput(gtx, &w.search, sr, s.tr.T("examples_search"), false)
	bx := sr.Max.X + gap
	for _, f := range []struct {
		h     *hit
		label string
		idx   *int
		n     int
	}{
		{&w.bMach, s.tr.T("examples_machine") + ": " + name(w.machines, w.mach), &w.mach, len(w.machines)},
		{&w.bLang, s.tr.T("examples_language") + ": " + name(w.langs, w.lang), &w.lang, len(w.langs)},
		{&w.bTopic, s.tr.T("examples_topic") + ": " + name(w.topics, w.topic), &w.topic, len(w.topics)},
	} {
		bw := s.textW(gtx, f.label, smallSp) + 2*gtx.Dp(10)
		s.exButton(gtx, f.h, image.Rect(bx, y, bx+bw, y+btnH), f.label, smallSp, false, func() {
			*f.idx = cycle(*f.idx, f.n)
			w.refilter()
		})
		bx += bw + gap
	}
	y += btnH + gap

	// The list on the left, the preview on the right.
	listW := boxW * 2 / 5
	bottom := box.Max.Y - pad - btnH - gap
	lr := image.Rect(x0, y, x0+listW-pad, bottom)
	outline(gtx, lr, colBorder)
	top := 0
	if per := lr.Dy() / rowH; w.sel >= per && per > 0 {
		top = w.sel - per + 1
	}
	ry := lr.Min.Y
	for i := top; i < len(w.shown) && ry+rowH <= lr.Max.Y; i++ {
		e := w.shown[i]
		r := image.Rect(lr.Min.X+1, ry, lr.Max.X-1, ry+rowH)
		title := e.Title(lang)
		for _, pe := range areaS(gtx, w.rows[i], r, pointer.Press, pointer.CursorPointer, sem{role: roleTab, label: title, selected: i == w.sel}) {
			if pe.Kind == pointer.Press {
				w.sel = i
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if i == w.sel {
			fill(gtx, r, colSel)
		}
		s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(6), r.Min.Y+s.vcenter(gtx, bodySp, rowH)), title, bodySp, colText, r.Dx()-gtx.Dp(8))
		ry += rowH
	}
	if len(w.shown) == 0 {
		s.drawText(gtx, image.Pt(lr.Min.X+gtx.Dp(6), lr.Min.Y+gtx.Dp(6)), s.tr.T("examples_none"), bodySp, colDim, lr.Dx())
	}

	px := x0 + listW
	pw := box.Max.X - pad - px
	py := y
	if w.sel < len(w.shown) {
		e := w.shown[w.sel]
		s.drawText(gtx, image.Pt(px, py), e.Title(lang)+"  ("+e.Machine+", "+e.Language+")", bodySp, colText, pw)
		py += s.textH(gtx, bodySp) + 2
		d := e.Desc(lang)
		if e.Needs != "" {
			d += " " + s.tr.TF("examples_needs", map[string]any{"Tool": e.Needs})
		}
		py += s.drawText(gtx, image.Pt(px, py), d, smallSp, colDim, pw) + gap
		py += s.exShot(gtx, e, image.Pt(px, py), pw, min(gtx.Dp(exShotH), (bottom-py)/2)) + gap
		lines := s.exPreviewLines()
		lh := s.textH(gtx, smallSp)
		for i := 0; i < len(lines) && i < exPreviewLines && py+lh <= bottom; i++ {
			s.drawText(gtx, image.Pt(px, py), lines[i], smallSp, colText, pw)
			py += lh
		}
	}

	// Buttons.
	by := box.Max.Y - pad - btnH
	vl := s.tr.T("examples_readme")
	if !w.showSrc {
		vl = s.tr.T("examples_source")
	}
	bx = x0
	for _, b := range []struct {
		h     *hit
		label string
		def   bool
		act   func()
	}{
		{&w.bView, vl, false, func() { w.showSrc = !w.showSrc; w.prevKey = "" }},
		{&w.bOpen, s.tr.T("examples_open"), true, s.exOpenAsProject},
		{&w.bRun, s.tr.T("examples_run"), false, s.exRun},
		{&w.bClose, s.tr.T("examples_close"), false, s.closeExamples},
	} {
		bw := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14)
		s.exButton(gtx, b.h, image.Rect(bx, by, bx+bw, by+btnH), b.label, bodySp, b.def, b.act)
		bx += bw + gap
	}
}
