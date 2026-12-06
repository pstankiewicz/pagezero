package ui

import (
	"pagezero/internal/editor/view"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/ide"
	"pagezero/internal/symidx"
)

// Go to symbol (Ctrl+T): the labels, constants, macros, functions, BASIC line
// numbers, C functions and Prog8 blocks and subs of the project, filtered
// with the fuzzy matcher of the palette. The index is built the first time
// something asks for it (nothing runs at startup), in a goroutine, and one
// file is read again after it is saved.

type symState struct {
	idx       *ide.SymbolIndex
	shownDone bool
	shownGen  uint64
}

// symIndex returns the symbol index of the project folder, starting it on the
// first call. It is nil when no folder is open.
func (s *state) symIndex() *ide.SymbolIndex {
	root := s.exp.rootPath()
	if root == "" {
		return nil
	}
	if s.sym.idx == nil || s.sym.idx.Root() != root {
		s.sym.idx = &ide.SymbolIndex{}
		s.sym.idx.Start(root, s.exp.dimDirs, s.wake)
	}
	return s.sym.idx
}

// symReady returns the index only when its first build is done.
func (s *state) symReady() *ide.SymbolIndex {
	x := s.symIndex()
	if x == nil {
		return nil
	}
	if done, _ := x.Done(); !done {
		return nil
	}
	return x
}

// symRel is the slash path of a file relative to the index root, "" when the
// file is outside it.
func (s *state) symRel(abs string) string {
	if s.sym.idx == nil || abs == "" {
		return ""
	}
	rel, err := filepath.Rel(s.sym.idx.Root(), abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// symSaved reads a saved file into the index again, in the background.
func (s *state) symSaved(od *openDoc) {
	if s.sym.idx == nil || od == nil || od.doc.Path == "" {
		return
	}
	rel := s.symRel(od.doc.Path)
	if rel == "" || symidx.LangOf(rel) == "" {
		return
	}
	data := od.doc.Buf.Bytes()
	x, wake := s.sym.idx, s.wake
	go func() {
		x.Update(rel, data)
		if wake != nil {
			wake()
		}
	}()
}

// openSymbols is the command: the symbol list of the project.
func (s *state) openSymbols() {
	p := &s.pal
	if p.open && p.syms {
		s.closePalette()
		return
	}
	if s.symIndex() == nil {
		s.status = s.tr.T("sym_no_project")
		return
	}
	s.closeMenus()
	p.open, p.files, p.focus = true, false, true
	p.refMode, p.syms = false, true
	p.ed.SetText("")
	p.query, p.sel, p.top = "", 0, 0
	s.refilter()
}

// refilterSymbols fills the palette with the symbols for the typed text. An
// empty text lists the symbols of the shown file; "@" before the text keeps to
// that file.
func (s *state) refilterSymbols() {
	p := &s.pal
	x := s.sym.idx
	if x == nil {
		return
	}
	s.sym.shownDone, _ = x.Done()
	s.sym.shownGen = x.Generation()
	cur := ""
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		cur = s.symRel(t.od.doc.Path)
	}
	q := p.query
	var hits []ide.SymHit
	switch {
	case strings.HasPrefix(q, "@"):
		q = q[1:]
		hits = x.Rank(q, palMax, func(f string) bool { return f == cur })
	case q == "" && cur != "":
		hits = x.FileSymbols(cur)
		if len(hits) > palMax {
			hits = hits[:palMax]
		}
	default:
		hits = x.Rank(q, palMax, nil)
	}
	p.items = p.items[:0]
	for _, h := range hits {
		p.items = append(p.items, palItem{title: h.Name, shortcut: s.symDetail(h), enabled: true, line: h.Line, col: h.Col, file: h.File})
	}
}

// symDetail is the right-hand text of a symbol row: its kind, what it is and
// where.
func (s *state) symDetail(h ide.SymHit) string {
	out := s.symKind(h.Kind)
	if h.Detail != "" {
		out += " " + cutText(h.Detail, 24)
	}
	return out + "  " + h.File + ":" + strconv.Itoa(h.Line+1)
}

// symKind is the translated name of a kind of symbol.
func (s *state) symKind(k symidx.Kind) string {
	switch k {
	case symidx.KindLabel:
		return s.tr.T("sym_kind_label")
	case symidx.KindConst:
		return s.tr.T("sym_kind_const")
	case symidx.KindMacro:
		return s.tr.T("sym_kind_macro")
	case symidx.KindFunc:
		return s.tr.T("sym_kind_func")
	case symidx.KindLine:
		return s.tr.T("sym_kind_line")
	case symidx.KindBlock:
		return s.tr.T("sym_kind_block")
	case symidx.KindVar:
		return s.tr.T("sym_kind_var")
	case symidx.KindType:
		return s.tr.T("sym_kind_type")
	}
	return ""
}

// indexComplete offers the symbols of the project for a C or Prog8 file: the
// functions, variables, constants and macros of the file and of the files it
// includes or imports. After "block." in Prog8 it offers the members of the
// block. It is the completion of Prog8 and the fallback of C when clangd and
// the header index have nothing. It reports whether a popup was opened.
func (s *state) indexComplete(od *openDoc, ed *view.Editor, auto bool) bool {
	lang := symidx.LangOf(od.doc.Path)
	if lang != symidx.LangC && lang != symidx.LangProg8 {
		return false
	}
	x := s.symIndex()
	rel := s.symRel(od.doc.Path)
	if x == nil || rel == "" {
		return false
	}
	if done, _ := x.Done(); !done {
		return false
	}
	buf := od.doc.Buf
	caret := ed.CaretOffset()
	anchor := ed.WordStart(caret)
	prefix := string(buf.Slice(anchor, caret, nil))
	var items []view.CompletionItem
	add := func(h ide.SymHit) {
		detail := s.symKind(h.Kind) + " · " + h.File
		if h.Detail != "" && h.Detail != "declaration" && h.Kind != symidx.KindFunc && h.Kind != symidx.KindVar {
			detail = h.Detail + " · " + h.File
		}
		items = append(items, view.CompletionItem{Label: h.Name, Detail: detail, Insert: h.Name})
	}
	if lang == symidx.LangProg8 && anchor > 0 && buf.ByteAt(anchor-1) == '.' {
		line, col := buf.LineOf(anchor - 1)
		text := buf.Line(line, nil)
		j := min(col, len(text))
		i := j
		for i > 0 && (text[i-1] == '_' || text[i-1] >= '0' && text[i-1] <= '9' || text[i-1] >= 'a' && text[i-1] <= 'z' || text[i-1] >= 'A' && text[i-1] <= 'Z') {
			i--
		}
		block := string(text[i:j])
		for _, h := range x.Symbols() {
			if h.Lang == symidx.LangProg8 && h.Detail == block && (h.Kind == symidx.KindFunc || h.Kind == symidx.KindVar) {
				add(h)
			}
		}
	} else if prefix != "" && (!auto || len(prefix) >= 2) {
		seen := map[string]bool{}
		for _, h := range append(x.FileSymbols(rel), x.Completions(rel, lang)...) {
			if h.Kind == symidx.KindLine || seen[h.Name] {
				continue
			}
			seen[h.Name] = true
			add(h)
		}
		if lang == symidx.LangProg8 {
			// the blocks are names too
			for _, h := range x.Symbols() {
				if h.Lang == symidx.LangProg8 && h.Kind == symidx.KindBlock && !seen[h.Name] {
					seen[h.Name] = true
					add(h)
				}
			}
		}
	}
	if len(items) == 0 {
		return false
	}
	ed.ShowCompletion(items, anchor)
	return ed.CompletionOpen()
}
