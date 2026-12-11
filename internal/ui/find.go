package ui

import (
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/search"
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
	hits      [16]*hit

	m      *search.Matcher
	tpl    *search.Template
	errMsg string // why the pattern or the replacement cannot be used
	text   string // the pattern the matcher was made for
	rtext  string // the replacement the template was made for
	origin int    // where the incremental search starts
	ed     *view.Editor
	note   string // "search wrapped", "3 replaced"

	globBad bool // the file filter cannot be used
	cnt     findCount
	ff      filesState
	list    hit // the keyboard focus tag of the results list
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
	b.find.SingleLine, b.find.Submit = true, true
	b.rep.SingleLine, b.rep.Submit = true, true
	b.glob.SingleLine, b.glob.Submit = true, true
	for i := range b.hits {
		b.hits[i] = new(hit)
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
		b.note = s.tr.TF("find_replaced", map[string]any{"N": n})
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
	if b.open {
		s.findChanged()
	} else {
		b.m = nil
	}
}

// togglePreserve switches replacing with the case of the old text.
func (s *state) togglePreserve() {
	b := &s.fb
	b.init()
	b.preserve = !b.preserve
	if b.open {
		s.findChanged()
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

// barButton draws a button in r and reports a click.
func (s *state) barButton(gtx layout.Context, h *hit, r image.Rectangle, label string, on, enabled bool) bool {
	return s.barControl(gtx, h, r, label, label, false, on, enabled)
}

// barToggle is barButton for an option that is on or off; acc is its
// accessible name when the label is only a glyph ("Aa").
func (s *state) barToggle(gtx layout.Context, h *hit, r image.Rectangle, label, acc string, on bool) bool {
	return s.barControl(gtx, h, r, label, acc, true, on, true)
}

// barControl draws a button or a toggle; acc is what a screen reader says.
func (s *state) barControl(gtx layout.Context, h *hit, r image.Rectangle, label, acc string, toggle, on, enabled bool) bool {
	clicked := false
	d := sem{role: roleButton, label: acc, disabled: !enabled}
	if toggle {
		d.role, d.selected = roleCheck, on
	}
	for _, pe := range areaS(gtx, h, r, pointer.Press|pointer.Enter|pointer.Leave, pointer.CursorPointer, d) {
		if pe.Kind == pointer.Press && enabled {
			clicked = true
		}
	}
	bg := tok().Raised
	if on {
		bg = tok().AccentFill
	}
	fill(gtx, r, bg)
	if on {
		outline(gtx, r, tok().Focus)
	} else {
		outline(gtx, r, tok().Border)
	}
	c := tok().Text
	if !enabled {
		c = tok().TextSecondary
	}
	w := s.textW(gtx, label, findBtnSp)
	s.drawText(gtx, image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+s.vcenter(gtx, findBtnSp, r.Dy())), label, findBtnSp, c, r.Dx())
	return clicked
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
	defer op.Offset(r.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(4))))
	ed.SemanticLabel = hint
	m := material.Editor(s.th, ed, hint)
	m.TextSize, m.Color, m.HintColor = findTextSp, tok().Text, tok().TextSecondary
	m.Layout(g)
}

// layoutFindBar draws the strip and handles its input.
func (s *state) layoutFindBar(gtx layout.Context) layout.Dimensions {
	b := &s.fb
	b.init()
	rowH := gtx.Dp(findRowDp)
	rows, replRow := 1, 1
	if b.files {
		rows, replRow = 2, 2 // the file filter is the second row
	}
	if b.repl {
		rows++
	}
	h := rows * rowH
	if b.files {
		h += s.filesHeight(gtx)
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
		key.Filter{Focus: &b.rep, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &b.rep, Name: key.NameEnter, Required: key.ModShortcut},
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
		switch {
		case ke.Name == key.NameEscape:
			s.closeFind()
			return layout.Dimensions{Size: size}
		case ke.Name == key.NameDownArrow:
			if b.files {
				gtx.Execute(key.FocusCmd{Tag: &b.list})
			}
		case ke.Name == key.NameReturn || ke.Name == key.NameEnter:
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
			case widget.SubmitEvent:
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

	pad, gap := gtx.Dp(6), gtx.Dp(4)
	btnH := rowH - 2*gtx.Dp(3)
	y := gtx.Dp(3)
	// Right to left: close, buttons.
	x := w - pad
	place := func(label string) image.Rectangle {
		bw := s.textW(gtx, label, findBtnSp) + 2*gtx.Dp(8)
		bw = max(bw, gtx.Dp(28))
		r := image.Rect(x-bw, y, x, y+btnH)
		x -= bw + gap
		return r
	}
	if s.barControl(gtx, b.hits[0], place(s.tr.T("find_btn_close")), s.tr.T("find_btn_close"), s.tr.T("a11y_find_close"), false, false, true) {
		s.closeFind()
		return layout.Dimensions{Size: size}
	}
	if b.files {
		if s.barButton(gtx, b.hits[1], place(s.tr.T("findfiles_btn_find")), s.tr.T("findfiles_btn_find"), false, true) {
			s.startFiles()
		}
	} else {
		if s.barButton(gtx, b.hits[1], place(s.tr.T("find_btn_all")), s.tr.T("find_btn_all"), false, b.m != nil) {
			s.findSelectAll()
		}
		if s.barButton(gtx, b.hits[2], place(s.tr.T("find_btn_next")), s.tr.T("find_btn_next"), false, b.m != nil) {
			s.findStep(true)
		}
		if s.barButton(gtx, b.hits[3], place(s.tr.T("find_btn_prev")), s.tr.T("find_btn_prev"), false, b.m != nil) {
			s.findStep(false)
		}
	}
	// The status on the right of the row: count or the error.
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
	mw := min(s.textW(gtx, msg, findBtnSp), w/3)
	s.drawText(gtx, image.Pt(x-mw, s.vcenter(gtx, findBtnSp, rowH)), msg, findBtnSp, mc, mw)
	x -= mw + gap*2

	// Left to right: the pattern, the options.
	opts := []struct {
		label, acc string
		on         bool
		cmd        int
	}{
		{s.tr.T("find_opt_case"), s.tr.T("a11y_find_case"), b.opts.Case, 0},
		{s.tr.T("find_opt_word"), s.tr.T("a11y_find_word"), b.opts.Word, 1},
		{s.tr.T("find_opt_regex"), s.tr.T("a11y_find_regex"), b.opts.Regex, 2},
	}
	ox := pad
	hint := s.tr.T("find_hint")
	if b.files {
		hint = s.tr.T("findfiles_hint")
	}
	inW := min(max(x-pad-3*(gtx.Dp(32)+gap)-gap, gtx.Dp(80)), gtx.Dp(420))
	s.barInput(gtx, &b.find, image.Rect(ox, y, ox+inW, y+btnH), hint, b.errMsg != "" && b.m == nil)
	ox += inW + gap
	for i, o := range opts {
		r := image.Rect(ox, y, ox+gtx.Dp(32), y+btnH)
		if s.barToggle(gtx, b.hits[4+i], r, o.label, o.acc, o.on) {
			s.toggleOpt(o.cmd)
		}
		ox += gtx.Dp(32) + gap
	}
	if !b.files {
		lbl := s.tr.T("find_opt_selection")
		r := image.Rect(ox, y, ox+s.textW(gtx, lbl, findBtnSp)+2*gtx.Dp(8), y+btnH)
		if s.barToggle(gtx, b.hits[7], r, lbl, lbl, b.inSel) {
			s.toggleInSelection()
		}
	}

	if b.files {
		y1 := rowH + gtx.Dp(3)
		s.barInput(gtx, &b.glob, image.Rect(pad, y1, pad+inW, y1+btnH), s.tr.T("findfiles_glob_hint"), b.globBad)
	}
	if b.repl {
		y2 := replRow*rowH + gtx.Dp(3)
		rx := pad
		rin := image.Rect(rx, y2, rx+inW, y2+btnH)
		s.barInput(gtx, &b.rep, rin, s.tr.T("find_replace_hint"), false)
		rx += inW + gap
		if b.files {
			lbl := s.tr.T("findfiles_btn_replace")
			r := image.Rect(rx, y2, rx+s.textW(gtx, lbl, findBtnSp)+2*gtx.Dp(8), y2+btnH)
			if s.barButton(gtx, b.hits[8], r, lbl, false, s.filesCanReplace()) {
				s.askReplaceInFiles()
			}
			rx = r.Max.X + gap
			lbl = s.tr.T("find_opt_preserve")
			r = image.Rect(rx, y2, rx+s.textW(gtx, lbl, findBtnSp)+2*gtx.Dp(8), y2+btnH)
			if s.barToggle(gtx, b.hits[10], r, lbl, lbl, b.preserve) {
				s.togglePreserve()
			}
		} else {
			lbl := s.tr.T("find_btn_replace")
			r := image.Rect(rx, y2, rx+s.textW(gtx, lbl, findBtnSp)+2*gtx.Dp(8), y2+btnH)
			if s.barButton(gtx, b.hits[8], r, lbl, false, b.tpl != nil) {
				s.findReplaceOne()
			}
			rx = r.Max.X + gap
			lbl = s.tr.T("find_btn_replace_all")
			r = image.Rect(rx, y2, rx+s.textW(gtx, lbl, findBtnSp)+2*gtx.Dp(8), y2+btnH)
			if s.barButton(gtx, b.hits[9], r, lbl, false, b.tpl != nil) {
				s.findReplaceAll()
			}
			rx = r.Max.X + gap
			lbl = s.tr.T("find_opt_preserve")
			r = image.Rect(rx, y2, rx+s.textW(gtx, lbl, findBtnSp)+2*gtx.Dp(8), y2+btnH)
			if s.barToggle(gtx, b.hits[10], r, lbl, lbl, b.preserve) {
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
