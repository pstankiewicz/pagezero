package ui

import (
	"image"
	"strings"
	"sync"
	"time"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/view"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/mcassist"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/langedit"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// The BASIC assistant in the editor: the checks of basic.Assist run on every
// BASIC and structured BASIC document a moment after the typing stops. What
// they find is underlined, listed in the Problems panel (next to the
// language server's), marked with a lightbulb in the gutter when it can be
// fixed, and fixed with Ctrl+. (Quick Fix) as one undo step. Nothing runs
// while the text rests: the one timer is a time.AfterFunc after an edit.

// assistDelay is how long the text rests before it is checked again.
var assistDelay = 300 * time.Millisecond

// assistTool is the tool name of the assistant's problems.
const assistTool = "assist"

// maxAssistMenu bounds the items of the quick fix menu.
const maxAssistMenu = 12

type assistState struct {
	docs   map[*openDoc]*assistDoc
	wakeAt time.Time            // a frame is asked for then
	rtSeq  uint64               // the ide.Status.RuntimeSeq shown
	scope  pzbuild.MachineScope // the files of the assembler targets (machine code assistant)

	mu   sync.Mutex // guards done
	done []mcResult // finished checks of the machine code assistant's worker

	running int                 // machine code checks on workers (assistmc.go)
	snaps   map[*openDoc]mcSnap // the texts those checks share
}

// assistDoc is what the assistant found in a document.
type assistDoc struct {
	path  string
	proj  *project.Project // the project it was checked in
	rel   string           // the project-relative path the problems name
	ver   uint64           // the version checked; noVersion before the first check
	seen  uint64           // the version seen last
	since time.Time
	finds []basic.Finding
	lines map[int][]view.Squiggle
	fixes map[int]bool
	probs []problems.Problem
	rt    []rtFind // the run time errors of the last run (assistrun.go)
	job   *mcJob   // the machine code check running on a worker (assistmc.go)
}

const noVersion = ^uint64(0)

// assistLang reports whether a document is BASIC (sbas: structured).
func assistLang(od *openDoc) (sbas, ok bool) {
	switch od.doc.Lang.ID {
	case "basic":
		return false, true
	case "sbasic":
		return true, true
	}
	return false, false
}

// assistAny reports a document the assistant checks: BASIC, assembler or C.
func assistAny(od *openDoc) bool {
	if _, ok := assistLang(od); ok {
		return true
	}
	return mcKind(od) != ""
}

// assistPoll checks the documents whose text changed and rested. It runs
// every frame and costs a look at the open documents.
func (s *state) assistPoll() {
	a := &s.as
	now := time.Now()
	changed := s.mcApply()
	for _, od := range s.docs {
		ok := assistAny(od)
		d := a.docs[od]
		if !ok || od.doc.Buf.Len() > langedit.MaxLiveChars {
			if d != nil {
				delete(a.docs, od)
				changed = true
			}
			continue
		}
		v := od.doc.Buf.Version()
		if d == nil {
			if a.docs == nil {
				a.docs = map[*openDoc]*assistDoc{}
			}
			d = &assistDoc{ver: noVersion, seen: v}
			a.docs[od] = d
		}
		if v == d.ver && d.path == od.doc.Path && d.proj == s.ws.Project {
			if rel := s.relPath(od); rel != d.rel {
				// the project came (or went): the problems name the file anew
				d.rel = rel
				d.index()
				changed = true
			}
			continue
		}
		if v != d.seen {
			d.seen, d.since = v, now
		}
		if wait := assistDelay - now.Sub(d.since); wait > 0 && d.ver != noVersion {
			s.assistWake(now, wait)
			continue
		}
		if mcKind(od) != "" {
			s.mcStart(od, d) // on a worker: the result comes with a later frame
			continue
		}
		s.assistCheck(od, d)
		changed = true
	}
	for od := range a.docs {
		if !s.hasDoc(od) {
			delete(a.docs, od)
			changed = true
		}
	}
	if changed {
		s.lspRefreshDiags()
	}
}

// assistWake asks for a frame after wait, unless one is asked for by then.
func (s *state) assistWake(now time.Time, wait time.Duration) {
	at := now.Add(wait)
	if a := &s.as; a.wakeAt.After(now) && !a.wakeAt.After(at) {
		return
	}
	s.as.wakeAt = at
	if s.wake != nil {
		time.AfterFunc(wait, s.wake)
	}
}

// assistCheck runs the checks on a document now.
func (s *state) assistCheck(od *openDoc, d *assistDoc) {
	sbas, _ := assistLang(od)
	src := od.doc.Buf.Bytes()
	d.ver, d.seen, d.path, d.proj = od.doc.Buf.Version(), od.doc.Buf.Version(), od.doc.Path, s.ws.Project
	if k := mcKind(od); k != "" {
		d.finds = s.mcCheck(od, k, src)
	} else if sbas {
		d.finds = sbasic.AssistDefines(src, nil, s.defaultDefines())
	} else {
		d.finds = basic.Assist(src, basic.DialectForMachine(od.doc.Path, s.machineProfile()))
	}
	d.rel = s.relPath(od)
	d.rt = keepRuntime(d.rt, d.ver)
	d.index()
}

// index lays out the findings and the run time errors of a document by line
// and as problems.
func (d *assistDoc) index() {
	d.lines, d.fixes = nil, nil
	for _, f := range d.all() {
		_, sq := assistSeverity(f.Severity)
		start, end := f.Col, f.End
		if end <= start {
			start, end = 0, -1 // the whole line
		}
		if d.lines == nil {
			d.lines, d.fixes = map[int][]view.Squiggle{}, map[int]bool{}
		}
		d.lines[f.Line] = append(d.lines[f.Line], view.Squiggle{Start: start, End: end, Severity: sq})
		if len(f.Fixes) > 0 {
			d.fixes[f.Line] = true
		}
	}
	d.probs = append(runtimeProblemsOf(d.rt, d.rel), assistProblemsOf(d.finds, d.rel)...)
}

// all are the run time errors and the findings of a document.
func (d *assistDoc) all() []basic.Finding {
	if len(d.rt) == 0 {
		return d.finds
	}
	out := make([]basic.Finding, 0, len(d.rt)+len(d.finds))
	for _, r := range d.rt {
		out = append(out, r.f)
	}
	return append(out, d.finds...)
}

// assistProblemsOf lists findings as problems of a file; none without one.
// The place is the one the build gives the same finding, so the Problems
// panel lists it once (see problems.List).
func assistProblemsOf(finds []basic.Finding, rel string) []problems.Problem {
	if rel == "" {
		return nil
	}
	var out []problems.Problem
	for _, f := range finds {
		sev, _ := assistSeverity(f.Severity)
		col := f.Col + 1
		if f.End <= f.Col {
			col = 0 // the whole line
		}
		out = append(out, problems.Problem{File: rel, Line: f.Line + 1, Col: col, Severity: sev,
			Message: f.Message, Tool: assistTool, Key: f.Key, Arg: toolchain.PackArgs(f.Args)})
	}
	return out
}

func assistSeverity(sev basic.Severity) (toolchain.Severity, int) {
	switch sev {
	case basic.Error:
		return toolchain.Error, view.SquiggleError
	case basic.Warning:
		return toolchain.Warning, view.SquiggleWarning
	}
	return toolchain.Info, view.SquiggleInfo
}

// assistFresh brings the findings of a document up to its text, at once.
func (s *state) assistFresh(od *openDoc) *assistDoc {
	if !assistAny(od) || od.doc.Buf.Len() > langedit.MaxLiveChars {
		return nil
	}
	d := s.as.docs[od]
	if d == nil {
		if s.as.docs == nil {
			s.as.docs = map[*openDoc]*assistDoc{}
		}
		d = &assistDoc{ver: noVersion}
		s.as.docs[od] = d
	}
	if d.ver != od.doc.Buf.Version() || d.path != od.doc.Path || d.proj != s.ws.Project {
		s.assistCheck(od, d)
		s.lspRefreshDiags()
	}
	return d
}

// assistProblems adds the assistant's problems, for lspRefreshDiags.
func (s *state) assistProblems(all []problems.Problem) []problems.Problem {
	for _, od := range s.docs {
		if d := s.as.docs[od]; d != nil {
			all = append(all, d.probs...)
		}
	}
	return all
}

// assistSquiggles adds the assistant's underlines of a line.
func (s *state) assistSquiggles(od *openDoc, line int, dst []view.Squiggle) []view.Squiggle {
	if d := s.as.docs[od]; d != nil {
		dst = append(dst, d.lines[line]...)
	}
	return dst
}

// assistBulb gives a view of a BASIC document its lightbulb column.
func (s *state) assistBulb(od *openDoc, ed *view.Editor) {
	want := assistAny(od)
	if want == (ed.Bulb != nil) {
		return
	}
	if want {
		ed.Bulb = func(line int) bool {
			d := s.as.docs[od]
			return d != nil && d.fixes[line]
		}
	} else {
		ed.Bulb = nil
	}
}

// ---- Quick Fix ----

// quickFix is the command: the fixes of the problems on the caret's line.
func (s *state) quickFix() {
	if s.panel.visible && s.focusNow == &s.panel {
		s.panelQuickFix() // the keyboard is in the Problems panel: its selected row
		return
	}
	s.quickFixAtCaret()
}

// quickFixAtCaret offers the fixes of the caret's line.
func (s *state) quickFixAtCaret() {
	g := s.fgroup()
	t := g.cur()
	if t == nil || t.od == nil {
		return
	}
	off := t.ed.CaretOffset()
	line, col := t.od.doc.Buf.LineOf(off)
	pt, ok := t.ed.CaretPoint()
	if !ok {
		pt = image.Point{}
	}
	s.openQuickFix(g, t.od, t.ed, line, col, pt)
}

// lineFindings are the findings of a line, those under col first (col -1:
// any).
func lineFindings(d *assistDoc, line, col int) []basic.Finding {
	var at, rest []basic.Finding
	for _, f := range d.all() {
		if f.Line != line {
			continue
		}
		if col >= 0 && f.Col <= col && col <= f.End {
			at = append(at, f)
		} else {
			rest = append(rest, f)
		}
	}
	return append(at, rest...)
}

// openQuickFix opens the menu of the fixes and explanations of a line at a
// point of the editor (its own coordinates).
func (s *state) openQuickFix(g *group, od *openDoc, ed *view.Editor, line, col int, pt image.Point) {
	d := s.assistFresh(od)
	if d == nil {
		s.status = s.tr.T("assist_no_fix")
		return
	}
	fs := lineFindings(d, line, col)
	if len(fs) == 0 {
		s.status = s.tr.T("assist_no_fix")
		return
	}
	ver := od.doc.Buf.Version()
	var items []menuItem
	for _, f := range fs {
		for _, fx := range f.Fixes {
			fx := fx
			items = append(items, menuItem{label: s.fixTitle(fx), act: func() { s.applyFix(od, ver, fx) }})
			if f.Code == basic.CodeRuntime || mcassist.IsRuntimeCode(f.Code) {
				items = append(items, menuItem{label: s.tr.TF("assist_fix_run", map[string]any{"Title": s.fixTitle(fx)}),
					act: func() { s.fixAndRun(od, ver, fx) }})
			}
		}
	}
	if len(items) > 0 {
		items = append(items, menuItem{sep: true})
	}
	for _, f := range fs {
		f := f
		items = append(items, menuItem{label: s.tr.TF("assist_explain", map[string]any{"Text": clip60(s.findingText(f))}),
			act: func() { s.explainFinding(f, d.varsOf(f)) }})
	}
	if len(items) > maxAssistMenu {
		items = items[:maxAssistMenu]
	}
	at := g.orgPx.Add(image.Pt(0, g.bodyDy)).Add(pt)
	s.openContext(items, at)
}

func clip60(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return s
}

// fixTitle is the title of a fix in the window's language.
func (s *state) fixTitle(fx basic.Fix) string {
	if t, ok := s.assistText(fx.Key, fx.Args); ok {
		return t
	}
	return fx.Title
}

// findingText is the message of a finding in the window's language.
func (s *state) findingText(f basic.Finding) string {
	if t, ok := s.diagMessage(f.Key, f.Args); ok {
		return t
	}
	return f.Message
}

// applyFix makes the edits of a fix as one undo step, if the text is still
// the one the fix was made for.
func (s *state) applyFix(od *openDoc, ver uint64, fx basic.Fix) bool {
	buf := od.doc.Buf
	if buf.Version() != ver {
		s.status = s.tr.T("assist_fix_stale")
		return false
	}
	if buf.ReadOnly() {
		s.status = s.tr.T("assist_read_only")
		return false
	}
	failed := false
	buf.Batch(func() {
		for i := len(fx.Edits) - 1; i >= 0; i-- {
			e := fx.Edits[i]
			if _, err := buf.Edit(e.Start, e.End, []byte(e.Text), buffer.Other); err != nil {
				failed = true
				return
			}
		}
	})
	if failed {
		s.status = s.tr.T("assist_read_only")
		return false
	}
	s.status = s.tr.TF("assist_applied", map[string]any{"Title": s.fixTitle(fx)})
	s.assistFresh(od)
	return true
}

// explainFinding shows a finding in the help panel: the message, why it is
// a problem, the values of the variables (vars, of a run time error), the
// fixes, and the help of the keyword it is about.
func (s *state) explainFinding(f basic.Finding, vars []string) {
	var b strings.Builder
	b.WriteString(s.findingText(f))
	why := f.Why
	if t, ok := s.assistText(f.WhyKey, nil); ok {
		why = t
	}
	if why != "" {
		b.WriteString("\n\n" + s.tr.TF("assist_help_why", map[string]any{"Why": why}))
	}
	if len(vars) > 0 {
		if mcassist.IsRuntimeCode(f.Code) {
			b.WriteString("\n\n" + s.tr.T("assist_help_regs"))
		} else {
			b.WriteString("\n\n" + s.tr.T("assist_help_vars"))
		}
		for _, v := range vars {
			b.WriteString("\n- `" + v + "`")
		}
	}
	if len(f.Fixes) > 0 {
		b.WriteString("\n\n" + s.tutKeys(s.tr.T("assist_help_fixes")))
		for _, fx := range f.Fixes {
			b.WriteString("\n- " + s.fixTitle(fx))
		}
	}
	if m := s.memoryHelp(f.Addr); m != "" {
		b.WriteString("\n\n" + m)
	}
	if h := s.keywordHelp(f.Help); h != "" {
		b.WriteString("\n\n" + s.tr.TF("assist_help_word", map[string]any{"Word": strings.ToUpper(f.Help), "Text": h}))
	}
	s.showHelp(clip60(s.findingText(f)), b.String())
}

// keywordHelp is the help text of a BASIC V2 keyword (lower case), "" when
// there is none.
func (s *state) keywordHelp(word string) string {
	if word == "" {
		return ""
	}
	id := "basic_v2_" + strings.NewReplacer("#", "_hash", "$", "_dollar", "(", "_paren").Replace(word)
	if h := s.tr.T(id); h != id {
		return h
	}
	return ""
}

// forgetDoc releases a closed document from the maps keyed by it, so they do
// not keep it alive. A check still running for it is ignored when it
// finishes (mcApply finds no assistDoc).
func (s *state) forgetDoc(od *openDoc) {
	s.buildSq.forget(od)
	delete(s.as.docs, od)
	delete(s.as.snaps, od)
	delete(s.bc.snaps, od)
}
