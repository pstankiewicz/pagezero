package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strconv"
	"strings"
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
	"gioui.org/widget"

	"pagezero/internal/examples"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/ui/icons"
)

// The Examples window (Help > Examples): a list of small projects with a
// search box and filters by machine, language and topic, a preview of the
// README or the main source, and two actions: open the example as a project
// in a folder the user picks (a new subfolder when it is not empty), or run
// it from a temporary folder. The content is package examples.

const exPreviewLines = 22

// exDDKeys are the keys (with Alt) that open the lists of the machine, the
// language and the topic filter.
var exDDKeys = []key.Name{"M", "L", "T"}

// exDDMod is the modifier of those keys: Alt, except on a Mac where Option with
// a letter types a character into the search box, so Ctrl is used there (Cmd+L
// and Cmd+T are Go to Line and Go to Symbol).
func exDDMod() key.Modifiers {
	if optionTypesOS {
		return key.ModCtrl
	}
	return key.ModAlt
}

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
	mdRows  []encRow // the README as markdown rows, for mdKey, mdW and mdPx
	mdKey   string
	mdW     int
	mdPx    float32
	focus   bool
	tmps    []string // temp projects made by Run, removed on a later run
	pics    map[string]*exPic
	list    listScroll

	machines, langs, topics []string

	// dd is the filter whose list is open (0 machine, 1 language, 2 topic),
	// ddOn says one is; ddSel is the row the keyboard is on, ddAnchor where
	// each filter's button was drawn, ddRows and ddScrim take the pointer.
	dd, ddSel int
	ddOn      bool
	ring      dlgRing
	ddAnchor  [3]image.Rectangle
	ddRows    []*hit
	ddScrim   hit
	bFilter   [3]hit
	// restored says the filters and the example of the last session are in.
	restored bool

	scrim, box, bView, bOpen, bRun, bClose hit
	rows                                   []*hit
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
		w.ddRows = make([]*hit, max(len(w.machines), len(w.langs), len(w.topics)))
		for i := range w.ddRows {
			w.ddRows[i] = new(hit)
		}
		w.search.SingleLine = true
		for range w.all {
			w.rows = append(w.rows, new(hit))
		}
	}
	w.open, w.focus, w.ddOn = true, true, false
	w.ring.reset()
	if !w.restored {
		w.restored = true
		s.exRestore()
	}
	w.refilter()
}

func (s *state) closeExamples() {
	s.exRemember()
	s.exw.open = false
	s.refocus()
}

// exRestore puts the filters and the example of the last session back; a
// value that no longer exists is ignored.
func (s *state) exRestore() {
	w := &s.exw
	if s.sess == nil {
		return
	}
	find := func(list []string, v string) int {
		for i, x := range list {
			if v != "" && x == v {
				return i
			}
		}
		return 0
	}
	w.mach = find(w.machines, s.sess.ExamplesMachine)
	w.lang = find(w.langs, s.sess.ExamplesLanguage)
	w.topic = find(w.topics, s.sess.ExamplesTopic)
	w.refilter()
	for i, e := range w.shown {
		if e.ID == s.sess.ExamplesSelected {
			w.sel = i
		}
	}
}

// exRemember keeps the filters and the example in the session.
func (s *state) exRemember() {
	w := &s.exw
	if s.sess == nil || !w.restored {
		return
	}
	pick := func(list []string, i int) string {
		if i > 0 && i < len(list) {
			return list[i]
		}
		return ""
	}
	sel := ""
	if w.sel < len(w.shown) {
		sel = w.shown[w.sel].ID
	}
	ss := s.sess
	if ss.ExamplesMachine == pick(w.machines, w.mach) && ss.ExamplesLanguage == pick(w.langs, w.lang) &&
		ss.ExamplesTopic == pick(w.topics, w.topic) && ss.ExamplesSelected == sel {
		return
	}
	ss.ExamplesMachine, ss.ExamplesLanguage, ss.ExamplesTopic = pick(w.machines, w.mach), pick(w.langs, w.lang), pick(w.topics, w.topic)
	ss.ExamplesSelected = sel
	s.touch()
}

// exFilter returns the index of filter f (0 machine, 1 language, 2 topic)
// and its values; "" is the first value, "all".
func (w *exWin) exFilter(f int) (*int, []string) {
	switch f {
	case 0:
		return &w.mach, w.machines
	case 1:
		return &w.lang, w.langs
	}
	return &w.topic, w.topics
}

// exOpenDD opens the list of filter f with its current value selected.
func (w *exWin) exOpenDD(f int) {
	idx, _ := w.exFilter(f)
	w.dd, w.ddSel, w.ddOn = f, *idx, true
}

// exPickDD makes value i of the open filter the filter's value.
func (s *state) exPickDD(i int) {
	w := &s.exw
	idx, list := w.exFilter(w.dd)
	if i >= 0 && i < len(list) {
		*idx = i
		w.refilter()
		s.exRemember()
	}
	w.ddOn, w.focus = false, true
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
	w.sel = clampSel(w.sel, len(w.shown))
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
		w.preview = []string{s.tr.TF("examples_error", map[string]any{"Err": s.osErrText(err)})}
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

// exReadmeMarkdown turns the lines of an example's README into text for
// mdRows: the first heading is dropped (the title is above it already), other
// headings become bold lines, and en-dash and star list marks become dashes.
func exReadmeMarkdown(lines []string) string {
	var b strings.Builder
	first := true
	for _, l := range lines {
		l = strings.TrimRight(l, "\r")
		if h := strings.TrimLeft(l, "#"); h != l && strings.HasPrefix(h, " ") {
			if first && strings.HasPrefix(l, "# ") {
				first = false
				continue
			}
			l = "**" + strings.TrimSpace(h)
		}
		if strings.TrimSpace(l) != "" {
			first = false
		}
		switch {
		case strings.HasPrefix(l, "– "), strings.HasPrefix(l, "* "):
			l = "- " + l[strings.IndexByte(l, ' ')+1:]
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}

// exReadmeLocal translates what the example READMEs share: the two section
// captions. In Polish it also says the rest of the README is in English (the
// bodies are not machine-translated).
func (s *state) exReadmeLocal(md, lang string) string {
	if lang != "pl" {
		return md
	}
	md = strings.ReplaceAll(md, "What it teaches:\n", s.tr.T("examples_readme_teaches")+"\n")
	md = strings.ReplaceAll(md, "Things to try:\n", s.tr.T("examples_readme_try")+"\n")
	return s.tr.T("examples_readme_en") + "\n\n" + md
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
		fill(gtx, r, tok().Hover)
		outline(gtx, r, tok().Border)
		txt := s.tr.TF("examples_no_preview", map[string]any{"Machine": s.exMachineName(e.Machine)})
		sp := unit.Sp(12)
		s.drawText(gtx, image.Pt(r.Min.X+(r.Dx()-min(s.textW(gtx, txt, sp), r.Dx()))/2, r.Min.Y+s.vcenter(gtx, sp, r.Dy())), txt, sp, tok().TextSecondary, r.Dx())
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
	outline(gtx, r, tok().Border)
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
	s.exRemember()
	s.ask1(s.dlg.chooseFolder, func(p string) {
		dir := exampleTarget(strings.TrimSpace(p), id)
		if dir == "" {
			return
		}
		if err := examples.Extract(id, dir); err != nil {
			s.status = s.tr.TF("examples_error", map[string]any{"Err": s.osErrText(err)})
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

// exampleTempPrefix starts the name of the temporary project of Run.
const exampleTempPrefix = "pagezero-example-"

// exDropTemps removes the temporary projects of earlier runs, except the one
// that is open now (it goes on the next run).
func (s *state) exDropTemps() {
	w := &s.exw
	cur := s.exp.rootPath()
	keep := w.tmps[:0]
	for _, d := range w.tmps {
		if cur != "" && samePathText(d, cur) {
			keep = append(keep, d)
			continue
		}
		_ = os.RemoveAll(d)
	}
	w.tmps = keep
}

func samePathText(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// isExampleTempName reports whether name is what os.MkdirTemp made for Run:
// the prefix, an example id, a dash and digits.
func isExampleTempName(name string) bool {
	rest, ok := strings.CutPrefix(name, exampleTempPrefix)
	if !ok {
		return false
	}
	i := strings.LastIndexByte(rest, '-')
	if i < 1 || i == len(rest)-1 {
		return false
	}
	for _, c := range rest[i+1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// sweepExampleTemps removes the temporary example projects in dir that are
// older than maxAge: real folders with the exact name pattern of Run, nothing
// else, and links are never followed. It returns how many it removed.
func sweepExampleTemps(dir string, maxAge time.Duration, now time.Time) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || !isExampleTempName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < maxAge {
			continue
		}
		if os.RemoveAll(filepath.Join(dir, e.Name())) == nil {
			n++
		}
	}
	return n
}

// exRun builds the example in a temporary folder and runs it.
func (s *state) exRun() {
	w := &s.exw
	if w.sel >= len(w.shown) {
		return
	}
	id := w.shown[w.sel].ID
	s.exDropTemps()
	dir, err := os.MkdirTemp("", exampleTempPrefix+id+"-")
	if err == nil {
		w.tmps = append(w.tmps, dir)
		err = examples.Extract(id, dir)
	}
	if err != nil {
		s.status = s.tr.TF("examples_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.exRemember()
	w.open = false
	s.openFolderThen(dir, func() { s.disp.Do(ide.CmdRun) })
}

func (s *state) exButton(gtx layout.Context, h *hit, r image.Rectangle, label string, sp unit.Sp, def, off bool, act func()) {
	s.ringDialogBtnOff(gtx, &s.exw.ring, h, r, label, sp, def, off, act)
}

func (s *state) layoutExamples(gtx layout.Context) {
	w := &s.exw
	if !w.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &w.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room
	if w.focus {
		w.focus = false
		gtx.Execute(key.FocusCmd{Tag: &w.search})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs, key.Filter{Focus: &w.search, Name: n})
	}
	// Alt+M, Alt+L and Alt+T (Ctrl on a Mac) open the lists of the filters (machine,
	// language, topic; no keymap uses them); with a list open Enter takes
	// the row.
	for _, n := range exDDKeys {
		fs = append(fs, key.Filter{Focus: &w.search, Name: n, Required: exDDMod()})
	}
	fs = append(fs, key.Filter{Focus: &w.search, Name: key.NameReturn}, key.Filter{Focus: &w.search, Name: key.NameEnter})
	if !w.ddOn {
		fs = append(fs, w.ring.filters(&w.search)...)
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
		if !w.ddOn && w.ring.handle(gtx, ke) {
			continue
		}
		if ke.Modifiers.Contain(exDDMod()) {
			for i, n := range exDDKeys {
				if ke.Name == n {
					w.exOpenDD(i)
				}
			}
			continue
		}
		if w.ddOn {
			_, list := w.exFilter(w.dd)
			switch ke.Name {
			case key.NameEscape:
				w.ddOn = false
			case key.NameUpArrow:
				w.ddSel = clampSel(w.ddSel-1, len(list))
			case key.NameDownArrow:
				w.ddSel = clampSel(w.ddSel+1, len(list))
			case key.NameReturn, key.NameEnter:
				s.exPickDD(w.ddSel)
			}
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			s.closeExamples()
			return
		case key.NameReturn, key.NameEnter:
			s.exOpenAsProject() // Enter runs the default button
			return
		case key.NameUpArrow:
			w.sel = clampSel(w.sel-1, len(w.shown))
		case key.NameDownArrow:
			w.sel = clampSel(w.sel+1, len(w.shown))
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
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card
	s.toasts.dlg = s.toasts.dlg.Union(box)

	x0, y := box.Min.X+pad, box.Min.Y+pad
	s.drawDialogTitle(gtx, image.Pt(x0, y), s.tr.T("examples_title"), boxW)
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

	w.ring.field(gtx, &w.search)
	s.barInput(gtx, &w.search, sr, s.tr.T("examples_search"), false)
	bx, fy := sr.Max.X+gap, y
	for i, lab := range []string{s.tr.T("examples_machine"), s.tr.T("examples_language"), s.tr.T("examples_topic")} {
		idx, list := w.exFilter(i)
		label := lab + ": " + name(list, *idx)
		bw := s.textW(gtx, label, smallSp) + 2*gtx.Dp(10) + gtx.Dp(18)
		if bx+bw > box.Max.X-pad && bx > x0 {
			// Not enough room in the row: the filter goes to the next row.
			bx, fy = x0, fy+btnH+gap
		}
		r := image.Rect(bx, fy, bx+bw, fy+btnH)
		w.ddAnchor[i] = r
		if s.ringBtn(gtx, &w.ring, &w.bFilter[i], r, btnSpec{label: label, icon: icons.ChevronDown, textSp: smallSp, noTip: true, on: w.ddOn && w.dd == i}) {
			if w.ddOn && w.dd == i {
				w.ddOn = false
			} else {
				w.exOpenDD(i)
			}
		}
		bx += bw + gap
	}
	y = fy + btnH + gap

	// The buttons and the note on what Run does with the files: the note
	// goes on its own line above the buttons when it does not fit beside
	// them, and wraps there.
	vl := s.tr.T("examples_readme")
	if !w.showSrc {
		vl = s.tr.T("examples_source")
	}
	none := len(w.shown) == 0
	btns := []struct {
		h     *hit
		label string
		def   bool
		off   bool // acts on the selected example and nothing is selected
		act   func()
	}{
		{&w.bView, vl, false, none, func() { w.showSrc = !w.showSrc; w.prevKey = "" }},
		{&w.bOpen, s.tr.T("examples_open"), true, none, s.exOpenAsProject},
		{&w.bRun, s.tr.T("examples_run"), false, none, s.exRun},
		{&w.bClose, s.tr.T("examples_close"), false, false, s.closeExamples},
	}
	btnsW := 0
	for _, b := range btns {
		btnsW += s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14) + gap
	}
	note := s.tr.T("examples_temp_note")
	noteBeside := s.textW(gtx, note, smallSp) <= box.Max.X-pad-(x0+btnsW)-gap
	var noteLines []string
	noteH := 0
	if !noteBeside {
		noteLines = s.wrapW(gtx, note, smallSp, boxW-2*pad, 3)
		noteH = len(noteLines)*s.textH(gtx, smallSp) + gap
	}

	// The list on the left, the preview on the right.
	listW := boxW * 2 / 5
	bottom := box.Max.Y - pad - btnH - gap - noteH
	lr := image.Rect(x0, y, x0+listW-pad, bottom)
	outline(gtx, lr, tok().Border)
	w.sel = clampSel(w.sel, len(w.shown))
	per := max(lr.Dy()/rowH, 1)
	w.list.wheel(gtx, lr, rowH)
	top := w.list.fit(w.sel, len(w.shown), per)
	ry := lr.Min.Y
	for i := top; i < len(w.shown) && ry+rowH <= lr.Max.Y; i++ {
		e := w.shown[i]
		r := image.Rect(lr.Min.X+1, ry, lr.Max.X-1, ry+rowH)
		title := e.Title(lang)
		for _, pe := range rowS(gtx, w.rows[i], r, pointer.Press, pointer.CursorPointer, sem{role: roleTab, label: title, selected: i == w.sel}) {
			if pe.Kind == pointer.Press {
				w.sel = i
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if i == w.sel {
			fill(gtx, r, tok().Selection)
		}
		s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(6), r.Min.Y+s.vcenter(gtx, bodySp, rowH)), title, bodySp, tok().Text, r.Dx()-gtx.Dp(8))
		ry += rowH
	}
	w.list.drawBar(gtx, lr, len(w.shown), per, top, rowH)
	if len(w.shown) == 0 {
		s.drawText(gtx, image.Pt(lr.Min.X+gtx.Dp(6), lr.Min.Y+gtx.Dp(6)), s.tr.T("examples_none"), bodySp, tok().TextSecondary, lr.Dx())
	}

	px := x0 + listW
	pw := box.Max.X - pad - px
	py := y
	if w.sel < len(w.shown) {
		e := w.shown[w.sel]
		s.drawText(gtx, image.Pt(px, py), e.Title(lang)+"  ("+e.Machine+", "+e.Language+")", bodySp, tok().Text, pw)
		py += s.textH(gtx, bodySp) + 2
		d := e.Desc(lang)
		if e.Needs != "" {
			d += " " + s.tr.TF("examples_needs", map[string]any{"Tool": e.Needs})
		}
		// The description is prose: wrapped, with room between the lines.
		dl := gtx.Dp(proseLineDp) - gtx.Dp(2)
		for _, l := range s.wrapW(gtx, d, smallSp, pw, 4) {
			s.drawText(gtx, image.Pt(px, py+max((dl-s.textH(gtx, smallSp))/2, 0)), l, smallSp, tok().TextSecondary, pw)
			py += dl
		}
		py += gap
		py += s.exShot(gtx, e, image.Pt(px, py), pw, min(gtx.Dp(exShotH), (bottom-py)/2)) + gap
		lh := s.textH(gtx, smallSp)
		lines := s.exPreviewLines()
		if !w.showSrc {
			// The README is markdown, drawn like the help panel's text.
			mdKey := w.prevKey + "|" + lang
			if w.mdKey != mdKey || w.mdW != pw || w.mdPx != gtx.Metric.PxPerSp {
				w.mdRows = s.mdRows(gtx, s.exReadmeLocal(exReadmeMarkdown(lines), lang), pw, 200)
				w.mdKey, w.mdW, w.mdPx = mdKey, pw, gtx.Metric.PxPerSp
			}
			lh = gtx.Dp(proseLineDp)
			for _, row := range w.mdRows {
				if py+lh > bottom {
					break
				}
				s.drawProseRow(gtx, px, py, pw, lh, row, tok().Text)
				py += lh
			}
		} else {
		preview:
			for i, l := range lines {
				if i >= exPreviewLines {
					break
				}
				if py+lh > bottom {
					break preview
				}
				s.drawText(gtx, image.Pt(px, py), l, smallSp, tok().Text, pw)
				py += lh
			}
		}
	}

	// Buttons.
	by := box.Max.Y - pad - btnH
	bx = x0
	for _, b := range btns {
		bw := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(14)
		s.exButton(gtx, b.h, image.Rect(bx, by, bx+bw, by+btnH), b.label, bodySp, b.def, b.off, b.act)
		bx += bw + gap
	}
	if noteBeside {
		s.drawText(gtx, image.Pt(bx+gap, by+s.vcenter(gtx, smallSp, btnH)), note, smallSp, tok().TextSecondary, box.Max.X-pad-bx-gap)
	} else {
		ny := by - noteH + gap/2
		for _, l := range noteLines {
			s.drawText(gtx, image.Pt(x0, ny), l, smallSp, tok().TextSecondary, boxW-2*pad)
			ny += s.textH(gtx, smallSp)
		}
	}
	w.ring.end(gtx)
	if w.ddOn {
		s.layoutExamplesDD(gtx, all, bodySp)
	}
}

// layoutExamplesDD draws the open list of a filter under its button, over
// the rest of the window; a press outside it closes it.
func (s *state) layoutExamplesDD(gtx layout.Context, all string, sp unit.Sp) {
	w := &s.exw
	idx, list := w.exFilter(w.dd)
	for _, pe := range area(gtx, &w.ddScrim, image.Rectangle{Max: gtx.Constraints.Max}, pointer.Press, pointer.CursorDefault) {
		if pe.Kind == pointer.Press {
			w.ddOn, w.focus = false, true
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	rowH := gtx.Dp(24)
	width := 0
	for i := range list {
		t := list[i]
		if i == 0 {
			t = all
		}
		width = max(width, s.textW(gtx, t, sp))
	}
	a := w.ddAnchor[w.dd]
	width = max(width+2*gtx.Dp(12), a.Dx())
	rows := min(len(list), max((gtx.Constraints.Max.Y-a.Max.Y-gtx.Dp(16))/rowH, 1))
	first := min(max(w.ddSel-rows+1, 0), len(list)-rows)
	r := image.Rect(a.Min.X, a.Max.Y+gtx.Dp(2), a.Min.X+width, a.Max.Y+gtx.Dp(2)+rows*rowH)
	_ = areaS(gtx, &w.box, r, pointer.Press, pointer.CursorDefault, sem{role: roleGroup, label: s.tr.T("examples_title")})
	kit.Card(gtx.Ops, gtx, r)
	for k := 0; k < rows; k++ {
		i := first + k
		rr := image.Rect(r.Min.X+1, r.Min.Y+k*rowH, r.Max.X-1, r.Min.Y+(k+1)*rowH)
		t := list[i]
		if i == 0 {
			t = all
		}
		for _, pe := range areaS(gtx, w.ddRows[i], rr, pointer.Press|pointer.Enter, pointer.CursorPointer, sem{role: roleTab, label: t, selected: i == *idx}) {
			switch pe.Kind {
			case pointer.Enter:
				w.ddSel = i
			case pointer.Press:
				s.exPickDD(i)
				gtx.Execute(op.InvalidateCmd{})
				return
			}
		}
		if i == w.ddSel {
			fill(gtx, rr, tok().Selection)
		}
		mark := ""
		if i == *idx {
			mark = "• "
		}
		s.drawText(gtx, image.Pt(rr.Min.X+gtx.Dp(8), rr.Min.Y+s.vcenter(gtx, sp, rowH)), mark+t, sp, tok().Text, rr.Dx()-gtx.Dp(12))
	}
}
