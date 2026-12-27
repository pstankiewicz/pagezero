package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/editor/view"
	"pagezero/internal/helpref"
	"pagezero/internal/ide"
	"pagezero/internal/lang/asm"
	"pagezero/internal/langedit"
	"pagezero/internal/m6502"
	"pagezero/internal/project"
	"pagezero/internal/symidx"
)

// Language features of the editor for BASIC, structured BASIC and assembly:
// hover, completion, go to definition and references. The window asks the
// document's langedit.Provider; the provider reads the buffer on the caller's
// goroutine, one analysis per edit and never of a file over
// langedit.MaxLiveChars. C files have their own server (lsp.go).

// cyclesParseMax is the largest file whose cycle columns are read from the
// text when the assembler did not give them: they are asked for on every
// frame, and the text is read again after each edit.
const cyclesParseMax = 50_000

// langProvider returns the provider of a document, made again when the file
// is saved under another name or its language changes; nil when the language
// has none.
func (s *state) langProvider(od *openDoc) langedit.Provider {
	id := od.doc.Lang.ID
	if od.lp != nil && od.lpLang == id && od.lpPath == od.doc.Path {
		return od.lp
	}
	od.lp, od.lpLang, od.lpPath = nil, id, od.doc.Path
	env := langedit.Env{
		Suffix:    strings.ToLower(filepath.Ext(od.doc.Path)),
		Assembler: func() string { return s.assemblerOf(od) },
		CFolder:   func() bool { return s.cFolder(filepath.Dir(od.doc.Path)) },
		Labels:    s.labelsAt,
		Extra:     func() []langedit.Item { return s.projectItems(od) },
		Lang:      func() string { return s.tr.Language().String() },
		Tr:        func(id string, data map[string]any) string { return s.tr.TF(id, data) },
		Machine:   s.machineProfile,
		Defines:   s.defaultDefines,
	}
	od.lp = langedit.For(id, env)
	return od.lp
}

// defaultDefines are the defines of the default profile, as the build, the
// preview and the cost gutter use them.
func (s *state) defaultDefines() map[string]int64 {
	if p := s.ws.Project; p != nil {
		return p.Profiles[p.DefaultProfile].Defines
	}
	return nil
}

// assemblerOf is the assembler the project names for a file ("auto" when it
// names none or the file is no source of a target).
func (s *state) assemblerOf(od *openDoc) string {
	p := s.ws.Project
	rel := s.relPath(od)
	if p == nil || rel == "" {
		return "auto"
	}
	for i := range p.Targets {
		t := &p.Targets[i]
		for _, src := range t.Sources {
			if filepath.ToSlash(src) == rel && t.Assembler != "" {
				return t.Assembler
			}
		}
	}
	return "auto"
}

// labelsAt names the assembly symbols at an address of the running program.
func (s *state) labelsAt(addr int) []string {
	info := s.debugInfo()
	if info == nil || addr < 0 || addr > 0xFFFF {
		return nil
	}
	var names []string
	for _, sym := range info.SymbolsAt(uint16(addr)) {
		if len(names) < 4 {
			names = append(names, sym.Name)
		}
	}
	return names
}

// cFolder reports whether a folder has C sources, looking again after five
// seconds at most.
func (s *state) cFolder(dir string) bool {
	if c, ok := s.cDirs[dir]; ok && time.Since(c.at) < 5*time.Second {
		return c.has
	}
	has := false
	if f, err := os.Open(dir); err == nil {
		names, _ := f.Readdirnames(2000)
		f.Close()
		for _, n := range names {
			if strings.EqualFold(filepath.Ext(n), ".c") {
				has = true
				break
			}
		}
	}
	if s.cDirs == nil || len(s.cDirs) > 64 {
		s.cDirs = map[string]cDirInfo{}
	}
	s.cDirs[dir] = cDirInfo{at: time.Now(), has: has}
	return has
}

type cDirInfo struct {
	at  time.Time
	has bool
}

// hover answers a HoverEvent: the language provider (BASIC, structured BASIC,
// assembly) when the document has one, else the C path (clangd, then the
// header index).
func (s *state) hover(od *openDoc, ed *view.Editor, off int) {
	s.hoverDocs(od, ed, off)
	s.debugHover(od, ed, off) // while stopped: the value goes first
}

func (s *state) hoverDocs(od *openDoc, ed *view.Editor, off int) {
	if s.memHover(od, ed, off) {
		return
	}
	if s.mnemonicHover(od, ed, off) {
		return
	}
	if !s.langHover(od, ed, off) {
		s.csHover(od, ed, off)
	}
}

// mnemonicHover shows the head, flags and mode table (bytes, cycles) of the
// opcode under the pointer in an assembly file; the prose stays in F1.
func (s *state) mnemonicHover(od *openDoc, ed *view.Editor, off int) bool {
	if od.doc.Lang.ID != "asm" {
		return false
	}
	buf := od.doc.Buf
	line, col := buf.LineOf(off)
	text := buf.Line(line, nil)
	if len(text) > maxWordScan*10 || col >= len(text) {
		return false
	}
	isW := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}
	a, b := col, col
	for a > 0 && isW(text[a-1]) {
		a--
	}
	for b < len(text) && isW(text[b]) {
		b++
	}
	if b-a != 3 && b-a != 4 || !isW(text[col]) {
		return false
	}
	w := string(text[a:b])
	cpu := s.cpuVariant()
	if !(m6502.IsMnemonic(strings.ToLower(w)) || cpu != m6502.NMOS6502 && m6502.IsCMOSMnemonicFold([]byte(w)) ||
		cpu == m6502.M45GS02 && m6502.Is45GS02MnemonicFold([]byte(w))) {
		return false
	}
	// A mnemonic is the first word of a statement: a label may stand before it.
	if before := strings.TrimSpace(string(text[:a])); before != "" && !strings.HasSuffix(before, ":") {
		return false
	}
	d, ok := helpref.OpcodeCPU(cpu, s.tr.Language().String(), s.asmDialect(od), w, s.opcodeTitle)
	if !ok {
		return false
	}
	md := d.Markdown
	if i := strings.Index(md, "\n|"); i >= 0 {
		// Up to the end of the table; the prose after it stays in F1.
		rest := md[i+1:]
		end := len(rest)
		if j := strings.Index(rest, "\n\n"); j >= 0 {
			end = j
		}
		md = md[:i+1+end]
		bytes := 0
		if s.infoColumns(od) {
			if c := s.infoFor(od)(line); c.OK {
				bytes = c.Bytes
			}
		}
		if o := s.mnemonicOpcode(cpu, w, string(text), b, bytes); o != nil {
			md = markOpcodeRow(md, o)
		}
	}
	lines := langedit.Hover{Markdown: md}.Lines()
	out := make([]view.HoverLine, len(lines))
	for i, l := range lines {
		out[i] = view.HoverLine{Text: l.Text, Bold: l.Bold}
	}
	base := buf.LineStart(line)
	ed.ShowHover(view.HoverInfo{Start: base + a, End: base + b, Lines: out})
	return true
}

// langHover answers a HoverEvent from the language provider; it reports
// whether the document has one.
func (s *state) langHover(od *openDoc, ed *view.Editor, off int) bool {
	p := s.langProvider(od)
	if p == nil {
		return false
	}
	h, ok := p.Hover(od.doc.Buf, off)
	if !ok {
		return true
	}
	lines := h.Lines()
	if len(lines) == 0 {
		return true
	}
	out := make([]view.HoverLine, len(lines))
	for i, l := range lines {
		out[i] = view.HoverLine{Text: l.Text, Bold: l.Bold}
	}
	ed.ShowHover(view.HoverInfo{Start: h.Start, End: h.End, Lines: out})
	return true
}

// langComplete answers a CompleteEvent; it reports whether the document has
// a language provider (else the C server may answer).
func (s *state) langComplete(od *openDoc, ed *view.Editor, auto bool) bool {
	p := s.langProvider(od)
	if p == nil {
		return false
	}
	c, ok := p.Complete(od.doc.Buf, ed.CaretOffset())
	if !ok {
		return true
	}
	items := make([]view.CompletionItem, len(c.Items))
	for i, it := range c.Items {
		items[i] = view.CompletionItem{Label: it.Label, Detail: it.Detail, Insert: it.Insert}
	}
	if c.Anchor < 0 || c.Anchor > ed.CaretOffset() {
		return true
	}
	ed.ShowCompletionKeep(items, c.Anchor, c.Keep)
	if !ed.CompletionOpen() && !auto {
		s.status = s.tr.T("lsp_no_completions")
	}
	return true
}

// langReason turns the reason of an empty answer into a message.
func (s *state) langReason(r langedit.Reason, what string) string {
	switch r {
	case langedit.ReasonTooBig:
		return s.tr.TF("lang_msg_too_big", map[string]any{"K": langedit.MaxLiveChars / 1000})
	case langedit.ReasonLongLine:
		return s.tr.TF("lang_msg_long_line", map[string]any{"N": langedit.MaxLineChars})
	case langedit.ReasonNoUses:
		return s.tr.TF("lang_msg_no_uses", map[string]any{"What": what})
	case langedit.ReasonOff:
		return s.tr.T("lang_msg_no_language")
	}
	return s.tr.T("lang_msg_no_target")
}

// gotoPos moves the caret of a view to a 0-based line and column.
func gotoPos(ed *view.Editor, line, col int) {
	line = min(max(line, 0), ed.Buf.Lines()-1)
	ed.RevealLine(line)
	start := ed.Buf.LineStart(line)
	ed.SetCaret(min(start+col, ed.Buf.LineEnd(line)))
}

// langGoto goes to the definition of the name at an offset: in the file (the
// language provider), else in the project (the symbol index: the files the
// file includes first, then its program, then anywhere).
func (s *state) langGoto(od *openDoc, ed *view.Editor, off int) {
	p := s.langProvider(od)
	why := langedit.ReasonNoTarget
	if p != nil {
		var loc langedit.Location
		loc, why = p.Definition(od.doc.Buf, off)
		if why == langedit.ReasonNone {
			gotoPos(ed, loc.Line, loc.Col)
			return
		}
	}
	if why == langedit.ReasonNoTarget || why == langedit.ReasonTooBig {
		if s.projectDefinition(od, off) {
			return
		}
	}
	if p == nil {
		return
	}
	if why == langedit.ReasonNoTarget {
		s.status = s.tr.T("lang_msg_no_definition")
	} else {
		s.status = s.langReason(why, "")
	}
}

// symWordAt reads the name at an offset of a document: letters, digits and
// underscores, and for assembly also "." and "@".
func symWordAt(od *openDoc, off int) string {
	buf := od.doc.Buf
	line, col := buf.LineOf(off)
	return symidx.WordAt(buf.Line(line, nil), col, symidx.LangOf(od.doc.Path) == symidx.LangAsm)
}

// projectDefinition goes to the definition of the name at off through the
// project index. It reports whether it answered (a jump, a list or a message).
func (s *state) projectDefinition(od *openDoc, off int) bool {
	lang := symidx.LangOf(od.doc.Path)
	if lang == "" || lang == symidx.LangBasic {
		return false
	}
	word := symWordAt(od, off)
	if word == "" {
		return false
	}
	x := s.symIndex()
	if x == nil {
		return false
	}
	if done, _ := x.Done(); !done {
		s.status = s.tr.T("palette_indexing")
		return true
	}
	rel := s.symRel(od.doc.Path)
	if rel == "" {
		return false
	}
	hits := x.Definitions(rel, lang, word)
	line, _ := od.doc.Buf.LineOf(off)
	// The definition the caret is on is not an answer.
	if len(hits) > 1 {
		var rest []ide.SymHit
		for _, h := range hits {
			if h.File != rel || h.Line != line {
				rest = append(rest, h)
			}
		}
		if len(rest) > 0 {
			hits = rest
		}
	}
	switch len(hits) {
	case 0:
		return false
	case 1:
		s.openFileLine(hits[0].File, hits[0].Line+1, hits[0].Col)
	default:
		items := make([]palItem, len(hits))
		for i, h := range hits {
			items[i] = palItem{title: h.Name + "  " + s.symKind(h.Kind), shortcut: h.File + ":" + strconv.Itoa(h.Line+1), enabled: true, line: h.Line, col: h.Col, file: h.File}
		}
		s.openRefs(s.tr.TF("sym_defs_title", map[string]any{"Count": len(hits), "What": word}), items)
	}
	return true
}

// langDefinition is the command: go to the definition at the caret.
func (s *state) langDefinition() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	s.langGoto(t.od, t.ed, t.ed.CaretOffset())
}

// langReferences is the command: list where the name at the caret is used. In
// a file of a project with more than one file of the program, or of a
// language without a provider, it looks in all the files of the program.
func (s *state) langReferences() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	p := s.langProvider(t.od)
	if s.projectReferences(t.od, t.ed.CaretOffset(), p != nil) {
		return
	}
	if p == nil {
		return
	}
	refs, what, why := p.References(t.od.doc.Buf, t.ed.CaretOffset())
	if why != langedit.ReasonNone {
		s.status = s.langReason(why, what)
		return
	}
	items := make([]palItem, len(refs))
	for i, r := range refs {
		items[i] = palItem{title: r.Text, shortcut: s.tr.TF("lang_detail_line", map[string]any{"N": r.Line + 1}), enabled: true, line: r.Line, col: r.Col}
	}
	s.showRefs(s.tr.TF("lang_refs_title", map[string]any{"Count": len(refs), "What": what}), t.od.doc.Path, items)
}

// refJob is a project-wide search for the uses of a name, running in a
// goroutine; the frame picks the result up.
type refJob struct {
	what string
	own  string // the file the search was asked in
	ch   chan refResult
}

type refResult struct {
	refs  []ide.WordRef
	trunc bool
}

// projectReferences starts the search for the uses of the name at off in the
// files of the program. It reports whether it took the command: false when
// the index is not ready or the program is one file and the language provider
// (hasProvider) can answer on its own.
func (s *state) projectReferences(od *openDoc, off int, hasProvider bool) bool {
	lang := symidx.LangOf(od.doc.Path)
	if lang == "" || lang == symidx.LangBasic {
		return false
	}
	word := symWordAt(od, off)
	if word == "" {
		return false
	}
	x := s.symIndex()
	rel := s.symRel(od.doc.Path)
	if x == nil || rel == "" {
		return false
	}
	if done, _ := x.Done(); !done {
		if hasProvider {
			return false
		}
		s.status = s.tr.T("palette_indexing")
		return true
	}
	files := x.Component(rel)
	if len(files) <= 1 && hasProvider {
		return false
	}
	// Unsaved buffers stand in for their files.
	open := map[string][]byte{}
	for _, d := range s.docs {
		if r := s.symRel(d.doc.Path); r != "" && d.doc.Buf.Modified() && d.doc.Buf.Len() <= symidx.MaxFileBytes {
			open[foldRel(r)] = d.doc.Buf.Bytes()
		}
	}
	srcs := make([]ide.RefSource, 0, len(files))
	for _, f := range files {
		srcs = append(srcs, ide.RefSource{Rel: f, Data: open[foldRel(f)]})
	}
	job := &refJob{what: word, own: od.doc.Path, ch: make(chan refResult, 1)}
	s.refJob = job
	root, wake := x.Root(), s.wake
	go func() {
		refs, trunc := ide.FindWordRefs(root, srcs, word, lang)
		job.ch <- refResult{refs, trunc}
		if wake != nil {
			wake()
		}
	}()
	s.status = s.tr.TF("sym_refs_searching", map[string]any{"What": word})
	return true
}

func foldRel(rel string) string {
	if project.FoldCase() {
		return strings.ToLower(rel)
	}
	return rel
}

// refsFrame shows the result of a finished search; it runs once per frame and
// costs a channel poll while a search is under way.
func (s *state) refsFrame() {
	j := s.refJob
	if j == nil {
		return
	}
	select {
	case r := <-j.ch:
		s.refJob = nil
		if len(r.refs) == 0 {
			s.status = s.tr.TF("lang_msg_no_uses", map[string]any{"What": j.what})
			return
		}
		items := make([]palItem, len(r.refs))
		for i, w := range r.refs {
			items[i] = palItem{title: w.Text, shortcut: w.File + ":" + strconv.Itoa(w.Line+1), enabled: true, line: w.Line, col: w.Col, file: w.File}
		}
		title := s.tr.TF("lang_refs_title", map[string]any{"Count": len(r.refs), "What": j.what})
		if r.trunc {
			title = s.tr.TF("sym_refs_capped", map[string]any{"Count": len(r.refs), "What": j.what})
		}
		s.status = ""
		s.showRefs(title, j.own, items)
	default:
	}
}

// projectItems are the symbols of the files a document includes and of the
// rest of its program, for completion; nil while the index is not ready.
func (s *state) projectItems(od *openDoc) []langedit.Item {
	lang := symidx.LangOf(od.doc.Path)
	x := s.symIndex()
	rel := s.symRel(od.doc.Path)
	if x == nil || rel == "" || lang == "" {
		return nil
	}
	if done, _ := x.Done(); !done {
		return nil
	}
	hits := x.Completions(rel, lang)
	out := make([]langedit.Item, 0, len(hits))
	for _, h := range hits {
		detail := s.symKind(h.Kind) + " · " + h.File
		if h.Detail != "" && h.Detail != "declaration" {
			detail = h.Detail + " · " + h.File
		}
		out = append(out, langedit.Item{Label: h.Name, Detail: detail, Insert: h.Name})
	}
	return out
}

// infoTipFor returns the tooltip function of a document's info columns.
func (s *state) infoTipFor(od *openDoc) func(line int) string {
	return func(line int) string {
		if isBasicDoc(od) {
			return s.basicTip(od, line)
		}
		legend := s.tr.T("lang_tip_info_columns")
		tp, ok := s.langProvider(od).(langedit.Tipper)
		if !ok || od.doc.Buf.Len() > cyclesParseMax {
			return legend
		}
		tip, ok := tp.Cycles(od.doc.Buf, line)
		if !ok {
			return legend // a line without code: say what the columns are
		}
		out := s.tr.TF("lang_tip_cycles", map[string]any{"Name": tip.Name, "Syntax": tip.Syntax, "Span": tip.Span, "Size": tip.Size})
		out = strings.Replace(out, "  ", " ", 1)
		switch tip.Kind {
		case asm.NotePage:
			out += " (" + s.tr.T("lang_tip_note_page") + ")"
		case asm.NoteBranch:
			out += " (" + s.tr.T("lang_tip_note_branch") + ")"
		}
		return out
	}
}

// cyclesCell is the info cell of a line the assembler did not give one for:
// the cycles and size read from the text, without an address.
func (s *state) cyclesCell(od *openDoc, line int) view.InfoCell {
	tp, ok := s.langProvider(od).(langedit.Tipper)
	if !ok || od.doc.Buf.Len() > cyclesParseMax {
		return view.InfoCell{}
	}
	tip, ok := tp.Cycles(od.doc.Buf, line)
	if !ok {
		return view.InfoCell{}
	}
	return view.InfoCell{OK: true, NoAddr: true, Bytes: tip.Size, Cycles: tip.Low, Plus: tip.Plus}
}
