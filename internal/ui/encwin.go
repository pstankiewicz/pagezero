package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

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

	"pagezero/internal/encyclopedia"
	"pagezero/internal/helpref"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The Encyclopedia window (Help > Encyclopedia, the palette, and the
// "Encyclopedia" button of the help panel after F1): a search box and a tag
// filter over the entries of package encyclopedia, a list, and the entry
// itself rendered as monospace text that scrolls. Code blocks carry three
// actions: insert the code at the caret, open the step as a project in a
// folder the user picks (a new subfolder when it is not empty), and run the
// step from a temporary folder in VICE without touching the open project.
// The encyclopedia is loaded on the first open; nothing of it is in memory
// before.

type encRowKind uint8

const (
	encText    encRowKind = iota
	encCode               // a line of a code block
	encBar                // the action bar of a code block
	encShot               // a row covered by a screenshot
	encHead               // a section heading
	encTable              // a line of the evolution table
	encCaption            // the line under a screenshot
)

// encSeg is a run of text of a row starting at col (pixels from the
// row's left edge in the window; columns in tests that measure in runes).
type encSeg struct {
	col  int
	end  int // where it ends, by the measure that laid it out
	text string
	link string // an entry ID: the run is a link
	code bool
}

type encRow struct {
	kind   encRowKind
	segs   []encSeg
	bold   bool
	accent bool   // drawn in the accent colour (quotes in the help)
	step   string // code, bar and image rows
	file   string // code and bar rows: the step's file shown
	img    string // image rows: the key of the screenshot
	off    int    // image rows: which row of the image this is
}

type encPic struct {
	op   paint.ImageOp
	size image.Point
}

type encWin struct {
	paneEmpty bool // the last frame drew the empty state in place of an entry
	open      bool
	cat       *encyclopedia.Catalogue
	shown     []*encyclopedia.Entry
	sel       int    // index into shown
	cur       string // the entry shown
	back      []string
	tags      []string // "" first: all
	tag       int

	search widget.Editor
	focus  bool
	ring   dlgRing // Tab walks search, the buttons and the visible step buttons

	// The laid out entry.
	rows    []encRow
	rowsFor string // cur + language + columns the rows were made for
	top     int
	page    int // rows of the last frame's view

	// The result list: its first visible row, the wheel remainder and the
	// selection the offset was last fitted to.
	listTop, listSeen int
	listAcc           float32
	listArea          hit
	listBar, viewBar  scrollBar

	imgs map[string]*encPic

	runDir string // the temporary folder of the last Run step
	// oldRunDirs are earlier Run folders, removed once no run uses them.
	oldRunDirs []string

	scrim, box, bTag, bBack, bClose, view hit
	list                                  []*hit
	hits                                  []*hit
}

// encLang is the language of the encyclopedia: the interface's.
func (s *state) encLang() string { return helpref.Lang(s.tr.Language().String()) }

// encCatalogueOverride replaces the embedded catalogue; tests set it so that
// a window that opens at start-up does not parse the embedded entries.
var encCatalogueOverride *encyclopedia.Catalogue

// catalogue loads the encyclopedia on first use.
func (w *encWin) catalogue() *encyclopedia.Catalogue {
	if w.cat == nil {
		if encCatalogueOverride != nil {
			w.cat = encCatalogueOverride
			return w.cat
		}
		w.cat = encyclopedia.Load()
	}
	return w.cat
}

// openEncyclopedia opens the window; query, when not empty, is put in the
// search box (F1's "Encyclopedia" button passes the address or mnemonic).
func (s *state) openEncyclopedia(query string) {
	w := &s.enc
	s.closeMenus()
	s.pal.open = false
	c := w.catalogue()
	if w.tags == nil {
		w.tags = append([]string{""}, c.Tags()...)
		w.search.SingleLine = true
	}
	if query != "" {
		w.search.SetText(query)
		w.tag = 0
	}
	w.open, w.focus = true, true
	w.ring.reset()
	w.refilter()
	if query != "" || w.cur == "" {
		w.selectShown(0)
	}
	s.touch()
}

// restoreEncyclopedia opens the window again at the entry the last session
// ended on, when it was open.
func (s *state) restoreEncyclopedia() {
	if s.sess == nil || !s.sess.EncOpen {
		return
	}
	s.openEncyclopedia("")
	w := &s.enc
	if id := s.sess.EncEntry; id != "" && w.catalogue().Get(id) != nil {
		w.cur, w.top = id, 0
		for i, e := range w.shown {
			if e.ID == id {
				w.sel = i
			}
		}
	}
}

func (s *state) closeEncyclopedia() {
	s.enc.open = false
	s.touch()
	s.retireEncRunDir()
	s.refocus()
}

// encRunActiveHook stands in for the controller in tests.
var encRunActiveHook func() bool

// encRunActive says whether a run is building, starting or running: the
// folder of a Run step may still be read then (R65E-P4).
func (s *state) encRunActive() bool {
	if encRunActiveHook != nil {
		return encRunActiveHook()
	}
	switch s.ctl.Status().Kind {
	case ide.KindBuilding, ide.KindLaunching, ide.KindRunning, ide.KindSending:
		return true
	}
	return false
}

// encAdoptRunDir makes dir the folder of the current Run step; the one
// before it is removed once no run uses it.
func (s *state) encAdoptRunDir(dir string) {
	s.retireEncRunDir()
	s.enc.runDir = dir
}

// retireEncRunDir puts the folder of the last Run step on the list of
// folders to remove, and removes the list when no run is under way.
func (s *state) retireEncRunDir() {
	if d := s.enc.runDir; d != "" {
		s.enc.oldRunDirs = append(s.enc.oldRunDirs, d)
		s.enc.runDir = ""
	}
	s.sweepEncRunDirs()
}

// sweepEncRunDirs removes the retired folders once the run has ended. poll
// calls it.
func (s *state) sweepEncRunDirs() {
	if len(s.enc.oldRunDirs) == 0 || s.encRunActive() {
		return
	}
	for _, d := range s.enc.oldRunDirs {
		_ = os.RemoveAll(d)
	}
	s.enc.oldRunDirs = nil
}

// cleanEncRunDir removes every folder of the Run steps, at exit.
func (s *state) cleanEncRunDir() {
	if d := s.enc.runDir; d != "" {
		s.enc.oldRunDirs = append(s.enc.oldRunDirs, d)
		s.enc.runDir = ""
	}
	for _, d := range s.enc.oldRunDirs {
		_ = os.RemoveAll(d)
	}
	s.enc.oldRunDirs = nil
}

// refilter makes the list from the search text and the tag.
func (w *encWin) refilter() {
	c := w.catalogue()
	q := strings.TrimSpace(w.search.Text())
	tag := w.tags[min(w.tag, len(w.tags)-1)]
	w.shown = w.shown[:0]
	w.listSeen = -1 // fit the list to the selection again
	ok := func(e *encyclopedia.Entry) bool {
		if tag == "" {
			return true
		}
		for _, t := range e.Tags {
			if t == tag {
				return true
			}
		}
		return false
	}
	if q == "" {
		for _, e := range c.All() {
			if ok(e) {
				w.shown = append(w.shown, e)
			}
		}
	} else {
		for _, h := range c.Search(q) {
			if ok(h.Entry) {
				w.shown = append(w.shown, h.Entry)
			}
		}
	}
	w.sel = 0
	for i, e := range w.shown {
		if e.ID == w.cur {
			w.sel = i
		}
	}
	for len(w.list) < len(w.shown) {
		w.list = append(w.list, new(hit))
	}
}

// selectShown shows the i-th entry of the list.
func (w *encWin) selectShown(i int) {
	if i < 0 || i >= len(w.shown) {
		return
	}
	w.sel = i
	if w.shown[i].ID != w.cur {
		w.cur, w.top = w.shown[i].ID, 0
	}
}

// fitList returns the first visible row of a list with per rows in view. The
// offset moves with the mouse wheel; it follows the selection only when the
// selection has moved since the last call. The offset stays in range.
func (w *encWin) fitList(per int) int {
	per = max(per, 1)
	if w.sel != w.listSeen {
		w.listSeen = w.sel
		if w.sel < w.listTop {
			w.listTop = w.sel
		} else if w.sel >= w.listTop+per {
			w.listTop = w.sel - per + 1
		}
	}
	w.listTop = min(max(w.listTop, 0), max(len(w.shown)-per, 0))
	return w.listTop
}

// follow shows a linked entry and remembers the one shown for Back.
func (w *encWin) follow(id string) {
	if w.catalogue().Get(id) == nil || id == w.cur {
		return
	}
	if w.cur != "" {
		w.back = append(w.back, w.cur)
		if len(w.back) > 50 {
			w.back = w.back[1:]
		}
	}
	w.cur, w.top = id, 0
	for i, e := range w.shown {
		if e.ID == id {
			w.sel = i
		}
	}
}

func (w *encWin) goBack() {
	if len(w.back) == 0 {
		return
	}
	id := w.back[len(w.back)-1]
	w.back = w.back[:len(w.back)-1]
	w.cur, w.top = id, 0
	for i, e := range w.shown {
		if e.ID == id {
			w.sel = i
		}
	}
}

func (w *encWin) entry() *encyclopedia.Entry {
	if w.cur == "" {
		return nil
	}
	return w.catalogue().Get(w.cur)
}

// hit returns the i-th pointer tag of the view.
func (w *encWin) hit(i int) *hit {
	for len(w.hits) <= i {
		w.hits = append(w.hits, new(hit))
	}
	return w.hits[i]
}

// ---- laying out an entry as rows ----

// encToken is a word of a paragraph with the attributes of its span.
type encToken struct {
	text  string
	link  string
	code  bool
	space bool // a space comes before it
}

func encTokens(spans []encyclopedia.Span) []encToken {
	var out []encToken
	space := false
	for _, sp := range spans {
		t := sp.Text
		for t != "" {
			i := 0
			for i < len(t) && t[i] == ' ' {
				i++
			}
			if i > 0 {
				space, t = true, t[i:]
				continue
			}
			j := strings.IndexByte(t, ' ')
			if j < 0 {
				j = len(t)
			}
			out = append(out, encToken{text: t[:j], link: sp.Link, code: sp.Code, space: space && len(out) > 0})
			space, t = false, t[j:]
		}
	}
	return out
}

// wrapSpans wraps a paragraph to width, in the units of measure (pixels
// in the window), which gives the width of a run in its font (code or not).
// The first line starts at indent with prefix; the others at indent plus the
// prefix's width. A word wider than a line is cut between runes.
func wrapSpans(spans []encyclopedia.Span, width, indent int, prefix string, measure func(text string, code bool) int) [][]encSeg {
	toks := encTokens(spans)
	start := indent
	if prefix != "" {
		start += measure(prefix, false)
	}
	width = max(width, start+8*max(measure("n", false), 1))
	spaceW := func(code bool) int { return max(measure("a b", code)-measure("ab", code), 1) }
	var lines [][]encSeg
	var line []encSeg
	if prefix != "" {
		line = append(line, encSeg{col: indent, text: prefix, end: start})
	}
	x := start
	add := func(t encToken, text string, w int) {
		n := len(line)
		if n > 0 && line[n-1].link == t.link && line[n-1].code == t.code && line[n-1].end == x {
			line[n-1].text += text
			line[n-1].end = x + w
			x += w
			return
		}
		if n > 0 {
			// A run ends: measure it whole. The sum of its words' widths
			// runs ahead of the drawn text (each width is rounded up), which
			// would leave a gap before the next run.
			p := &line[n-1]
			if e := p.col + measure(p.text, p.code); e != p.end && x == p.end {
				x, p.end = e, e
			}
		}
		line = append(line, encSeg{col: x, text: text, link: t.link, code: t.code, end: x + w})
		x += w
	}
	for _, t := range toks {
		w := measure(t.text, t.code)
		// The space between two runs of different kinds is plain text: a
		// code span's background and a link's line do not cover it.
		sp, st := 0, encToken{}
		if t.space && x > start {
			if n := len(line); n > 0 && line[n-1].link == t.link && line[n-1].code == t.code {
				st = t
			}
			sp = spaceW(st.code)
		}
		if x > start && x+sp+w > width {
			lines = append(lines, line)
			line, x, sp = nil, start, 0
		}
		if sp > 0 {
			add(st, " ", sp)
		}
		text := t.text
		for x+w > width && text != "" {
			// Cut: as many runes as fit on what is left of the line.
			r := []rune(text)
			k, kw := 0, 0
			for k < len(r) {
				cw := measure(string(r[:k+1]), t.code)
				if x+cw > width && k > 0 {
					break
				}
				k, kw = k+1, cw
			}
			add(t, string(r[:k]), kw)
			lines = append(lines, line)
			line, x, text = nil, start, string(r[k:])
			w = measure(text, t.code)
		}
		if text != "" {
			add(t, text, w)
		}
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	return lines
}

// encLayoutRows lays the entry out widthPx wide: prose wrapped by its
// measured width, code and the table in monospace; rowH and the width
// decide how many rows a screenshot covers.
func (s *state) encLayoutRows(gtx layout.Context, e *encyclopedia.Entry, rowH, widthPx int) []encRow {
	w := &s.enc
	lang := s.encLang()
	pxPerDp := gtx.Metric.PxPerDp
	cols := s.monoCols(gtx, widthPx)
	cw := s.monoW(gtx, " ", codeSp)
	var rows []encRow
	blank := func() {
		if n := len(rows); n > 0 && !(rows[n-1].kind == encText && len(rows[n-1].segs) == 0) {
			rows = append(rows, encRow{})
		}
	}
	text := func(t string, bold bool, kind encRowKind) {
		for _, l := range wrapSpans([]encyclopedia.Span{{Text: t}}, widthPx, 0, "", s.proseMeasure(gtx, bold)) {
			rows = append(rows, encRow{kind: kind, segs: l, bold: bold})
		}
	}
	text(e.Title.In(lang), true, encHead)
	title := func(id string) string { return w.catalogue().Title(id, lang) }
	for _, b := range e.Blocks(lang, title) {
		switch b.Kind {
		case encyclopedia.KindSection:
			blank()
			text(s.encSection(b.Text), true, encHead)
		case encyclopedia.KindHeading:
			blank()
			text(b.Text, true, encText)
		case encyclopedia.KindPara, encyclopedia.KindBullet:
			prefix := ""
			if b.Kind == encyclopedia.KindBullet {
				prefix = "• "
			} else {
				blank()
			}
			for _, l := range wrapSpans(b.Spans, widthPx, 0, prefix, s.proseMeasure(gtx, false)) {
				rows = append(rows, encRow{segs: l})
			}
		case encyclopedia.KindCode:
			blank()
			rows = append(rows, encRow{kind: encBar, step: b.Step, file: b.File})
			for _, l := range strings.Split(strings.TrimRight(b.Text, "\n"), "\n") {
				l = strings.ReplaceAll(strings.TrimRight(l, "\r"), "\t", "        ")
				rows = append(rows, encRow{kind: encCode, step: b.Step, file: b.File, segs: []encSeg{{col: cw, text: l, code: true}}})
			}
			blank()
		case encyclopedia.KindShot:
			im := s.encImage(e, b.Step)
			if im == nil {
				continue
			}
			blank()
			k := encyclopedia.ShotName(e.ID, b.Step)
			hpx := int(float32(im.size.Y) * encShotScale(im.size.X, widthPx, pxPerDp))
			n := (hpx + rowH - 1) / max(rowH, 1)
			for i := 0; i < n; i++ {
				rows = append(rows, encRow{kind: encShot, img: k, step: b.Step, off: i})
			}
			rows = append(rows, encRow{kind: encCaption, segs: []encSeg{{text: s.tr.TF("enc_shot_caption", map[string]any{"Step": b.Step})}}})
		case encyclopedia.KindEvolution:
			blank()
			for _, r := range s.encTable(e, cols) {
				for i := range r.segs {
					r.segs[i].col *= cw
					r.segs[i].code = true
				}
				rows = append(rows, r)
			}
		}
	}
	return rows
}

// encShotScale is the scale a screenshot is drawn at: one image pixel per
// dp, smaller when the view is narrower.
func encShotScale(imgW, widthPx int, pxPerDp float32) float32 {
	sc := pxPerDp
	if f := float32(widthPx) / float32(max(imgW, 1)); f < sc {
		sc = f
	}
	return sc
}

// encTable formats the evolution table as monospace rows.
func (s *state) encTable(e *encyclopedia.Entry, cols int) []encRow {
	lang := s.encLang()
	head := []string{s.tr.T("enc_evo_step"), s.tr.T("enc_evo_approach"), s.tr.T("enc_evo_cycles"), s.tr.T("enc_evo_loop"), s.tr.T("enc_evo_bytes")}
	rate := false // the bytes-a-second column only for entries that measure one
	for _, r := range e.Evolution {
		rate = rate || r.Rate > 0
	}
	if rate {
		head = append(head, s.tr.T("enc_evo_rate"))
	}
	cells := [][]string{head}
	for _, r := range e.Evolution {
		num := func(n int) string {
			if n == 0 {
				return "-"
			}
			return strconv.Itoa(n)
		}
		row := []string{r.Step, r.Label.In(lang), num(r.Cycles), num(r.Loop), num(r.Size)}
		if rate {
			row = append(row, num(r.Rate))
		}
		cells = append(cells, row)
	}
	widths := make([]int, len(head))
	for _, row := range cells {
		for i, c := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(c))
		}
	}
	// The approach column takes what the others leave.
	other := 0
	for i, wd := range widths {
		if i != 1 {
			other += wd + 2
		}
	}
	widths[1] = max(min(widths[1], cols-other), 8)
	var out []encRow
	for ri, row := range cells {
		var b strings.Builder
		for i, c := range row {
			r := []rune(c)
			if len(r) > widths[i] {
				r = append(r[:widths[i]-1], '…')
			}
			pad := strings.Repeat(" ", widths[i]-len(r))
			if i >= 2 { // numbers to the right
				b.WriteString(pad + string(r))
			} else {
				b.WriteString(string(r) + pad)
			}
			if i < len(row)-1 {
				b.WriteString("  ")
			}
		}
		out = append(out, encRow{kind: encTable, bold: ri == 0, segs: []encSeg{{col: 1, text: b.String()}}})
	}
	return out
}

// encImage decodes a screenshot of the entry shown; the images of one entry
// are kept, the others dropped.
func (s *state) encImage(e *encyclopedia.Entry, step string) *encPic {
	w := &s.enc
	k := encyclopedia.ShotName(e.ID, step)
	if im, ok := w.imgs[k]; ok {
		return im
	}
	b, ok := w.catalogue().Shot(e.ID, step)
	if !ok {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() > 1024 || img.Bounds().Dy() > 1024 {
		return nil
	}
	if w.imgs == nil {
		w.imgs = map[string]*encPic{}
	}
	op := paint.NewImageOp(img)
	op.Filter = paint.FilterNearest
	im := &encPic{op: op, size: img.Bounds().Size()}
	w.imgs[k] = im
	return im
}

// ---- actions ----

// encInsert pastes a file of a step at the caret of the shown editor.
func (s *state) encInsert(step, file string) {
	e := s.enc.entry()
	t := s.fgroup().cur()
	if e == nil || t == nil || t.od == nil || t.od.doc.Buf.ReadOnly() {
		s.status = s.tr.T("enc_no_editor")
		return
	}
	text := e.CodeOf(step, file)
	off := t.ed.CaretOffset()
	if off > 0 && t.od.doc.Buf.Slice(off-1, off, nil)[0] != '\n' {
		text = "\n" + text
	}
	t.ed.InsertText(text)
	s.status = s.tr.TF("enc_inserted", map[string]any{"Step": step})
	s.focus = true // the panel stays open; typing goes on in the editor
}

// encTarget is dir when it does not exist or is empty, else a new subfolder
// pagezero-<id>-<step> (with -2, -3, ... when taken).
func encTarget(dir, id, step string) string {
	if dir == "" || dirFree(dir) {
		return dir
	}
	base := filepath.Join(dir, "pagezero-"+id+"-"+step)
	sub := base
	for i := 2; i < 50 && !dirFree(sub); i++ {
		sub = base + "-" + strconv.Itoa(i)
	}
	return sub
}

// encOpenStep asks for a folder and opens the step there as a project.
func (s *state) encOpenStep(step string) {
	e := s.enc.entry()
	if e == nil {
		return
	}
	s.ask1(s.dlg.chooseFolder, func(p string) {
		dir := encTarget(strings.TrimSpace(p), e.ID, step)
		if dir == "" {
			return
		}
		if err := e.Extract(step, dir); err != nil {
			s.status = s.tr.TF("enc_error", map[string]any{"Err": s.osErrText(err)})
			return
		}
		s.enc.open = false
		s.status = s.tr.TF("enc_opened", map[string]any{"Dir": dir})
		s.openFolderPath(dir)
	})
}

// encRunStep builds the step in a temporary folder and runs it in VICE. The
// open project stays as it is.
func (s *state) encRunStep(step string) {
	if s.recordingBlocks() {
		return
	}
	w := &s.enc
	e := w.entry()
	if e == nil {
		return
	}
	dir, err := os.MkdirTemp("", "pagezero-enc-")
	if err == nil {
		err = e.Extract(step, filepath.Join(dir, e.ID+"-"+step))
	}
	var p *project.Project
	if err == nil {
		p, err = project.Load(filepath.Join(dir, e.ID+"-"+step))
	}
	if err == nil && len(p.Targets) == 0 {
		err = os.ErrNotExist
	}
	if err == nil {
		err = s.ctl.Start(ide.Job{Project: p, Target: p.Targets[0].Name, Run: true})
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		if err == ide.ErrBusy {
			s.status = s.tr.T("status_build_busy")
		} else {
			s.status = s.tr.TF("enc_error", map[string]any{"Err": s.osErrText(err)})
		}
		return
	}
	s.encAdoptRunDir(dir)
	s.status = s.tr.TF("enc_running", map[string]any{"Step": step, "Title": e.Title.In(s.encLang())})
	s.poll()
}

// ---- drawing ----

func (s *state) encButton(gtx layout.Context, h *hit, r image.Rectangle, label string, sp unit.Sp, def bool, act func()) {
	s.ringDialogBtn(gtx, &s.enc.ring, h, r, label, sp, def, act)
}

// encPanelDp is the height of the encyclopedia panel; it never takes more
// than half of the column it sits in.
const encPanelDp = 360

// encLowDp is the height of the space below which the panel takes 60%.
const encLowDp = 650

// encPanelHeight is the height of the panel: 360 dp, at most half of the
// space, but 60% of it in a low window, so the article keeps room to read.
func encPanelHeight(gtx layout.Context) int {
	maxY := gtx.Constraints.Max.Y
	if maxY < gtx.Dp(encLowDp) {
		return min(gtx.Dp(encPanelDp), maxY*6/10)
	}
	return min(gtx.Dp(encPanelDp), maxY/2)
}

// ellipsizeW cuts txt to fit maxW pixels and ends it with "…", so a cut
// title shows that it is cut. A text that fits is returned as it is.
func (s *state) ellipsizeW(gtx layout.Context, txt string, size unit.Sp, maxW int) string {
	if maxW <= 0 || s.textW(gtx, txt, size) <= maxW {
		return txt
	}
	r := []rune(txt)
	lo, hi := 0, len(r) // the longest prefix that fits with the ellipsis
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if s.textW(gtx, strings.TrimRight(string(r[:mid]), " ")+"…", size) <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return strings.TrimRight(string(r[:lo]), " ") + "…"
}

// layoutEncyclopedia draws the encyclopedia as a bottom panel (it is not
// modal: the editor above keeps working, so a snippet can be compared with
// the code). It draws and handles input only while open.
func (s *state) layoutEncyclopedia(gtx layout.Context) layout.Dimensions {
	w := &s.enc
	win := image.Pt(gtx.Constraints.Max.X, encPanelHeight(gtx))
	if !w.open {
		return layout.Dimensions{}
	}
	defer clip.Rect{Max: win}.Push(gtx.Ops).Pop()
	defer w.ring.end(gtx)
	fill(gtx, image.Rectangle{Max: win}, tok().Chrome)
	if w.focus {
		w.focus = false
		gtx.Execute(key.FocusCmd{Tag: &w.search})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &w.search, Name: n})
	}
	fs = append(fs, w.ring.filters(&w.search)...)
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
		switch ke.Name {
		case key.NameEscape:
			s.closeEncyclopedia()
			return layout.Dimensions{Size: win}
		case key.NameUpArrow:
			w.selectShown(w.sel - 1)
		case key.NameDownArrow:
			w.selectShown(w.sel + 1)
		case key.NamePageUp:
			w.top -= max(w.page-1, 1)
		case key.NamePageDown:
			w.top += max(w.page-1, 1)
		}
	}
	for {
		ev, ok := w.search.Update(gtx)
		if !ok {
			break
		}
		if _, ch := ev.(widget.ChangeEvent); ch {
			w.refilter()
			if len(w.shown) > 0 && strings.TrimSpace(w.search.Text()) != "" {
				w.selectShown(0)
			}
		}
	}

	lang := s.encLang()
	titleSp, bodySp, smallSp := unit.Sp(14), unit.Sp(13), unit.Sp(12)
	pad, gap := gtx.Dp(8), gtx.Dp(6)
	rowH, btnH := gtx.Dp(22), gtx.Dp(26)
	boxW := win.X
	box := image.Rectangle{Max: win}
	_ = areaS(gtx, &w.box, box, pointer.Press, pointer.CursorDefault, panelSem(s.tr.T("enc_title"), s.tr.T("a11y_panel")))

	x0, y := box.Min.X+pad, box.Min.Y+pad
	s.drawDialogTitle(gtx, image.Pt(x0, y), s.tr.T("enc_title"), boxW/2)
	// Back and Close on the right of the title, Back first in reading order.
	type tb struct {
		h     *hit
		label string
		on    bool
		act   func()
	}
	tbs := []tb{
		{&w.bBack, s.tr.T("enc_back"), len(w.back) > 0, w.goBack},
		{&w.bClose, s.tr.T("enc_close"), true, s.closeEncyclopedia},
	}
	bx := box.Max.X - pad + gap
	// Close is an X like the other panels' close button.
	xw := gtx.Dp(26)
	bwOf := func(b tb) int {
		if b.h == &w.bClose {
			return xw
		}
		return s.textW(gtx, b.label, smallSp) + 2*gtx.Dp(10)
	}
	for _, b := range tbs {
		if b.on {
			bx -= bwOf(b) + gap
		}
	}
	for _, b := range tbs {
		if !b.on {
			continue
		}
		bw := bwOf(b)
		if b.h == &w.bClose {
			if s.ringBtn(gtx, &w.ring, b.h, image.Rect(bx, y-gtx.Dp(4), bx+bw, y-gtx.Dp(4)+btnH), btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: b.label}) {
				b.act()
			}
			bx += bw + gap
			continue
		}
		s.encButton(gtx, b.h, image.Rect(bx, y-gtx.Dp(4), bx+bw, y-gtx.Dp(4)+btnH), b.label, smallSp, false, b.act)
		bx += bw + gap
	}
	y += s.textH(gtx, titleSp) + gap

	// The list: search, tag, entries.
	listW := min(boxW*3/10, gtx.Dp(300))
	sr := image.Rect(x0, y, x0+listW-gap, y+btnH)
	w.ring.field(gtx, &w.search)
	s.barInput(gtx, &w.search, sr, s.tr.T("enc_search"), false)
	y2 := y + btnH + gap
	all := s.tr.T("enc_all")
	tagName := all
	if w.tag > 0 && w.tag < len(w.tags) {
		tagName = w.tags[w.tag]
	}
	tl := s.tr.T("enc_tag") + ": " + tagName
	s.encButton(gtx, &w.bTag, image.Rect(x0, y2, x0+listW-gap, y2+btnH), tl, smallSp, false, func() {
		w.tag = (w.tag + 1) % max(len(w.tags), 1)
		w.refilter()
		if len(w.shown) > 0 {
			w.selectShown(w.sel)
		}
	})
	y2 += btnH + gap
	lr := image.Rect(x0, y2, x0+listW-gap, box.Max.Y-pad)
	outline(gtx, lr, tok().Border)
	per := max(lr.Dy()/rowH, 1)
	for _, pe := range areaS(gtx, &w.listArea, lr, pointer.Scroll, pointer.CursorDefault, sem{}) {
		if pe.Kind == pointer.Scroll {
			w.listAcc += pe.Scroll.Y
			if d := int(w.listAcc) / rowH; d != 0 {
				w.listTop += d
				w.listAcc -= float32(d * rowH)
			}
		}
	}
	first := w.fitList(per)
	ry := lr.Min.Y
	for i := first; i < len(w.shown) && ry+rowH <= lr.Max.Y; i++ {
		e := w.shown[i]
		r := image.Rect(lr.Min.X+1, ry, lr.Max.X-1, ry+rowH)
		t := e.Title.In(lang)
		for _, pe := range rowS(gtx, w.list[i], r, pointer.Press, pointer.CursorPointer, sem{role: roleTab, label: t, selected: e.ID == w.cur}) {
			if pe.Kind == pointer.Press {
				w.selectShown(i)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if e.ID == w.cur {
			fill(gtx, r, tok().Selection)
		}
		tw := r.Dx() - gtx.Dp(8)
		s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(6), r.Min.Y+s.vcenter(gtx, bodySp, rowH)), s.ellipsizeW(gtx, t, bodySp, tw), bodySp, tok().Text, tw)
		ry += rowH
	}
	if f, ok := w.listBar.draw(gtx, lr, lr.Max.X-gtx.Dp(5), len(w.shown), per, first, rowH); ok {
		w.listTop = f
	}
	if len(w.shown) == 0 {
		s.drawText(gtx, image.Pt(lr.Min.X+gtx.Dp(6), lr.Min.Y+gtx.Dp(6)), s.tr.T("enc_none"), bodySp, tok().TextSecondary, lr.Dx())
	}

	// The entry.
	vr := image.Rect(x0+listW, y, box.Max.X-pad, box.Max.Y-pad)
	s.layoutEncEntry(gtx, vr, smallSp)
	return layout.Dimensions{Size: win}
}

// layoutEncEntry draws the entry shown into r.
func (s *state) layoutEncEntry(gtx layout.Context, r image.Rectangle, btnSp unit.Sp) {
	w := &s.enc
	h := &s.help
	h.measure(gtx, s.th)
	e := w.entry()
	fill(gtx, r, tok().Base)
	for _, pe := range areaS(gtx, &w.view, r, pointer.Scroll, pointer.CursorDefault, sem{}) {
		if pe.Kind == pointer.Scroll {
			switch {
			case pe.Scroll.Y > 0:
				w.top += 3
			case pe.Scroll.Y < 0:
				w.top -= 3
			}
		}
	}
	w.paneEmpty = len(w.shown) == 0
	if w.paneEmpty {
		// No result: the pane does not keep the last entry, which would read
		// as an answer to the query.
		s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(8), r.Min.Y+gtx.Dp(8)), s.tr.T("enc_none"), unit.Sp(13), tok().TextSecondary, r.Dx()-gtx.Dp(16))
		return
	}
	if e == nil {
		return
	}
	pad := gtx.Dp(8)
	inner := image.Rect(r.Min.X+pad, r.Min.Y+pad/2, r.Max.X-pad, r.Max.Y)
	rowH := gtx.Dp(proseLineDp)
	tw := inner.Dx() - gtx.Dp(6)
	key := w.cur + "|" + s.encLang() + "|" + strconv.Itoa(tw) + "|" + strconv.Itoa(rowH)
	if key != w.rowsFor {
		if !strings.HasPrefix(w.rowsFor, w.cur+"|") {
			w.imgs = nil // another entry: drop the images of the last one
		}
		w.rows = s.encLayoutRows(gtx, e, rowH, tw)
		w.rowsFor = key
	}
	w.page = max(inner.Dy()/max(rowH, 1), 1)
	w.top = min(max(w.top, 0), max(len(w.rows)-w.page, 0))

	defer clip.Rect(r).Push(gtx.Ops).Pop()
	nh := 0
	y := inner.Min.Y
	for i := w.top; i < len(w.rows) && y < inner.Max.Y; i++ {
		row := w.rows[i]
		switch row.kind {
		case encCode:
			fill(gtx, image.Rect(inner.Min.X, y, inner.Max.X, y+rowH), tok().Hover)
		case encShot:
			if row.off == 0 || i == w.top {
				if im := w.imgs[row.img]; im != nil {
					sc := encShotScale(im.size.X, inner.Dx(), gtx.Metric.PxPerDp)
					iy := y - row.off*rowH
					st := op.Offset(image.Pt(inner.Min.X, iy)).Push(gtx.Ops)
					tr := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
					im.op.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					tr.Pop()
					st.Pop()
				}
			}
		case encBar:
			s.encBar(gtx, image.Rect(inner.Min.X, y, inner.Max.X, y+rowH), row.step, row.file, btnSp, &nh)
		}
		for _, sg := range row.segs {
			c := tok().Text
			switch {
			case sg.link != "":
				c = tok().Accent
			case sg.code && row.kind != encCode:
				c = tok().Focus
			case row.kind == encHead:
				c = tok().Accent
			case row.kind == encCaption:
				c = tok().TextSecondary
			}
			x := inner.Min.X + sg.col
			sw := s.drawProseSeg(gtx, x, y, rowH, sg, row.bold || row.kind == encHead, row.kind == encCode || row.kind == encTable, c, inner.Max.X-x)
			if sg.link != "" {
				link := sg.link
				lr := image.Rect(x, y, x+sw, y+rowH)
				fill(gtx, image.Rect(lr.Min.X, lr.Max.Y-gtx.Dp(2), lr.Max.X, lr.Max.Y-gtx.Dp(1)), tok().Accent)
				for _, pe := range rowS(gtx, w.hit(nh), lr, pointer.Press, pointer.CursorPointer, btnSem(sg.text)) {
					if pe.Kind == pointer.Press {
						w.follow(link)
						gtx.Execute(op.InvalidateCmd{})
					}
				}
				nh++
			}
		}
		y += rowH
	}
	if f, ok := w.viewBar.draw(gtx, r, r.Max.X-gtx.Dp(3), len(w.rows), w.page, w.top, gtx.Dp(proseLineDp)); ok {
		w.top = f
	}
}

// encBar draws the action bar of a code block.
func (s *state) encBar(gtx layout.Context, r image.Rectangle, step, file string, sp unit.Sp, nh *int) {
	w := &s.enc
	if file == "" {
		file = encyclopedia.MainFile
	}
	label := s.tr.TF("enc_step_label", map[string]any{"Step": step, "File": file})
	s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(4), r.Min.Y+s.vcenter(gtx, sp, r.Dy())), label, sp, tok().TextSecondary, r.Dx()/3)
	bs := []struct {
		label string
		def   bool
		act   func()
	}{
		{s.tr.T("enc_insert"), true, func() { s.encInsert(step, file) }},
		{s.tr.T("enc_open"), false, func() { s.encOpenStep(step) }},
		{s.tr.T("enc_run"), false, func() { s.encRunStep(step) }},
	}
	x := r.Max.X + gtx.Dp(6)
	for _, b := range bs {
		x -= s.textW(gtx, b.label, sp) + 2*gtx.Dp(8) + gtx.Dp(6)
	}
	for _, b := range bs {
		bw := s.textW(gtx, b.label, sp) + 2*gtx.Dp(8)
		br := image.Rect(x, r.Min.Y+1, x+bw, r.Max.Y-1)
		s.encButton(gtx, w.hit(*nh), br, b.label, sp, b.def, b.act)
		*nh++
		x += bw + gtx.Dp(6)
	}
}

// encSection is the translated heading of a section of an entry.
func (s *state) encSection(name string) string {
	switch name {
	case "idea":
		return s.tr.T("enc_sec_idea")
	case "steps":
		return s.tr.T("enc_sec_steps")
	case "evolution":
		return s.tr.T("enc_sec_evolution")
	case "pitfalls":
		return s.tr.T("enc_sec_pitfalls")
	case "refs":
		return s.tr.T("enc_sec_refs")
	case "related":
		return s.tr.T("enc_sec_related")
	}
	return name
}

// encRelated adds the "In the encyclopedia" list to the help panel for
// the entries whose metadata names an address or a mnemonic, and arms the
// panel's Encyclopedia button with the query. Only the headers of the
// entries are read; the encyclopedia itself is not loaded.
func (s *state) encRelated(hs []encyclopedia.Header, query string) {
	if len(hs) == 0 {
		return
	}
	lang := s.encLang()
	var b strings.Builder
	b.WriteString("\n\n**" + s.tr.T("help_in_encyclopedia") + "**\n")
	for i, h := range hs {
		if i == 8 {
			break
		}
		b.WriteString("- " + h.Title.In(lang) + "\n")
	}
	s.help.md += strings.TrimRight(b.String(), "\n")
	s.help.lines = nil
	s.help.encQuery = query
}
