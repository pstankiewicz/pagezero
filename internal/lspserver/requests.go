package lspserver

import (
	"encoding/json"
	"errors"
	"strings"

	"pagezero/internal/ide"
	"pagezero/internal/langedit"
	"pagezero/internal/lsp"
	"pagezero/internal/m6502"
	"pagezero/internal/symidx"
)

// ---- hover ----

func (s *Server) hoverReq(raw json.RawMessage) (any, *rpcError) {
	var p textDocumentPosition
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d, off := s.lookup(p)
	if d == nil {
		return nil, nil
	}
	hover := func(md string, a, b int) any {
		r := d.t.rng(a, b)
		return hoverResult{Contents: markupContent{Kind: "markdown", Value: md}, Range: &r}
	}
	if md, a, b, ok := s.memHover(d, off); ok {
		return hover(md, a, b), nil
	}
	if pv := s.provider(d); pv != nil {
		if h, ok := pv.Hover(d.t, off); ok && h.Markdown != "" {
			return hover(h.Markdown, h.Start, h.End), nil
		}
	}
	return nil, nil
}

// ---- definition and references ----

func (s *Server) definitionReq(raw json.RawMessage) (any, *rpcError) {
	var p textDocumentPosition
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d, off := s.lookup(p)
	if d == nil {
		return nil, nil
	}
	line, _ := d.t.LineOf(off)
	if pv := s.provider(d); pv != nil {
		loc, why := pv.Definition(d.t, off)
		if why == langedit.ReasonNone {
			n := tokenLen(d.t.lineString(loc.Line), loc.Col)
			return []location{{URI: d.uri, Range: d.t.colRange(loc.Line, loc.Col, loc.Col+n)}}, nil
		}
	}
	// The project: the files this one includes first, then its program, then
	// anywhere.
	if d.lang == "" || d.lang == symidx.LangBasic || d.rel == "" {
		return nil, nil
	}
	word := wordAt(d, off)
	x := s.readyIndex(d.pr)
	if word == "" || x == nil {
		return nil, nil
	}
	hits := x.Definitions(d.rel, d.lang, word)
	if len(hits) > 1 { // the definition the cursor is on is no answer
		var rest []ide.SymHit
		for _, h := range hits {
			if !sameRel(h.File, d.rel) || h.Line != line {
				rest = append(rest, h)
			}
		}
		if len(rest) > 0 {
			hits = rest
		}
	}
	texts := map[string]*text{}
	out := make([]location, 0, len(hits))
	for _, h := range hits {
		out = append(out, s.locAt(d.pr, h.File, h.Line, h.Col, len(h.Name), texts))
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func (s *Server) referencesReq(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		textDocumentPosition
		Context struct {
			IncludeDeclaration *bool `json:"includeDeclaration"`
		} `json:"context"`
	}
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d, off := s.lookup(p.textDocumentPosition)
	if d == nil {
		return nil, nil
	}
	pv := s.provider(d)
	word := wordAt(d, off)
	texts := map[string]*text{}
	// Assembly (and the other languages with includes): every file of the
	// program, when there is more than one; else the language's own search.
	if d.lang != "" && d.lang != symidx.LangBasic && word != "" && d.rel != "" {
		if x := s.readyIndex(d.pr); x != nil {
			files := x.Component(d.rel)
			if len(files) > 1 || pv == nil {
				srcs := s.sources(d.pr, files)
				refs, _ := ide.FindWordRefs(d.pr.root, srcs, word, d.lang)
				out := make([]location, 0, len(refs))
				for _, r := range refs {
					out = append(out, s.locAt(d.pr, r.File, r.Line, r.Col, len(word), texts))
				}
				return out, nil
			}
		}
	}
	if pv == nil {
		return nil, nil
	}
	refs, _, why := pv.References(d.t, off)
	if why != langedit.ReasonNone {
		return []location{}, nil
	}
	out := make([]location, 0, len(refs))
	for _, r := range refs {
		out = append(out, location{URI: d.uri, Range: d.t.colRange(r.Line, r.Col, r.Col+tokenLen(d.t.lineString(r.Line), r.Col))})
	}
	if p.Context.IncludeDeclaration == nil || *p.Context.IncludeDeclaration {
		// The provider lists the uses; the definition belongs to the answer.
		if loc, why := pv.Definition(d.t, off); why == langedit.ReasonNone {
			rg := d.t.colRange(loc.Line, loc.Col, loc.Col+tokenLen(d.t.lineString(loc.Line), loc.Col))
			have := false
			for _, o := range out {
				have = have || o.Range == rg
			}
			if !have {
				out = append(out, location{URI: d.uri, Range: rg})
			}
		}
	}
	return out, nil
}

// sources lists project files as rename and reference searches read them:
// the text of an open document stands in for its file.
func (s *Server) sources(pr *proj, files []string) []ide.RefSource {
	open := map[string][]byte{}
	for _, d := range s.docs {
		if d.pr == pr && d.rel != "" && !d.big && len(d.t.s) <= symidx.MaxFileBytes {
			open[strings.ToLower(d.rel)] = d.t.Bytes()
		}
	}
	srcs := make([]ide.RefSource, 0, len(files))
	for _, f := range files {
		srcs = append(srcs, ide.RefSource{Rel: f, Data: open[strings.ToLower(f)]})
	}
	return srcs
}

// ---- rename ----

// renamePlan checks and plans the rename of the name at an offset with the
// rules of the window; new "" only checks. The error text says what to do.
func (s *Server) renamePlan(d *doc, off int, newName string) (*ide.RenamePlan, string, *rpcError) {
	basicRename := false
	if d.lang == symidx.LangBasic && len(d.t.s) <= symidx.MaxFileBytes {
		_, basicRename = ide.BasicRenameDialect(d.rel, d.t.Bytes(), d.pr.machine())
	}
	word := wordAt(d, off)
	switch {
	case !ide.RenameSupported(d.lang) && !basicRename:
		if d.lang == symidx.LangBasic {
			return nil, "", failed(tf("rename_err_basic_dialect", nil))
		}
		return nil, "", failed(tf("rename_err_lang", nil))
	case word == "" && !basicRename:
		return nil, "", failed(tf("rename_no_name", nil))
	case d.rel == "" || d.pr.err != nil:
		return nil, "", failed("Rename needs the file to be in the folder of a PageZero project (pagezero.toml) or next to the files it includes.")
	}
	x := s.readyIndex(d.pr)
	if x == nil {
		return nil, "", failed(tf("palette_indexing", nil))
	}
	files := x.Component(d.rel)
	if d.lang == symidx.LangBasic {
		// BASIC has no includes: every BASIC file, the one of the cursor first.
		files = []string{d.rel}
		for _, f := range x.FilesOfLang(d.lang) {
			if !sameRel(f, d.rel) {
				files = append(files, f)
			}
		}
	}
	srcs := s.sources(d.pr, files)
	var plan *ide.RenamePlan
	var err error
	if d.lang == symidx.LangBasic {
		plan, err = ide.PlanBasicRename(x, srcs, d.rel, d.pr.machine(), off, newName)
	} else {
		line, _ := d.t.LineOf(off)
		plan, err = ide.PlanRenameAt(x, srcs, d.rel, d.lang, word, newName, line)
	}
	if err != nil {
		return nil, word, failed(renameRefusal(err, word, newName))
	}
	return plan, word, nil
}

// renameRefusal is the message for a refused rename.
func renameRefusal(err error, old, new string) string {
	a := map[string]any{"Name": old, "New": new, "Max": ide.MaxWordRefs}
	for _, c := range []struct {
		e   error
		key string
	}{
		{ide.ErrRenameDialect, "rename_err_basic_dialect"}, {ide.ErrRenameReserved, "rename_err_basic_reserved"},
		{ide.ErrRenameKeyword, "rename_err_basic_keyword"}, {ide.ErrRenameSigChars, "rename_err_basic_sigchars"},
		{ide.ErrRenameUnsure, "rename_err_basic_unsure"}, {ide.ErrRenameMerges, "rename_err_basic_merges"},
		{ide.ErrRenameLang, "rename_err_lang"}, {ide.ErrRenameLocal, "rename_err_local"},
		{ide.ErrRenameScope, "rename_err_scope"}, {ide.ErrRenameUnknown, "rename_err_unknown"},
		{ide.ErrRenameAmbiguous, "rename_err_ambiguous"}, {ide.ErrRenameBadName, "rename_err_badname"},
		{ide.ErrRenameExists, "rename_err_exists"}, {ide.ErrRenameSame, "rename_err_same"},
		{ide.ErrRenameTooMany, "rename_err_toomany"}, {ide.ErrRenameQualified, "rename_err_qualified"},
	} {
		if errors.Is(err, c.e) {
			return tf(c.key, a)
		}
	}
	return tf("rename_err_failed", nil)
}

func (s *Server) prepareRenameReq(raw json.RawMessage) (any, *rpcError) {
	var p textDocumentPosition
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d, off := s.lookup(p)
	if d == nil {
		return nil, failed("The document is not open.")
	}
	plan, word, e := s.renamePlan(d, off, "")
	if e != nil {
		return nil, e
	}
	// The range to edit: the name under the cursor (for BASIC the use of the
	// variable at the cursor, which may be spelled as an alias).
	if spans, ok := plan.Spans(d.rel, d.t.Bytes()); ok {
		for _, sp := range spans {
			if sp[0] <= off && off <= sp[1] {
				return map[string]any{"range": d.t.rng(sp[0], sp[1]), "placeholder": d.t.s[sp[0]:sp[1]]}, nil
			}
		}
	}
	line, col := d.t.LineOf(off)
	l := d.t.lineString(line)
	a := col
	for a > 0 && a <= len(l) && isNameByte(l[a-1]) {
		a--
	}
	return map[string]any{"range": d.t.colRange(line, a, a+len(word)), "placeholder": word}, nil
}

func isNameByte(c byte) bool {
	return c == '_' || c == '.' || c == '@' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func (s *Server) renameReq(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		textDocumentPosition
		NewName string `json:"newName"`
	}
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d, off := s.lookup(p.textDocumentPosition)
	if d == nil {
		return nil, failed("The document is not open.")
	}
	if p.NewName == "" || len(p.NewName) > 200 {
		return nil, &rpcError{Code: codeInvalidParams, Message: tf("rename_err_badname", map[string]any{"New": p.NewName})}
	}
	plan, _, e := s.renamePlan(d, off, p.NewName)
	if e != nil {
		return nil, e
	}
	edit := workspaceEdit{Changes: map[string][]textEdit{}}
	for _, f := range plan.Files {
		abs := absOf(d.pr, f)
		var t *text
		if od := s.paths[pathKey(abs)]; od != nil && od.pr == d.pr && !od.big {
			t = od.t
		} else {
			t = s.textOf(abs)
		}
		if t == nil {
			return nil, failed("The file " + f + " cannot be read, so nothing was renamed.")
		}
		spans, ok := plan.Spans(f, t.Bytes())
		if !ok {
			return nil, failed("The file " + f + " changed while the rename was planned. Try again.")
		}
		edits := make([]textEdit, 0, len(spans))
		for _, sp := range spans {
			edits = append(edits, textEdit{Range: t.rng(sp[0], sp[1]), NewText: plan.New})
		}
		edit.Changes[s.uriOf(abs)] = edits
	}
	return edit, nil
}

// ---- outline and workspace symbols ----

// Kinds of the protocol's SymbolKind.
const (
	kindNamespace = 3
	kindFunction  = 12
	kindVariable  = 13
	kindConstant  = 14
	kindNumber    = 16
	kindStruct    = 23
)

func symbolKind(k symidx.Kind) int {
	switch k {
	case symidx.KindConst:
		return kindConstant
	case symidx.KindLine:
		return kindNumber
	case symidx.KindBlock:
		return kindNamespace
	case symidx.KindVar:
		return kindVariable
	case symidx.KindType:
		return kindStruct
	}
	return kindFunction
}

func (s *Server) documentSymbolReq(raw json.RawMessage) (any, *rpcError) {
	var p uriParams
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d := s.docs[p.TextDocument.URI]
	if d == nil || d.big || d.lang == "" {
		return []documentSymbol{}, nil
	}
	name := d.path
	if symidx.LangOf(name) != d.lang {
		name = "x" + map[string]string{symidx.LangAsm: ".asm", symidx.LangBasic: ".bas", symidx.LangSBasic: ".sbas"}[d.lang]
	}
	info := symidx.Scan(name, d.t.Bytes())
	out := []documentSymbol{}
	if info == nil {
		return out, nil
	}
	for _, sy := range info.Syms {
		if sy.Line >= d.t.Lines() {
			continue
		}
		l := d.t.lineString(sy.Line)
		out = append(out, documentSymbol{
			Name: sy.Name, Detail: sy.Detail, Kind: symbolKind(sy.Kind),
			Range:          d.t.colRange(sy.Line, 0, len(l)),
			SelectionRange: d.t.colRange(sy.Line, sy.Col, sy.Col+len(sy.Name)),
		})
	}
	return out, nil
}

func (s *Server) workspaceSymbolReq(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		Query string `json:"query"`
	}
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	if len(p.Query) > 200 {
		p.Query = p.Query[:200]
	}
	out := []symbolInformation{}
	texts := map[string]*text{}
	for _, pr := range s.projs {
		if !pr.hasProject() {
			continue
		}
		x := s.readyIndex(pr)
		if x == nil {
			continue
		}
		for _, h := range x.Rank(p.Query, 100, nil) {
			out = append(out, symbolInformation{Name: h.Name, Kind: symbolKind(h.Kind), ContainerName: h.File,
				Location: s.locAt(pr, h.File, h.Line, h.Col, len(h.Name), texts)})
			if len(out) >= 200 {
				return out, nil
			}
		}
	}
	return out, nil
}

// ---- completion ----

// Kinds of the protocol's CompletionItemKind.
const (
	complVariable = 6
	complKeyword  = 14
)

func (s *Server) completionReq(raw json.RawMessage) (any, *rpcError) {
	var p textDocumentPosition
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	d, off := s.lookup(p)
	if d == nil {
		return []completionItem{}, nil
	}
	pv := s.provider(d)
	if pv == nil {
		return []completionItem{}, nil
	}
	s.readyIndex(d.pr) // the project's names are part of the answer
	c, ok := pv.Complete(d.t, off)
	if !ok || c.Anchor < 0 || c.Anchor > off {
		return []completionItem{}, nil
	}
	rng := d.t.rng(c.Anchor, off)
	out := make([]completionItem, 0, len(c.Items))
	for _, it := range c.Items {
		if len(out) >= maxCompletion {
			break
		}
		text := it.Insert
		if text == "" {
			text = it.Label
		}
		kind := complVariable
		if m6502.IsMnemonic(lower(it.Label)) || strings.HasPrefix(it.Label, "!") || strings.HasPrefix(it.Label, ".") && it.Detail != "" && !strings.Contains(it.Detail, " · ") {
			kind = complKeyword
		}
		out = append(out, completionItem{Label: it.Label, Kind: kind, Detail: it.Detail, TextEdit: &textEdit{Range: rng, NewText: text}})
	}
	return map[string]any{"isIncomplete": false, "items": out}, nil
}

// ---- inlay hints ----

const (
	maxHintLines   = 3000
	cyclesParseMax = 50_000
)

func (s *Server) inlayHintReq(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		TextDocument textDocumentID `json:"textDocument"`
		Range        lsp.Range      `json:"range"`
	}
	if e := decode(raw, &p); e != nil {
		return nil, e
	}
	out := []inlayHint{}
	d := s.docs[p.TextDocument.URI]
	if d == nil || d.big || d.lang != symidx.LangAsm || !s.opts.InlayHints {
		return out, nil
	}
	a := s.analyse(d)
	var tp langedit.Tipper
	if a == nil || a.snap == nil || a.snap.TooBig {
		a = nil
		if len(d.t.s) <= cyclesParseMax {
			tp, _ = s.provider(d).(langedit.Tipper)
		}
	}
	first := max(p.Range.Start.Line, 0)
	last := min(p.Range.End.Line, d.t.Lines()-1)
	for line := first; line <= last && line-first < maxHintLines; line++ {
		label, tip := "", ""
		if a != nil {
			c := a.snap.Cell(d.rel, line)
			if !c.OK {
				continue
			}
			if c.Cycles > 0 {
				label = m6502.CyclesString(c.Cycles)
				if c.Plus {
					label += "+"
				}
				label += " cyc, " + itoa(c.Bytes) + " B"
			} else if c.Bytes > 0 {
				label = itoa(c.Bytes) + " B"
			}
			tip = "$" + hex4(c.Addr)
		} else if tp != nil {
			t, ok := tp.Cycles(d.t, line)
			if !ok {
				continue
			}
			label = t.Text + " cyc, " + itoa(t.Size) + " B"
		}
		if label == "" {
			continue
		}
		_, e := d.t.lineSpan(line)
		out = append(out, inlayHint{Position: d.t.pos(e), Label: label, PaddingLeft: true, Tooltip: tip})
	}
	return out, nil
}
