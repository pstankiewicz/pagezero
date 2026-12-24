package ui

import (
	"errors"
	"image"
	"image/color"
	"io/fs"
	"os"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/debugger"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/ide"
	"pagezero/internal/tutorial"
	"pagezero/internal/ui/icons"
)

// The tutorials: a side panel to the right of the editor with the steps of
// a tutorial (package tutorial) and their goals, which are checked by
// themselves. A tutorial starts a scratch project in a new or empty folder
// (a temporary one by default, or one the user names) and opens it; it never
// writes into an existing project. While no step waits for a value of the
// running machine there are no timers.

// tutWidthDp is the width of the panel.
const tutWidthDp = 360

// memPollEvery is how often a step that waits for a value of the running
// machine reads it.
const memPollEvery = 600 * time.Millisecond

type tutUI struct {
	rowCache map[tutRowKey][]encRow // laid out texts (tutRows)
	visible  bool
	list     []tutorial.Info
	run      *tutorial.Run
	dir      string
	top      int

	// Counters the goals look at; they only grow.
	builds, runs, debugs, bpHits uint64
	steps, exports               uint64
	testPasses, testFails        uint64
	profiles, timelines          uint64
	lastKind                     ide.Kind
	dbgWas                       bool
	stopSeq                      uint64
	textDoc                      *document.Document
	textVer                      uint64

	// The last value read from the machine, by a worker.
	memMu    sync.Mutex
	memAddr  int
	memVal   int
	memOK    bool
	memTimer bool

	// The last project file a goal read from the disk, kept while its size
	// and time stay the same.
	fileRel  string
	fileData []byte
	fileSize int64
	fileTime time.Time

	rows             []hit
	pickRows         []hit // the "Choose folder..." link of each row
	btnBack, btnNext hit
	btnIns, btnList  hit
	scrollAr         hit
	stepBar          scrollBar
	chooser          listScroll // pixel offset of the chooser list
	chFocus          int        // stop the chooser last scrolled to, 1-based
	btnClose         hit
	msgAfter         string

	// ring makes the rows, the "Choose folder..." links, the buttons and the
	// close button stops of the keyboard. focusReq asks the next frame to put
	// the keyboard on the first one (an explicit open).
	ring     dlgRing
	focusReq bool
	// kbd is set by the first key the panel takes after it opened; until
	// then the chooser rows hold the keyboard without drawing a focus frame.
	kbd bool
}

// openTutorials shows the panel: the running tutorial, or the list. It is
// called by the menu and the palette, so the keyboard moves into the panel.
func (s *state) openTutorials() {
	t := &s.tut
	t.visible = true
	t.focusReq = true
	t.kbd = false
	if t.run == nil {
		t.list = tutorial.List(s.tr.Language().String())
		if len(t.rows) < len(t.list) {
			t.rows = make([]hit, len(t.list))
			t.pickRows = make([]hit, len(t.list))
		}
	}
	t.top = 0
	t.chooser.top = 0
	t.chFocus = 0
}

// chooseTutorial starts a tutorial. The scratch project goes into the one
// folder Tutorials/<id> of the default projects folder (see
// defaultProjectsDir) with no question; when that folder holds an earlier run
// the user chooses to start over (the folder is emptied) or to cancel. Without a home folder it asks: in the native folder dialog when
// there is one, else (tests, platforms without a dialog) in the text strip
// with a temporary folder as the default.
func (s *state) chooseTutorial(info tutorial.Info) {
	if def := defaultProjectsDir(); def != "" {
		s.beginTutorialDefault(info.ID, tutorialHome(def, info.ID))
		return
	}
	s.chooseTutorialFolder(info)
}

// tutorialHome is the reusable folder of a tutorial under the default
// projects folder.
func tutorialHome(def, id string) string {
	return filepath.Join(def, "Tutorials", id)
}

// beginTutorialDefault starts a tutorial in its reusable folder dir. A folder
// left by an earlier run is not touched without a question: "Start over"
// removes it (it is only ever a tutorial's scratch folder) and starts again.
func (s *state) beginTutorialDefault(id, dir string) {
	if dirFree(dir) {
		s.beginTutorial(id, dir)
		return
	}
	s.showModal(s.tr.T("tut_again_title"), s.tr.TF("tut_again", map[string]any{"Dir": dir}),
		modalBtn{label: s.tr.T("tut_again_btn"), danger: true, act: func() {
			if err := os.RemoveAll(dir); err != nil {
				s.status = s.tr.TF("tut_error", map[string]any{"Err": s.osErrText(err)})
				return
			}
			s.beginTutorial(id, dir)
		}},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true, def: true})
}

// chooseTutorialFolder starts a tutorial in a folder the user picks (the
// "Choose folder..." link of the list), instead of the default one.
func (s *state) chooseTutorialFolder(info tutorial.Info) {
	if s.dlg.chooseFolder != nil {
		s.ask1(s.dlg.chooseFolder, func(p string) {
			s.beginTutorial(info.ID, tutorialTarget(strings.TrimSpace(p), info.ID))
		})
		return
	}
	def := tutorialTarget(os.TempDir(), info.ID)
	s.ask(s.tr.T("tut_where"), def, nil, func(p string) {
		s.closeAsk()
		s.beginTutorial(info.ID, strings.TrimSpace(p))
	})
}

// tutorialTarget is the folder a tutorial works in when the user picked
// dir: dir itself when it does not exist or is empty, else a new subfolder
// pagezero-tutorial-<id> (with -2, -3, ... when taken). Nothing is created.
// An empty dir stays empty, so beginTutorial refuses it.
func tutorialTarget(dir, id string) string {
	if dir == "" || dirFree(dir) {
		return dir
	}
	return tutorialSub(dir, id)
}

// tutorialSub is the first free subfolder pagezero-tutorial-<id> (with -2,
// -3, ... when taken) of dir, which need not exist.
func tutorialSub(dir, id string) string {
	sub := filepath.Join(dir, "pagezero-tutorial-"+id)
	for i := 2; i < 50 && !dirFree(sub); i++ {
		sub = filepath.Join(dir, "pagezero-tutorial-"+id+"-"+strconv.Itoa(i))
	}
	return sub
}

// dirFree reports whether a folder does not exist or is empty.
func dirFree(dir string) bool {
	ents, err := os.ReadDir(dir)
	return errors.Is(err, fs.ErrNotExist) || err == nil && len(ents) == 0
}

// beginTutorial makes the scratch project of a tutorial in dir (which must
// not exist yet or be empty), opens it and starts the first step.
func (s *state) beginTutorial(id, dir string) {
	tu, err := tutorial.Load(id, s.tr.Language().String())
	if err != nil {
		s.status = s.tr.TF("tut_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil || dir == "" {
		s.status = s.tr.T("tut_dir_busy")
		return
	}
	if !dirFree(abs) {
		s.status = s.tr.TF("tut_dir_busy_at", map[string]any{"Dir": abs})
		return
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		s.status = s.tr.TF("tut_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	for _, f := range tu.Files("tutorial-" + id) {
		p := filepath.Join(abs, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
			var fh *os.File
			if fh, err = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
				_, err = fh.WriteString(f.Data)
				if cerr := fh.Close(); err == nil {
					err = cerr
				}
			}
		}
		if err != nil {
			s.status = s.tr.TF("tut_error", map[string]any{"Err": s.osErrText(err)})
			return
		}
	}
	t := &s.tut
	t.run = tutorial.Start(tu, s.tutFacts())
	t.dir, t.visible, t.top = abs, true, 0
	t.memOK = false
	t.fileRel, t.fileData = "", nil
	s.openFolderPath(abs)
	s.focus = true // the first step is typed in the editor
	s.status = s.tr.TF("tut_started", map[string]any{"Dir": abs})
}

// tutFacts is what the goals look at now.
func (s *state) tutFacts() tutorial.Facts {
	t := &s.tut
	f := tutorial.Facts{Builds: t.builds, Runs: t.runs, Debugs: t.debugs, BPHits: t.bpHits,
		Steps: t.steps, Exports: t.exports, Breakpoints: s.ctl.Breakpoints.Len(), Panel: s.tutPanel(),
		TestPasses: t.testPasses, TestFails: t.testFails, Profiles: t.profiles, Timelines: t.timelines}
	f.Views = s.tutViews()
	f.HelpCell, f.HelpCellOK = s.help.cellAddr()
	if s.doc != nil && s.doc.Buf.Len() <= tutorial.MaxBuffer {
		f.Text = string(s.doc.Buf.Bytes())
	}
	f.File = s.tutFile
	f.MemActive = s.ctl.SessionRunning()
	f.Mem = func(addr int) (int, bool) {
		t.memMu.Lock()
		defer t.memMu.Unlock()
		return t.memVal, t.memOK && t.memAddr == addr
	}
	return f
}

// tutPoll follows the events of the window the goals count and checks the
// goal of the current step. It runs every frame; with no tutorial it is one
// comparison.
func (s *state) tutPoll(st ide.Status) {
	t := &s.tut
	if st.Kind != t.lastKind {
		t.lastKind = st.Kind
		switch st.Kind {
		case ide.KindBuilt:
			t.builds++
		case ide.KindRunning:
			t.runs++
		}
	}
	if a := s.dbgStatus.Active; a != t.dbgWas {
		t.dbgWas = a
		if a {
			t.debugs++
		}
	}
	if stop := s.dbgStatus.Stop; stop != nil && stop.Seq != t.stopSeq {
		t.stopSeq = stop.Seq
		switch stop.Reason {
		case debugger.ReasonBreakpoint:
			t.bpHits++
		case debugger.ReasonStep:
			t.steps++
		}
	}
	r := t.run
	if r == nil || r.Done() {
		return
	}
	// A text goal is looked at again only when the text changed. A goal on
	// a named file is looked at each time: the file may be another tab.
	if g := r.Cur().Goal; g.Kind == tutorial.GoalText && g.File == "" && s.doc != nil && t.textDoc == s.doc && t.textVer == s.doc.Buf.Version() {
		return
	}
	if s.doc != nil {
		t.textDoc, t.textVer = s.doc, s.doc.Buf.Version()
	}
	if r.Update(s.tutFacts()) {
		t.top = 0
		if r.Done() {
			s.status = s.tr.T("tut_finished")
		}
	}
	s.tutMemPoll()
}

// tutMemPoll reads the byte a step waits for from the running machine, on a
// timer that lives only while such a step is current.
func (s *state) tutMemPoll() {
	t := &s.tut
	r := t.run
	if r == nil || !r.Wants() || !s.ctl.SessionRunning() {
		return
	}
	t.memMu.Lock()
	busy := t.memTimer
	t.memTimer = true
	t.memMu.Unlock()
	if busy {
		return
	}
	addr := r.Cur().Goal.Addr
	ctl, wake := s.ctl, s.wake
	time.AfterFunc(memPollEvery, func() {
		defer func() { _ = recover() }()
		v, err := ctl.ReadMemory(uint16(addr))
		t.memMu.Lock()
		t.memTimer = false
		t.memAddr, t.memVal, t.memOK = addr, int(v), err == nil
		t.memMu.Unlock()
		if wake != nil {
			wake()
		}
	})
}

// tutInsertSolution puts the solution of the current step in the editor: it
// replaces the program below the start of the file, or goes at its end.
func (s *state) tutInsertSolution() {
	r := s.tut.run
	if r == nil || r.Done() || r.Cur().Solution == "" || s.doc == nil {
		return
	}
	st := r.Cur()
	main := r.T.MainPath()
	t := s.fgroup().cur()
	if t == nil || t.od == nil || s.relPath(t.od) != main {
		// The solutions go into the main file, whatever tab is shown.
		if p := s.ws.Project; p != nil {
			if abs, err := p.Resolve(main); err == nil {
				if _, err := os.Stat(abs); err == nil && s.openFileLine(main, 1, 0) {
					t = s.fgroup().cur()
				}
			}
		}
	}
	if t == nil || t.od == nil {
		return
	}
	ed, buf := t.ed, t.od.doc.Buf
	head := r.T.Files("x")[1].Data
	text := string(buf.Bytes())
	end := buf.Len()
	switch {
	case st.Replace && strings.HasPrefix(text, head):
		ed.SetCarets([]buffer.Sel{{Anchor: len(head), Head: end}})
	default:
		ed.SetCaret(end)
		if end > 0 && !strings.HasSuffix(text, "\n") {
			ed.InsertText("\n")
		}
	}
	ed.InsertText(strings.TrimRight(st.Solution, "\n") + "\n")
	s.focus = true
}

// tutKeys replaces every {key:<command id>} in a tutorial text with the key
// of that command in the active keymap on this OS, formatted as in the menus.
// A command without a key shows its menu title; an unknown id stays as it is.
func (s *state) tutKeys(text string) string {
	return expandKeys(text, func(id string) (string, bool) {
		c := ide.Canonical(ide.Command(id))
		if k := s.shortcut(c); k != "" {
			return k, true
		}
		if t := s.cmdTitle(c); t != "" {
			return t, true
		}
		return "", false
	})
}

// expandKeys is the linear scanner behind tutKeys.
func expandKeys(text string, lookup func(id string) (string, bool)) string {
	const open = "{key:"
	var b strings.Builder
	for {
		i := strings.Index(text, open)
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], '}')
		if j < 0 || j > len(open)+64 || strings.ContainsAny(text[i+len(open):i+j], "{ \n") {
			b.WriteString(text[:i+len(open)])
			text = text[i+len(open):]
			continue
		}
		b.WriteString(text[:i])
		if k, ok := lookup(text[i+len(open) : i+j]); ok {
			b.WriteString(k)
		} else {
			b.WriteString(text[i : i+j+1])
		}
		text = text[i+j+1:]
	}
	b.WriteString(text)
	return b.String()
}

// tutText turns the text of a step into the markdown subset: paragraphs of
// code (lines that start with a line number, have a run of spaces or are
// indented) are indented so they are kept as they are.
func tutText(text string) string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n\n") {
		lines := strings.Split(para, "\n")
		code := true
		for _, l := range lines {
			if !isCodeLine(l) {
				code = false
				break
			}
		}
		if code {
			for i, l := range lines {
				lines[i] = "    " + l
			}
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return strings.Join(out, "\n\n")
}

func isCodeLine(l string) bool {
	if strings.HasPrefix(l, " ") || strings.Contains(l, "  ") {
		return true
	}
	i := 0
	for i < len(l) && l[i] >= '0' && l[i] <= '9' {
		i++
	}
	return i > 0 && i < len(l) && l[i] == ' ' || strings.HasPrefix(l, "loop ") || strings.HasPrefix(l, "start ")
}

// ---- drawing ----

// tutHeadH is the height of the head of the panel.
func (s *state) tutHeadH(gtx layout.Context) int {
	s.help.measure(gtx, s.th)
	return s.help.rowH + gtx.Dp(4)
}

// tutInput takes the keys of the panel: Tab and Shift+Tab (and the up and
// down arrows) walk the stops, Enter and Space press the focused one, Page
// Up and Page Down scroll the text of a step and Escape closes the panel and
// gives the keyboard back to the editor.
func (s *state) tutInput(gtx layout.Context) {
	t := &s.tut
	for {
		ev, ok := gtx.Event(t.ring.filters()...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		t.kbd = true
		switch ke.Name {
		case key.NameUpArrow:
			ke = key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Press}
		case key.NameDownArrow:
			ke = key.Event{Name: key.NameTab, State: key.Press}
		}
		if t.ring.handle(gtx, ke) {
			continue
		}
		switch ke.Name {
		case key.NamePageUp:
			t.top -= 5
		case key.NamePageDown:
			t.top += 5
		case key.NameEscape:
			t.visible = false
			s.focus = true
		}
	}
}

// layoutTutorial draws the panel in the rectangle of gtx. The close button is
// drawn last, so it is the last stop of the keyboard ring.
func (s *state) layoutTutorial(gtx layout.Context) layout.Dimensions {
	t := &s.tut
	s.tutInput(gtx)
	if t.focusReq {
		t.focusReq = false
		t.ring.reset()
		t.ring.moved = true
	}
	d := s.tutBody(gtx)
	size := d.Size
	headH := s.tutHeadH(gtx)
	cl := image.Rect(size.X-gtx.Dp(28), 0, size.X, headH)
	side := min(headH, gtx.Dp(22))
	r := image.Rect(cl.Max.X-side-gtx.Dp(3), (headH-side)/2, cl.Max.X-gtx.Dp(3), (headH-side)/2+side)
	if s.ringBtn(gtx, &t.ring, &t.btnClose, r, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close")}) {
		t.visible = false
		s.focus = true
	}
	t.ring.end(gtx)
	return d
}

// tutBody draws the panel except for its close button.
func (s *state) tutBody(gtx layout.Context) layout.Dimensions {
	t := &s.tut
	size := gtx.Constraints.Max
	s.help.measure(gtx, s.th)
	cw, rowH := s.help.cw, s.help.rowH
	pad := gtx.Dp(8)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, tok().Base, clip.Rect{Max: size}.Op())
	fill(gtx, image.Rect(0, 0, 1, size.Y), tok().Border)

	// Prose in the UI's font; code (indented paragraphs, `spans`) in
	// monospace.
	lineH := gtx.Dp(proseLineDp)
	text := func(x, y int, txt string, bold bool, c color.NRGBA) {
		s.drawProseSeg(gtx, x, y, rowH, encSeg{text: txt}, bold, false, c, size.X-x-pad)
	}
	tw := size.X - 2*pad - gtx.Dp(4)
	rowsOf := func(md string, w, n int) []encRow { return s.tutRows(gtx, md, w, n) }
	headH := rowH + gtx.Dp(4)
	fill(gtx, image.Rect(0, 0, size.X, headH), tok().Chrome)
	text(pad, 0, s.tr.T("tut_title"), true, tok().Text)

	y := headH + pad
	if t.run == nil {
		text(pad, y, s.tr.T("tut_choose"), true, tok().Text)
		y += rowH + pad
		// The list scrolls between the heading and the footer line; the
		// offset is in pixels because the rows differ in height.
		// The footer note wraps instead of being cut by the panel edge.
		foot := rowsOf(s.tr.T("tut_safe"), tw, 3)
		footTop := size.Y - len(foot)*lineH - pad/2
		lr := image.Rect(0, y, size.X, max(footTop-pad/2, y))
		allLines := make([][]encRow, len(t.list))
		hs := make([]int, len(t.list))
		total := 0
		for i, in := range t.list {
			allLines[i] = rowsOf(in.Summary, tw, 6)
			hs[i] = rowH + lineH*(len(allLines[i])+1) + pad
			total += hs[i]
		}
		t.chooser.wheel(gtx, lr, 1)
		t.chooser.top = min(max(t.chooser.top, 0), max(total-lr.Dy(), 0))
		listClip := clip.Rect(lr).Push(gtx.Ops)
		rowY := lr.Min.Y - t.chooser.top
		focused := -1
		for i, in := range t.list {
			lines := allLines[i]
			h := hs[i] - pad
			y := rowY
			rowY += hs[i]
			r := image.Rect(0, y, size.X, y+h+pad/2)
			for _, ev := range rowS(gtx, &t.rows[i], r, pointer.Press, pointer.CursorPointer, btnSem(in.Title)) {
				if ev.Kind == pointer.Press && ev.Buttons == pointer.ButtonPrimary {
					s.chooseTutorial(in)
				}
			}
			rowFocus, rowPress := t.ring.button(gtx)
			if rowPress {
				s.chooseTutorial(in)
			}
			if rowFocus {
				focused = i
				if t.kbd {
					kit.FocusRing(gtx.Ops, gtx, r.Inset(gtx.Dp(3)), gtx.Dp(4))
				}
			}
			// Bold is wider than the regular face ellipsizeW measures, so
			// leave some slack; the full title is on the row's summary.
			text(pad, y, s.ellipsizeW(gtx, in.Title, shellTextSp, tw-tw/10), true, tok().Accent)
			// A cue under the first tutorial, which suits a first start.
			cue := s.tr.TF("tut_minutes", map[string]any{"Min": in.Minutes})
			if i == 0 {
				cue = s.tr.TF("tut_start_here", map[string]any{"Min": in.Minutes})
			}
			s.drawProseSeg(gtx, pad, y+rowH, lineH, encSeg{text: cue}, false, false, tok().Accent, tw)
			// A small link at the right of the cue line (the title above
			// may be long): pick another folder.
			pl := s.tr.T("tut_pick_folder")
			pw := s.textW(gtx, pl, proseSp) + gtx.Dp(2)
			pr := image.Rect(size.X-pad-pw-gtx.Dp(4), y+rowH, size.X-pad+gtx.Dp(4), y+rowH+lineH)
			for _, ev := range rowS(gtx, &t.pickRows[i], pr, pointer.Press, pointer.CursorPointer, btnSem(pl)) {
				if ev.Kind == pointer.Press && ev.Buttons == pointer.ButtonPrimary {
					s.chooseTutorialFolder(in)
				}
			}
			pickFocus, pickPress := t.ring.button(gtx)
			if pickPress {
				s.chooseTutorialFolder(in)
			}
			if pickFocus {
				focused = i
				if t.kbd {
					kit.FocusRing(gtx.Ops, gtx, pr, gtx.Dp(3))
				}
			}
			s.drawProseSeg(gtx, size.X-pad-pw, y+rowH, lineH, encSeg{text: pl}, false, false, tok().TextSecondary, pw+gtx.Dp(4))
			for k, l := range lines {
				s.drawProseRow(gtx, pad, y+rowH+(k+1)*lineH, tw, lineH, l, tok().Text)
			}
		}
		listClip.Pop()
		// Tab brings the focused row into view (from the next frame).
		if focused >= 0 && t.chFocus != 1+focused {
			top := 0
			for i := 0; i < focused; i++ {
				top += hs[i]
			}
			if top < t.chooser.top {
				t.chooser.top = top
				gtx.Execute(op.InvalidateCmd{})
			} else if bot := top + hs[focused]; bot > t.chooser.top+lr.Dy() {
				t.chooser.top = bot - lr.Dy()
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if focused >= 0 {
			t.chFocus = 1 + focused
		}
		t.chooser.drawBar(gtx, lr, total, lr.Dy(), t.chooser.top, 1)
		for k, l := range foot {
			s.drawProseRow(gtx, pad, footTop+k*lineH, tw, lineH, l, tok().TextSecondary)
		}
		return layout.Dimensions{Size: size}
	}

	r := t.run
	f := s.tutFacts()
	if r.Done() {
		text(pad, y, s.tr.T("tut_done_title"), true, tok().Accent)
		for k, l := range rowsOf(s.tr.T("tut_done"), tw, 12) {
			s.drawProseRow(gtx, pad, y+2*rowH+k*lineH, tw, lineH, l, tok().Text)
		}
		s.tutButtons(gtx, size, cw, rowH, pad, r, f)
		return layout.Dimensions{Size: size}
	}
	st := r.Cur()
	if st.Chapter != "" {
		text(pad, y, st.Chapter, true, tok().Accent)
		y += rowH
	}
	text(pad, y, s.tr.TF("tut_step", map[string]any{"N": r.Step + 1, "Max": len(r.T.Steps)})+"  "+s.tutKeys(st.Title), true, tok().Text)
	y += rowH + pad/2

	// Buttons first: they decide the room for the text.
	btnRows := s.tutButtonRows(gtx, size, pad, r)
	btnTop := size.Y - rowH*2 - pad - (btnRows-1)*(rowH+gtx.Dp(4))
	// The goal's lines start right of its check box.
	goalX := pad + gtx.Dp(kit.CheckSize) + gtx.Dp(8)
	met := r.Met(f)
	gc := tok().TextSecondary
	if met {
		gc = tok().Accent
	}
	goalText := s.tutKeys(st.Goal.Text)
	if st.Goal.Line {
		goalText = strings.TrimRight(goalText, " ")
		if !strings.HasSuffix(goalText, ".") && !strings.HasSuffix(goalText, "!") && !strings.HasSuffix(goalText, "?") {
			goalText += "." // the sentence ends before the Enter advice
		}
		goalText += " " + s.tr.T("tut_enter")
	}
	if st.Goal.Kind == tutorial.GoalMem && !f.MemActive {
		goalText += "\n\n" + s.tr.T("tut_mem_wait")
	}
	goalLines := rowsOf(goalText, size.X-goalX-pad, 6)
	goalTop := btnTop - len(goalLines)*lineH - rowH
	lines := rowsOf(tutText(s.tutKeys(st.Text)), tw, 200)
	room := max((goalTop-y)/lineH, 1)
	t.top = min(max(t.top, 0), max(len(lines)-room, 0))
	for _, ev := range area(gtx, &t.scrollAr, image.Rect(0, y, size.X, goalTop), pointer.Scroll, pointer.CursorDefault) {
		if ev.Kind == pointer.Scroll {
			switch {
			case ev.Scroll.Y > 0:
				t.top += 3
			case ev.Scroll.Y < 0:
				t.top -= 3
			}
		}
	}
	for i := 0; i < room && t.top+i < len(lines); i++ {
		s.drawProseRow(gtx, pad, y+i*lineH, tw, lineH, lines[t.top+i], tok().Text)
	}
	if f, ok := t.stepBar.draw(gtx, image.Rect(size.X-gtx.Dp(3), y, size.X, goalTop), size.X-gtx.Dp(3), len(lines), room, t.top, lineH); ok {
		t.top = f
	}
	side := gtx.Dp(kit.CheckSize)
	by := goalTop + rowH/2 + (lineH-side)/2
	kit.PaintCheck(gtx.Ops, gtx, image.Rect(pad, by, pad+side, by+side), kit.CheckLook{Checked: met})
	for i, l := range goalLines {
		s.drawProseRow(gtx, goalX, goalTop+rowH/2+i*lineH, size.X-goalX-pad, lineH, l, gc)
	}
	s.tutButtons(gtx, size, cw, rowH, pad, r, f)
	return layout.Dimensions{Size: size}
}

// tutButtons draws the row of buttons at the bottom of the panel.
func (s *state) tutButtons(gtx layout.Context, size image.Point, cw, rowH, pad int, r *tutorial.Run, f tutorial.Facts) {
	t := &s.tut
	step := rowH + gtx.Dp(4)
	y := size.Y - rowH - pad - (s.tutButtonRows(gtx, size, pad, r)-1)*step
	x := pad
	btn := func(tag *hit, label string, primary bool, act func()) {
		w := s.btnW(gtx, btnSpec{label: label})
		if x > pad && x+w > size.X-pad { // wrap to the next row
			x, y = pad, y+step
		}
		rect := image.Rect(x, y, x+w, y+rowH+gtx.Dp(2))
		s.ringDialogBtn(gtx, &t.ring, tag, rect, label, shellTextSp, primary, act)
		x += w + pad/2
	}
	if r.Step > 0 {
		btn(&t.btnBack, s.tr.T("tut_back"), false, func() { r.Back(s.tutFacts()); t.top = 0 })
	}
	if !r.Done() {
		btn(&t.btnNext, s.tr.T("tut_next"), true, func() { r.Next(s.tutFacts()); t.top = 0 })
		// Next above may have finished the tutorial: Cur is nil then.
		if cur := r.Cur(); cur != nil && cur.Solution != "" {
			btn(&t.btnIns, s.tr.T("tut_insert"), false, s.tutInsertSolution)
		}
	}
	btn(&t.btnList, s.tr.T("tut_list"), false, func() {
		t.run = nil
		s.openTutorials()
	})
}

// tutButtonRows says over how many rows the buttons of the current step wrap.
func (s *state) tutButtonRows(gtx layout.Context, size image.Point, pad int, r *tutorial.Run) int {
	var labels []string
	if r.Step > 0 {
		labels = append(labels, s.tr.T("tut_back"))
	}
	if !r.Done() {
		labels = append(labels, s.tr.T("tut_next"))
		if cur := r.Cur(); cur != nil && cur.Solution != "" {
			labels = append(labels, s.tr.T("tut_insert"))
		}
	}
	labels = append(labels, s.tr.T("tut_list"))
	rows, x := 1, pad
	for _, l := range labels {
		w := s.btnW(gtx, btnSpec{label: l})
		if x > pad && x+w > size.X-pad {
			rows++
			x = pad
		}
		x += w + pad/2
	}
	return rows
}

// tutViews names the views that are shown, for the goals that wait for the
// user to open one.
func (s *state) tutViews() []string {
	var v []string
	if s.prev.visible {
		v = append(v, tutorial.ViewPreview)
	}
	if s.mm.visible {
		v = append(v, tutorial.ViewMemMap)
	}
	if s.help.visible {
		v = append(v, tutorial.ViewHelp)
	}
	if t := s.fgroup().cur(); t != nil {
		switch {
		case t.dt != nil:
			v = append(v, tutorial.ViewDisk)
		case t.od != nil && t.od.prg != nil:
			v = append(v, tutorial.ViewPRG)
		}
	}
	return v
}

// tutPanel names the panel of the debug dock that is shown, for the goals
// that wait for the user to open one; "" when there is no dock.
func (s *state) tutPanel() string {
	d := s.dbg
	if d == nil || d.hidden || d.retained {
		return ""
	}
	switch d.tab {
	case tabRegs:
		return "regs"
	case tabStack:
		return "stack"
	case tabDisasm:
		return "disasm"
	case tabMemory:
		return "memory"
	case tabIO:
		return "io"
	case tabScreen:
		return "screen"
	case tabPoints:
		return "points"
	case tabSID:
		return "sid"
	case tabVars:
		return "vars"
	case tabHistory:
		return "history"
	case tabProfile:
		return "profile"
	case tabTimeline:
		return "timeline"
	case tabSnapshots:
		return "snapshots"
	case tabWatch:
		return "watch"
	case tabLocals:
		return "locals"
	case tabVariables:
		return "variables"
	case tabHeat:
		return "heat"
	case tabGfx:
		return "gfx"
	case tabCoverage:
		return "coverage"
	case tabVIC:
		return "vic"
	}
	return ""
}

// tutFile gives a goal the content of a project file by its path with
// slashes: the text of the tab that shows it (also unsaved), else the file
// on the disk (a drawn sprite is written by the graphics editor). The last
// disk read is kept while the file does not change, so a goal that waits
// for a file costs one stat a frame.
func (s *state) tutFile(rel string) ([]byte, bool) {
	p := s.ws.Project
	if p == nil || !tutorial.SafePath(rel) {
		return nil, false
	}
	for _, od := range s.docs {
		if s.relPath(od) == rel {
			if od.doc.Buf.Len() > tutorial.MaxBuffer {
				return nil, false
			}
			return od.doc.Buf.Bytes(), true
		}
	}
	abs, err := p.Resolve(rel)
	if err != nil {
		return nil, false
	}
	st, err := os.Stat(abs)
	if err != nil || !st.Mode().IsRegular() || st.Size() > tutorial.MaxBuffer {
		return nil, false
	}
	t := &s.tut
	if t.fileRel == rel && t.fileSize == st.Size() && t.fileTime.Equal(st.ModTime()) {
		return t.fileData, true
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, false
	}
	t.fileRel, t.fileData, t.fileSize, t.fileTime = rel, data, st.Size(), st.ModTime()
	return data, true
}

// tutRows lays out a text of the tutorial panel w pixels wide, from a
// cache: the panel draws the same texts every frame.
func (s *state) tutRows(gtx layout.Context, md string, w, n int) []encRow {
	t := &s.tut
	k := tutRowKey{md: md, w: w, n: n, px: gtx.Metric.PxPerSp}
	if r, ok := t.rowCache[k]; ok {
		return r
	}
	if t.rowCache == nil || len(t.rowCache) > 64 {
		t.rowCache = map[tutRowKey][]encRow{}
	}
	r := s.mdRows(gtx, md, w, n)
	t.rowCache[k] = r
	return r
}

// tutRowKey is what the rows of a tutorial text depend on.
type tutRowKey struct {
	md   string
	w, n int
	px   float32
}
