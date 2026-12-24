package ui

import (
	"image"
	"pagezero/internal/ui/kit"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/search"
	"pagezero/internal/ui/icons"
)

// The find bar: a strip under the editors (above the panels) with the pattern,
// the options (match case, whole word, regular expression, in selection), the
// match count and the buttons. With a replace row it also replaces. In "files"
// mode the same strip searches the project folder and lists the results (see
// findfiles.go). Nothing here runs while the bar is closed.

const (
	findRowDp  = 28
	findTextSp = unit.Sp(13)
	findBtnSp  = shellTextSp
)

// findBar is the state of the strip. The zero value is a closed bar.
type findBar struct {
	open  bool
	repl  bool // the replace row is shown
	files bool // find in files
	inSel bool

	find, rep widget.Editor
	glob      widget.Editor // the file name filter of find in files
	preserve  bool          // replacements keep the case of what they replace
	inited    bool
	opts      search.Options
	focusFind bool
	focusRep  bool
	hits      [16]*btnState

	m        *search.Matcher
	tpl      *search.Template
	tabClose int    // the ring stop of the close action under the result tabs (-1: none)
	errMsg   string // why the pattern or the replacement cannot be used
	text     string // the pattern the matcher was made for
	rtext    string // the replacement the template was made for
	origin   int    // where the incremental search starts
	ed       *view.Editor
	note     string // "search wrapped", "3 replaced"

	// hist is the place in the history the Up and Down keys are at (-1: not
	// browsing), draft what was typed before browsing and histSet the text
	// the last step put in the field.
	hist    int
	draft   string
	histSet string

	globBad bool // the file filter cannot be used
	cnt     findCount
	ff      filesState
	list    hit     // the keyboard focus tag of the results list
	ring    dlgRing // Tab walks the fields, the options and the buttons in reading order
}

// findCount is the count of matches, computed off the UI goroutine.
type findCount struct {
	job     int
	ed      *view.Editor
	m       *search.Matcher
	ver     uint64
	lo, hi  int
	scope   bool
	pending bool
	ok      bool
	list    search.MatchList
	ch      chan countResult
}

type countResult struct {
	job  int
	list search.MatchList
}

func (b *findBar) init() {
	if b.inited {
		return
	}
	b.inited = true
	b.hist = -1
	b.find.SingleLine, b.find.Submit = true, true
	b.rep.SingleLine, b.rep.Submit = true, true
	b.glob.SingleLine, b.glob.Submit = true, true
	for i := range b.hits {
		b.hits[i] = new(btnState)
	}
	b.cnt.ch = make(chan countResult, 4)
}

// findEditor is the view find works on: the shown code tab of the focused group.
func (s *state) findEditor() *view.Editor {
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		return t.ed
	}
	return nil
}

// closePopups closes what is open on top of the editor without being modal: the
// palette, menus, the completion list and the hover. A find command pressed
// while one of them is open works at once.
func (s *state) closePopups() (hadPalette bool) {
	s.closeMenus()
	hadPalette, s.pal.open = s.pal.open, false
	if ed := s.findEditor(); ed != nil {
		ed.CloseCompletion()
		ed.HideHover()
	}
	return hadPalette
}

// isFindCommand tells the commands that work from the find bar, the results
// list and the palette alike.
func isFindCommand(c ide.Command) bool {
	switch c {
	case ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev,
		ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles:
		return true
	}
	return false
}

// openFind shows the bar; replace adds the replace row, files searches the
// project. It starts from the selection or the word under the caret.
func (s *state) openFind(replace, files bool) {
	b := &s.fb
	b.init()
	ed := s.findEditor()
	if ed == nil && !files {
		return
	}
	s.closePopups()
	if files && s.exp.rootPath() == "" {
		s.status = s.tr.T("findfiles_no_root")
		return
	}
	s.closeMenus()
	if b.open && b.files != files {
		s.clearFindEditor()
	}
	b.open, b.repl, b.files = true, replace, files
	if files {
		s.revealResult(resFind)
	}
	b.ring.reset()
	b.focusFind = true
	b.note = ""
	if ed != nil {
		seed, multi := ed.FindSeed()
		if multi && !files {
			if lo, hi := ed.Selection(); hi > lo {
				ed.SetFindScope(lo, hi)
				b.inSel = true
			}
		}
		if seed != "" {
			b.find.SetText(seed)
		}
		lo, hi := ed.Selection()
		b.origin = lo
		if lo == hi {
			// Seeded from the word: start at the word, so it is found itself.
			if ws, _, ok := ed.WordAt(lo); ok {
				b.origin = ws
			}
		}
	}
	n := utf8.RuneCountInString(b.find.Text())
	b.find.SetCaret(0, n)
	s.findChanged()
}

func (s *state) closeFind() {
	b := &s.fb
	if !b.open {
		return
	}
	s.findRemember()
	b.open = false
	s.clearFindEditor()
	s.stopFiles()
	s.refocus()
}

// clearFindEditor removes the highlight and the scope from the editor.
func (s *state) clearFindEditor() {
	b := &s.fb
	if b.ed != nil {
		b.ed.SetFind(nil)
		b.ed.ClearFindScope()
		b.ed = nil
	}
	b.inSel = false
	b.cnt.pending, b.cnt.ok, b.cnt.job = false, false, b.cnt.job+1
}

// findChanged rebuilds the matcher and the template after the pattern, the
// replacement or an option changed, and runs the incremental search.
func (s *state) findChanged() {
	b := &s.fb
	b.text, b.rtext = b.find.Text(), b.rep.Text()
	b.note, b.errMsg = "", ""
	b.m, b.tpl = nil, nil
	m, err := search.Compile(b.text, b.opts)
	switch err {
	case nil:
		b.m = m
	case search.ErrEmpty:
	case search.ErrTooLong:
		b.errMsg = s.tr.TF("find_too_long", map[string]any{"Max": search.MaxPattern})
	default:
		b.errMsg = s.tr.TF("find_bad_pattern", map[string]any{"Err": errText(err)})
	}
	if b.m != nil {
		t, err := b.m.Template(b.rtext, b.preserve)
		if err != nil {
			b.errMsg = s.tr.TF("find_bad_replacement", map[string]any{"Max": search.MaxReplacement})
		} else {
			b.tpl = t
		}
	}
	ed := s.findEditor()
	if b.ed != nil && b.ed != ed {
		b.ed.SetFind(nil)
		b.ed.ClearFindScope()
		b.inSel = false
	}
	b.ed = ed
	if ed != nil && !b.files {
		ed.SetFind(b.m)
		if b.m != nil {
			ed.FindFrom(b.m, b.origin)
		}
	} else if ed != nil {
		ed.SetFind(nil)
	}
	b.cnt.ok, b.cnt.pending = false, false
}

// errText is an error's text without the package prefix.
func errText(err error) string {
	t := err.Error()
	return strings.TrimPrefix(t, "error parsing regexp: ")
}

// currentFinder returns the matcher for stepping: the bar's, also while the
// bar is closed (F3 keeps stepping with the last pattern).
func (s *state) currentFinder() *search.Matcher {
	b := &s.fb
	if b.m == nil && b.find.Text() != "" {
		if m, err := search.Compile(b.find.Text(), b.opts); err == nil {
			b.m = m
		}
	}
	return b.m
}

// findStep goes to the next or previous match.
func (s *state) findStep(next bool) {
	b := &s.fb
	b.init()
	ed := s.findEditor()
	if ed == nil {
		return
	}
	if s.closePopups() {
		s.focus = true
	}
	if b.files {
		s.filesStep(next)
		return
	}
	m := s.currentFinder()
	if m == nil {
		s.openFind(false, false)
		return
	}
	var found, wrapped bool
	if next {
		found, wrapped = ed.FindNext(m)
	} else {
		found, wrapped = ed.FindPrev(m)
	}
	b.note = ""
	switch {
	case !found:
		b.note = s.tr.T("find_none")
		s.status = b.note
	case wrapped:
		b.note = s.tr.T("find_wrapped")
		s.status = b.note
	}
	if lo, _ := ed.Selection(); found {
		b.origin = lo
	}
}

func (s *state) findSelectAll() {
	ed := s.findEditor()
	m := s.currentFinder()
	if ed == nil || m == nil {
		s.openFind(false, false)
		return
	}
	if n := ed.SelectAllMatches(m); n == 0 {
		s.status = s.tr.T("find_none")
	} else {
		s.status = s.tr.TF("find_selected", map[string]any{"N": n})
		s.focus = true
	}
}

func (s *state) findReplaceOne() {
	b := &s.fb
	ed := s.findEditor()
	if ed == nil || b.tpl == nil {
		return
	}
	replaced, found, wrapped := ed.ReplaceNext(b.tpl)
	switch {
	case !found && !replaced:
		b.note = s.tr.T("find_none")
	case wrapped:
		b.note = s.tr.T("find_wrapped")
	default:
		b.note = ""
	}
	if lo, _ := ed.Selection(); found {
		b.origin = lo
	}
}

func (s *state) findReplaceAll() {
	b := &s.fb
	ed := s.findEditor()
	if ed == nil || b.tpl == nil {
		return
	}
	n := ed.ReplaceAll(b.tpl)
	if n == 0 {
		b.note = s.tr.T("find_none")
	} else {
		b.note = s.plural("find_replaced", n)
	}
	s.status = b.note
}

// toggleOpt flips an option and searches again.
func (s *state) toggleOpt(which int) {
	b := &s.fb
	b.init()
	switch which {
	case 0:
		b.opts.Case = !b.opts.Case
	case 1:
		b.opts.Word = !b.opts.Word
	case 2:
		b.opts.Regex = !b.opts.Regex
	}
	s.findSave()
	if b.open {
		s.findChanged()
		s.filesSchedule()
	} else {
		b.m = nil
	}
}

// togglePreserve switches replacing with the case of the old text.
func (s *state) togglePreserve() {
	b := &s.fb
	b.init()
	b.preserve = !b.preserve
	s.findSave()
	if b.open {
		s.findChanged()
		s.filesSchedule()
	}
}

// toggleInSelection limits find to the selection, or lifts the limit.
func (s *state) toggleInSelection() {
	b := &s.fb
	ed := s.findEditor()
	if ed == nil || b.files {
		return
	}
	if b.inSel {
		b.inSel = false
		ed.ClearFindScope()
	} else if lo, hi := ed.Selection(); hi > lo {
		b.inSel = true
		ed.SetFindScope(lo, hi)
	} else {
		s.status = s.tr.T("find_no_selection")
		return
	}
	b.cnt.ok, b.cnt.pending = false, false
}

// findLoad takes the options of the find bar from the session.
func (s *state) findLoad() {
	f := s.sess.Find
	if f == nil {
		return
	}
	b := &s.fb
	b.opts = search.Options{Case: f.Case, Word: f.Word, Regex: f.Regex}
	b.preserve = f.Keep
}

// findSave writes the options of the find bar into the session.
func (s *state) findSave() {
	if s.sess == nil {
		return
	}
	f := s.sess.Find
	if f == nil {
		f = &ide.FindState{}
		s.sess.Find = f
	}
	b := &s.fb
	f.Case, f.Word, f.Regex, f.Keep = b.opts.Case, b.opts.Word, b.opts.Regex, b.preserve
	s.touch()
}

// findRemember puts the text searched for (and replaced with) first in the
// history that the Up and Down keys of the find field walk through.
func (s *state) findRemember() {
	if s.sess == nil {
		return
	}
	b := &s.fb
	t := b.find.Text()
	if t == "" {
		return
	}
	f := s.sess.Find
	if f == nil {
		f = &ide.FindState{}
		s.sess.Find = f
	}
	if len(f.History) == 0 || f.History[0] != t {
		f.History = ide.PushFindHistory(f.History, t)
		s.touch()
	}
	if r := b.rep.Text(); b.repl && r != "" && (len(f.Replaced) == 0 || f.Replaced[0] != r) {
		f.Replaced = ide.PushFindHistory(f.Replaced, r)
		s.touch()
	}
	b.hist = -1
}

// findHistory moves through the history: dir > 0 goes to an older text, dir <
// 0 to a newer one and, past the newest, back to what was typed. It reports
// whether the key was used (Down with nothing to go back to is not).
func (s *state) findHistory(dir int) bool {
	b := &s.fb
	if s.sess == nil || s.sess.Find == nil {
		return false
	}
	h := s.sess.Find.History
	switch {
	case dir > 0:
		if len(h) == 0 || b.hist+1 >= len(h) {
			return true
		}
		if b.hist < 0 {
			b.draft = b.find.Text()
		}
		b.hist++
	case b.hist >= 0:
		b.hist--
	default:
		return false
	}
	t := b.draft
	if b.hist >= 0 {
		t = h[b.hist]
	}
	b.histSet = t
	b.find.SetText(t)
	b.find.SetCaret(len(t), len(t))
	return true
}

// ---- per frame ----

// findFrame runs the count and follows the shown editor. It is cheap while the
// bar is closed.
func (s *state) findFrame() {
	b := &s.fb
	if !b.open {
		return
	}
	s.filesFrame()
	if b.files {
		return
	}
	ed := s.findEditor()
	if ed != b.ed {
		s.findChanged()
		ed = b.ed
	}
	// Take in a finished count.
	for {
		select {
		case r := <-b.cnt.ch:
			if r.job == b.cnt.job {
				b.cnt.list, b.cnt.pending, b.cnt.ok = r.list, false, true
			}
			continue
		default:
		}
		break
	}
	if ed == nil || b.m == nil {
		return
	}
	lo, hi, scope := ed.FindScope()
	c := &b.cnt
	ver := ed.Buf.Version()
	if c.ed == ed && c.m == b.m && c.ver == ver && c.scope == scope && c.lo == lo && c.hi == hi && (c.ok || c.pending) {
		return
	}
	c.job++
	c.ed, c.m, c.ver, c.scope, c.lo, c.hi = ed, b.m, ver, scope, lo, hi
	c.pending, c.ok = true, false
	job, lister, ch, wake := c.job, ed.MatchLister(b.m), c.ch, s.wake
	go func() {
		defer func() { _ = recover() }()
		ch <- countResult{job, lister()}
		wake()
	}()
}

// countText is "3 of 17", "17 results", "No results".
func (s *state) countText() string {
	b := &s.fb
	c := &b.cnt
	if b.m == nil || !c.ok || b.ed == nil {
		if b.m != nil && c.pending {
			return "…"
		}
		return ""
	}
	n := len(c.list.Spans)
	plus := ""
	if c.list.Capped {
		plus = "+"
	}
	if n == 0 {
		return s.tr.T("find_none")
	}
	lo, hi := b.ed.Selection()
	if i, ok := c.list.IndexOf(lo); ok && c.list.Spans[i].End == hi {
		return s.tr.TF("find_count", map[string]any{"Cur": i + 1, "Total": itoa(n) + plus})
	}
	return s.tr.TF("find_total", map[string]any{"Total": itoa(n) + plus})
}

// ---- drawing ----

// barButton draws a button of the bar in r and reports a click; cmd is
// the command it does (its key shows in the tooltip).
func (s *state) barButton(gtx layout.Context, st *btnState, r image.Rectangle, label string, cmd ide.Command, enabled bool) bool {
	return s.btn(gtx, st, r, btnSpec{label: label, cmd: cmd, tip: label, off: !enabled, size: kit.Small, textSp: findBtnSp})
}

// barToggle is barButton for an option that is on or off; acc is its
// name when the label is only a glyph ("Aa").
func (s *state) barToggle(gtx layout.Context, st *btnState, r image.Rectangle, label, acc string, cmd ide.Command, on bool) bool {
	return s.btn(gtx, st, r, btnSpec{label: label, cmd: cmd, tip: acc, variant: kit.Toggle, on: on, size: kit.Small, textSp: findBtnSp})
}

// barStop draws a button of the bar that is a stop of its focus ring: it
// shows the ring when it has the keyboard, and Enter or Space press it. A
// disabled button is no stop.
func (s *state) barStop(gtx layout.Context, st *btnState, r image.Rectangle, b btnSpec) bool {
	if findRectSpy != nil {
		findRectSpy(b.label, r)
	}
	pressed := false
	if !b.off {
		b.focused, pressed = s.fb.ring.button(gtx)
	}
	if pressed && s.probe != nil {
		s.probe.fired[st]++ // a test only counts the press
		pressed = false
	}
	return s.btn(gtx, st, r, b) || pressed
}

// findRectSpy (tests only) sees the label and rectangle of every button of
// the find bar.
var findRectSpy func(label string, r image.Rectangle)

// barRing is barButton as a stop of the bar's focus ring.
func (s *state) barRing(gtx layout.Context, st *btnState, r image.Rectangle, label string, cmd ide.Command, enabled bool) bool {
	return s.barStop(gtx, st, r, btnSpec{label: label, cmd: cmd, tip: label, off: !enabled, size: kit.Small, textSp: findBtnSp})
}

// barRingToggle is barToggle as a stop of the bar's focus ring.
func (s *state) barRingToggle(gtx layout.Context, st *btnState, r image.Rectangle, label, acc string, cmd ide.Command, on bool) bool {
	return s.barStop(gtx, st, r, btnSpec{label: label, cmd: cmd, tip: acc, variant: kit.Toggle, on: on, size: kit.Small, textSp: findBtnSp})
}

// barInput draws a single-line editor in r.
func (s *state) barInput(gtx layout.Context, ed *widget.Editor, r image.Rectangle, hint string, bad bool) {
	fill(gtx, r, tok().Base)
	if bad {
		outline(gtx, r, tok().Error)
	} else if gtx.Focused(ed) {
		outline(gtx, r, tok().Focus)
	} else {
		outline(gtx, r, tok().Border)
	}
	ed.SemanticLabel = hint
	m := material.Editor(s.th, ed, hint)
	m.TextSize, m.Color, m.HintColor = findTextSp, tok().Text, tok().TextSecondary
	kit.LineEditor(gtx, s.th, m, r, gtx.Dp(6))
}

// findPlan is where every control of the find bar sits. Whether a control
// wraps to another row depends on the window width and the labels only,
// never on whether a search ran, so no label is cut (B25-P1).
type findPlan struct {
	rows              int
	find, glob, rep   image.Rectangle
	close, msg, inSel image.Rectangle
	msgRight          bool
	opts              [3]image.Rectangle
	nav               []image.Rectangle // Find, or Previous, Next, Select All
	repl              []image.Rectangle // the buttons of the replace row
}

// findPlan lays the bar out for the width of gtx.
func (s *state) findPlan(gtx layout.Context) findPlan {
	b := &s.fb
	w := gtx.Constraints.Max.X
	pad, gap := gtx.Dp(6), gtx.Dp(4)
	rowH := gtx.Dp(findRowDp)
	y3 := gtx.Dp(3)
	btnH := rowH - 2*y3
	bw := func(label string) int { return max(s.textW(gtx, label, findBtnSp)+2*gtx.Dp(8), gtx.Dp(28)) }
	rect := func(x, row, wd int) image.Rectangle {
		return image.Rect(x, row*rowH+y3, x+wd, row*rowH+y3+btnH)
	}
	var p findPlan
	closeW := bw(s.tr.T("find_btn_close"))
	var navW []int
	if b.files {
		navW = []int{bw(s.tr.T("findfiles_btn_find"))}
	} else {
		navW = []int{bw(s.tr.T("find_btn_prev")), bw(s.tr.T("find_btn_next")), bw(s.tr.T("find_btn_all"))}
	}
	nav := 0
	for _, n := range navW {
		nav += n + gap
	}
	optW := 3 * (gtx.Dp(32) + gap)
	inSelW := 0
	if !b.files {
		inSelW = bw(s.tr.T("find_opt_selection"))
		optW += inSelW + gap
	}
	rm := min(max(w/4, gtx.Dp(110)), w-2*pad) // room kept for the status
	minIn := gtx.Dp(120)
	maxIn := gtx.Dp(420)
	inW := 0
	row := 1
	if pad+minIn+gap+optW+nav+closeW+rm+2*gap+pad <= w {
		// One row: field, options, status, buttons, close.
		x := w - pad - closeW
		p.close = rect(x, 0, closeW)
		p.nav = make([]image.Rectangle, len(navW))
		for i := len(navW) - 1; i >= 0; i-- {
			x -= gap + navW[i]
			p.nav[i] = rect(x, 0, navW[i])
		}
		x -= gap
		p.msg, p.msgRight = rect(x-rm, 0, rm), true
		x -= rm + gap
		inW = min(x-pad-optW, maxIn)
		p.find = rect(pad, 0, inW)
		ox := pad + inW + gap
		for i := range p.opts {
			p.opts[i] = rect(ox, 0, gtx.Dp(32))
			ox += gtx.Dp(32) + gap
		}
		if !b.files {
			p.inSel = rect(ox, 0, inSelW)
		}
	} else {
		// Narrow: the field and Close on the first row, the rest wraps.
		p.close = rect(w-pad-closeW, 0, closeW)
		inW = max(min(w-2*pad-closeW-gap, maxIn), 1)
		p.find = rect(pad, 0, inW)
		x := pad
		put := func(wd int) image.Rectangle {
			if x > pad && x+wd > w-pad {
				x = pad
				row++
			}
			r := rect(x, row, wd)
			x += wd + gap
			return r
		}
		for i := range p.opts {
			p.opts[i] = put(gtx.Dp(32))
		}
		if !b.files {
			p.inSel = put(inSelW)
		}
		p.nav = make([]image.Rectangle, len(navW))
		for i, n := range navW {
			p.nav[i] = put(n)
		}
		p.msg = put(min(w-2*pad, max(rm, gtx.Dp(220))))
		row++
	}
	if b.files {
		p.glob = rect(pad, row, min(inW, w-2*pad))
		row++
	}
	if b.repl {
		var lw []int
		if b.files {
			lw = []int{bw(s.tr.T("findfiles_btn_replace")), bw(s.tr.T("find_opt_preserve"))}
			if s.bulkUndoAvailable() {
				lw = append(lw, bw(s.tr.T("findfiles_btn_undo")))
			}
		} else {
			lw = []int{bw(s.tr.T("find_btn_replace")), bw(s.tr.T("find_btn_replace_all")), bw(s.tr.T("find_opt_preserve"))}
		}
		sum := 0
		for _, n := range lw {
			sum += gap + n
		}
		p.repl = make([]image.Rectangle, len(lw))
		x := pad
		if pad+minIn+sum+pad <= w {
			rw := min(inW, w-2*pad-sum)
			p.rep = rect(pad, row, rw)
			x = pad + rw
			for i, n := range lw {
				p.repl[i] = rect(x+gap, row, n)
				x += gap + n
			}
		} else {
			p.rep = rect(pad, row, min(inW, w-2*pad))
			row++
			for i, n := range lw {
				if x > pad && x+n > w-pad {
					x = pad
					row++
				}
				p.repl[i] = rect(x, row, n)
				x += n + gap
			}
		}
		row++
	}
	p.rows = row
	return p
}

// layoutFindBar draws the strip and handles its input.
func (s *state) layoutFindBar(gtx layout.Context) layout.Dimensions {
	b := &s.fb
	b.init()
	defer b.ring.end(gtx)
	rowH := gtx.Dp(findRowDp)
	pl := s.findPlan(gtx)
	rows := pl.rows
	h := rows * rowH
	if b.files {
		h += s.filesHeight(gtx, h)
	}
	w := gtx.Constraints.Max.X
	size := image.Pt(w, h)
	fill(gtx, image.Rectangle{Max: size}, tok().Chrome)
	fill(gtx, image.Rect(0, 0, w, 1), tok().Border)

	if b.focusFind {
		b.focusFind = false
		gtx.Execute(key.FocusCmd{Tag: &b.find})
	}
	if b.focusRep {
		b.focusRep = false
		gtx.Execute(key.FocusCmd{Tag: &b.rep})
	}
	// Keys the editors would take for themselves.
	fs := []event.Filter{
		key.Filter{Focus: &b.find, Name: key.NameEscape},
		key.Filter{Focus: &b.rep, Name: key.NameEscape},
		key.Filter{Focus: &b.find, Name: key.NameReturn, Required: key.ModShift},
		key.Filter{Focus: &b.find, Name: key.NameEnter, Required: key.ModShift},
		key.Filter{Focus: &b.find, Name: key.NameReturn, Required: key.ModAlt},
		key.Filter{Focus: &b.find, Name: key.NameEnter, Required: key.ModAlt},
		key.Filter{Focus: &b.find, Name: key.NameDownArrow},
		key.Filter{Focus: &b.find, Name: key.NameUpArrow},
		key.Filter{Focus: &b.rep, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &b.rep, Name: key.NameEnter, Required: key.ModShortcut},
	}
	fs = append(fs, b.ring.filters(&b.find, &b.rep, &b.glob)...)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if b.ring.handle(gtx, ke) {
			continue
		}
		if ke.Name != key.NameEscape && gtx.Focused(&b.ring.park) {
			continue // a button has the keyboard: the field keys do not apply
		}
		switch {
		case ke.Name == key.NameEscape:
			s.closeFind()
			return layout.Dimensions{Size: size}
		case ke.Name == key.NameUpArrow:
			s.findHistory(1)
		case ke.Name == key.NameDownArrow:
			if !s.findHistory(-1) && b.files {
				gtx.Execute(key.FocusCmd{Tag: &b.list})
			}
		case ke.Name == key.NameReturn || ke.Name == key.NameEnter:
			s.findRemember()
			switch {
			case ke.Modifiers.Contain(key.ModShortcut):
				s.findReplaceAll()
			case ke.Modifiers.Contain(key.ModAlt):
				s.findSelectAll()
			default:
				s.findStep(false)
			}
		}
	}
	changed := false
	for _, ed := range []*widget.Editor{&b.find, &b.rep, &b.glob} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			switch ev.(type) {
			case widget.ChangeEvent:
				changed = ed != &b.glob
				if ed == &b.find && b.find.Text() != b.histSet {
					b.hist = -1 // typing ends the walk through the history
				}
				if b.files {
					s.filesSchedule()
				}
			case widget.SubmitEvent:
				s.findRemember()
				switch {
				case ed == &b.rep && !b.files:
					s.findReplaceOne()
				case b.files:
					s.startFiles()
				default:
					s.findStep(true)
				}
			}
		}
	}
	if changed {
		s.findChanged()
	}

	// The status: the count or the error.
	msg, mc := s.countText(), tok().TextSecondary
	if b.files {
		msg = s.filesSummary()
	}
	if b.note != "" {
		msg = b.note
	}
	if b.errMsg != "" {
		msg, mc = b.errMsg, tok().Error
	}
	mw := min(s.textW(gtx, msg, findBtnSp), pl.msg.Dx())
	mx := pl.msg.Min.X
	if pl.msgRight {
		mx = pl.msg.Max.X - mw
	}
	s.drawText(gtx, image.Pt(mx, pl.msg.Min.Y+s.vcenter(gtx, findBtnSp, pl.msg.Dy())), msg, findBtnSp, mc, mw)

	opts := []struct {
		label, acc string
		on         bool
		cmd        int
		id         ide.Command
	}{
		{s.tr.T("find_opt_case"), s.tr.T("a11y_find_case"), b.opts.Case, 0, ide.CmdEditFindCase},
		{s.tr.T("find_opt_word"), s.tr.T("a11y_find_word"), b.opts.Word, 1, ide.CmdEditFindWord},
		{s.tr.T("find_opt_regex"), s.tr.T("a11y_find_regex"), b.opts.Regex, 2, ide.CmdEditFindRegex},
	}
	hint := s.tr.T("find_hint")
	if b.files {
		hint = s.tr.T("findfiles_hint")
	}
	b.ring.field(gtx, &b.find)
	s.barInput(gtx, &b.find, pl.find, hint, b.errMsg != "" && b.m == nil)
	for i, o := range opts {
		if s.barRingToggle(gtx, b.hits[4+i], pl.opts[i], o.label, o.acc, o.id, o.on) {
			s.toggleOpt(o.cmd)
		}
	}
	if !b.files {
		lbl := s.tr.T("find_opt_selection")
		if s.barRingToggle(gtx, b.hits[7], pl.inSel, lbl, lbl, ide.CmdEditFindInSelection, b.inSel) {
			s.toggleInSelection()
		}
	}

	// The buttons of the first row, left to right, then the close button.
	if b.files {
		if s.barRing(gtx, b.hits[1], pl.nav[0], s.tr.T("findfiles_btn_find"), "", true) {
			s.startFiles()
		}
	} else {
		if s.barRing(gtx, b.hits[3], pl.nav[0], s.tr.T("find_btn_prev"), ide.CmdEditFindPrev, b.m != nil) {
			s.findStep(false)
		}
		if s.barRing(gtx, b.hits[2], pl.nav[1], s.tr.T("find_btn_next"), ide.CmdEditFindNext, b.m != nil) {
			s.findStep(true)
		}
		if s.barRing(gtx, b.hits[1], pl.nav[2], s.tr.T("find_btn_all"), ide.CmdEditFindSelectAll, b.m != nil) {
			s.findSelectAll()
		}
	}
	if !s.ownClose() {
		// The bar's own X is not drawn under the result tabs; the tab's X
		// stays a stop of the ring, so the keyboard still reaches a close.
		b.tabClose = b.ring.next
		focused, pressed := b.ring.button(gtx)
		if xr := s.res.closeR[resFind]; focused && !xr.Empty() {
			outline(gtx, xr.Sub(image.Pt(0, s.res.tabH)).Inset(-1), tok().Accent)
		}
		if pressed {
			s.closeFind()
			return layout.Dimensions{Size: size}
		}
	}
	if s.ownClose() && s.barStop(gtx, b.hits[0], pl.close, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("a11y_find_close")}) {
		s.closeFind()
		return layout.Dimensions{Size: size}
	}

	if b.files {
		b.ring.field(gtx, &b.glob)
		s.barInput(gtx, &b.glob, pl.glob, s.tr.T("findfiles_glob_hint"), b.globBad)
	}
	if b.repl {
		b.ring.field(gtx, &b.rep)
		s.barInput(gtx, &b.rep, pl.rep, s.tr.T("find_replace_hint"), false)
		rb := pl.repl
		if b.files {
			lbl := s.tr.T("findfiles_btn_replace")
			if s.barRing(gtx, b.hits[8], rb[0], lbl, ide.CmdEditReplaceInFiles, s.filesCanReplace()) {
				s.askReplaceInFiles()
			}
			lbl = s.tr.T("find_opt_preserve")
			if s.barRingToggle(gtx, b.hits[10], rb[1], lbl, lbl, ide.CmdEditFindPreserveCase, b.preserve) {
				s.togglePreserve()
			}
			if len(rb) > 2 {
				if s.barRing(gtx, b.hits[11], rb[2], s.tr.T("findfiles_btn_undo"), ide.CmdEditUndoBulk, true) {
					s.undoBulk()
				}
			}
		} else {
			if s.barRing(gtx, b.hits[8], rb[0], s.tr.T("find_btn_replace"), "", b.tpl != nil) {
				s.findReplaceOne()
			}
			if s.barRing(gtx, b.hits[9], rb[1], s.tr.T("find_btn_replace_all"), "", b.tpl != nil) {
				s.findReplaceAll()
			}
			lbl := s.tr.T("find_opt_preserve")
			if s.barRingToggle(gtx, b.hits[10], rb[2], lbl, lbl, ide.CmdEditFindPreserveCase, b.preserve) {
				s.togglePreserve()
			}
		}
	}
	if b.files {
		func() {
			defer op.Offset(image.Pt(0, rows*rowH)).Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(image.Pt(w, h-rows*rowH))
			s.layoutFileResults(g)
		}()
	}
	return layout.Dimensions{Size: size}
}

// registerFindCommands binds the commands of find and replace.
func (s *state) registerFindCommands() {
	d := &s.disp
	d.On(ide.CmdEditFind, func() { s.openFind(false, false) })
	d.On(ide.CmdEditReplace, func() { s.openFind(true, false) })
	d.On(ide.CmdEditFindNext, func() { s.findStep(true) })
	d.On(ide.CmdEditFindPrev, func() { s.findStep(false) })
	d.On(ide.CmdEditFindSelectAll, s.findSelectAll)
	d.On(ide.CmdEditFindCase, func() { s.toggleOpt(0) })
	d.On(ide.CmdEditFindWord, func() { s.toggleOpt(1) })
	d.On(ide.CmdEditFindRegex, func() { s.toggleOpt(2) })
	d.On(ide.CmdEditFindInSelection, s.toggleInSelection)
	d.On(ide.CmdEditFindPreserveCase, s.togglePreserve)
	d.On(ide.CmdEditFindInFiles, func() { s.openFind(false, true) })
	d.On(ide.CmdEditReplaceInFiles, func() { s.openFind(true, true) })
}
