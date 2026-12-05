package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/editor/view"
	"pagezero/internal/lang/asm"
	"pagezero/internal/langedit"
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
		Tr:        func(id string, data map[string]any) string { return s.tr.TF(id, data) },
	}
	od.lp = langedit.For(id, env)
	return od.lp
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
	if s.memHover(od, ed, off) {
		return
	}
	if !s.langHover(od, ed, off) {
		s.csHover(od, ed, off)
	}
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

// langGoto goes to the definition of the name at an offset.
func (s *state) langGoto(od *openDoc, ed *view.Editor, off int) {
	p := s.langProvider(od)
	if p == nil {
		return
	}
	loc, why := p.Definition(od.doc.Buf, off)
	if why != langedit.ReasonNone {
		if why == langedit.ReasonNoTarget {
			s.status = s.tr.T("lang_msg_no_definition")
		} else {
			s.status = s.langReason(why, "")
		}
		return
	}
	gotoPos(ed, loc.Line, loc.Col)
}

// langDefinition is the command: go to the definition at the caret.
func (s *state) langDefinition() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	s.langGoto(t.od, t.ed, t.ed.CaretOffset())
}

// langReferences is the command: list where the name at the caret is used.
func (s *state) langReferences() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	p := s.langProvider(t.od)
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
	s.openRefs(s.tr.TF("lang_refs_title", map[string]any{"Count": len(refs), "What": what}), items)
}

// infoTipFor returns the tooltip function of a document's info columns.
func (s *state) infoTipFor(od *openDoc) func(line int) string {
	return func(line int) string {
		tp, ok := s.langProvider(od).(langedit.Tipper)
		if !ok || od.doc.Buf.Len() > cyclesParseMax {
			return ""
		}
		tip, ok := tp.Cycles(od.doc.Buf, line)
		if !ok {
			return ""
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
