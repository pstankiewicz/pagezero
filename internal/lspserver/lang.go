package lspserver

import (
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/addrref"
	"pagezero/internal/i18n"
	"pagezero/internal/lang/basic"
	"pagezero/internal/langedit"
	"pagezero/internal/lsp"
	"pagezero/internal/machine"
	"pagezero/internal/memdoc"
	"pagezero/internal/symidx"
)

var (
	trOnce sync.Once
	trEN   *i18n.Localizer
)

// tf translates a message of the window into English.
func tf(id string, data map[string]any) string {
	trOnce.Do(func() { trEN, _ = i18n.New("en") })
	if trEN == nil {
		return id
	}
	return trEN.TF(id, data)
}

// provider is the language provider of a document (the one the editor of
// the window asks), made on first use; nil for a language without one.
func (s *Server) provider(d *doc) langedit.Provider {
	if d.prov == nil && d.lang != "" && !d.big {
		d.prov = langedit.For(d.lang, s.env(d))
	}
	return d.prov
}

func (s *Server) env(d *doc) langedit.Env {
	return langedit.Env{
		Suffix:    d.ext,
		Assembler: func() string { return d.pr.assemblerOf(d.rel) },
		CFolder:   func() bool { return d.hasC },
		Extra:     func() []langedit.Item { return s.projectItems(d) },
		Machine:   func() machine.Profile { return d.pr.machine() },
		Defines:   d.pr.defaultDefines,
		Tr:        tf,
	}
}

// projectItems are the symbols of the files a document includes and of the
// rest of its program, for completion; nil while the index is being built.
func (s *Server) projectItems(d *doc) []langedit.Item {
	x := s.indexNow(d.pr)
	if x == nil || d.rel == "" || d.lang == "" {
		return nil
	}
	hits := x.Completions(d.rel, d.lang)
	out := make([]langedit.Item, 0, len(hits))
	for _, h := range hits {
		detail := tf("sym_kind_"+h.Kind.String(), nil) + " · " + h.File
		if h.Detail != "" && h.Detail != "declaration" {
			detail = h.Detail + " · " + h.File
		}
		out = append(out, langedit.Item{Label: h.Name, Detail: detail, Insert: h.Name})
	}
	return out
}

// lookup resolves a request's document and position.
func (s *Server) lookup(p textDocumentPosition) (*doc, int) {
	d := s.docs[p.TextDocument.URI]
	if d == nil || d.big {
		return nil, 0
	}
	return d, d.t.idx.Offset(p.Position)
}

// ---- memory documentation ----

// memScan is the scan of a document for addresses, made again when the text
// changes.
type memScan struct {
	ver  uint64
	lang string
	doc  *addrref.Doc
	dia  *basic.Dialect
}

func memLang(lang string) string {
	switch lang {
	case symidx.LangAsm:
		return addrref.LangAsm
	case symidx.LangBasic:
		return addrref.LangBasic
	case symidx.LangSBasic:
		return addrref.LangSBasic
	}
	return ""
}

func (s *Server) memSet(d *doc) *memdoc.Set {
	if set, ok := memdoc.For(d.pr.machine().ID); ok {
		return set
	}
	return memdoc.Default()
}

// memRefs finds the addresses the text at an offset refers to.
func (s *Server) memRefs(d *doc, off int) []addrref.Ref {
	lang := memLang(d.lang)
	if lang == "" {
		return nil
	}
	prof := d.pr.machine()
	if d.mem == nil || d.mem.ver != d.t.ver {
		var dia *basic.Dialect
		if lang == addrref.LangBasic {
			dia = basic.ResolveDialect([]byte(d.t.s[:min(len(d.t.s), 2000)]), basic.DialectForMachine(d.path, prof))
		}
		d.mem = &memScan{ver: d.t.ver, lang: lang, dia: dia, doc: addrref.ScanFor(lang, dia, &prof, d.t)}
	}
	if d.mem.dia.IsMachine() && d.mem.dia.Machine().ID != prof.ID {
		return nil // the BASIC of another machine: this machine's documentation is not its
	}
	set := s.memSet(d)
	env := addrref.Env{
		CodeName: func(name string, fold bool) []int {
			hits := set.ByNameExact(name)
			if fold {
				hits = set.ByName(name)
			}
			out := make([]int, 0, len(hits))
			for _, h := range hits {
				out = append(out, int(h.Addr()))
			}
			return out
		},
		Symbol: func(name string) (addrref.SymInfo, bool) {
			if a := s.analyse(d); a != nil && a.snap != nil {
				if sym, ok := a.snap.Symbol(name); ok {
					return addrref.SymInfo{Value: sym.Value, Label: sym.Label}, true
				}
			}
			return addrref.SymInfo{}, false
		},
	}
	return d.mem.doc.Resolve(d.t, off, env, d.mem.dia)
}

// memHover is the documentation of the address at an offset, as the hover of
// the window shows it: strong references only (an operand, a POKE argument).
func (s *Server) memHover(d *doc, off int) (md string, start, end int, ok bool) {
	for _, r := range s.memRefs(d, off) {
		if !r.Known || !r.Strong || r.Label || r.Via == addrref.ViaField {
			continue
		}
		set := s.memSet(d)
		md = set.Markdown(set.Cell(uint16(r.Addr)), memdoc.Options{Lang: "en", L: memdoc.Labels{Tr: tf}, Compact: true})
		switch r.Part {
		case addrref.PartLo:
			md = "*" + tf("mem_part_lo", nil) + "*\n\n" + md
		case addrref.PartHi:
			md = "*" + tf("mem_part_hi", nil) + "*\n\n" + md
		}
		return md, r.Start, r.End, true
	}
	return "", 0, 0, false
}

// ---- helpers shared by the requests ----

// wordAt reads the name at an offset.
func wordAt(d *doc, off int) string {
	line, col := d.t.LineOf(off)
	return symidx.WordAt(d.t.Line(line, nil), col, d.lang == symidx.LangAsm)
}

// absOf is the absolute path of a project-relative file.
func absOf(pr *proj, rel string) string { return filepath.Join(pr.root, filepath.FromSlash(rel)) }

// uriOf is the URI the client knows a file by: the one of its open
// document, else one made from the path.
func (s *Server) uriOf(abs string) string {
	if d := s.paths[pathKey(abs)]; d != nil {
		return d.uri
	}
	return pathToURI(abs)
}

// locAt makes the location of a name at a 0-based line and byte column of a
// project file. texts caches the files read for the columns.
func (s *Server) locAt(pr *proj, rel string, line, col, n int, texts map[string]*text) location {
	abs := absOf(pr, rel)
	t, ok := texts[abs]
	if !ok {
		t = s.textOf(abs)
		texts[abs] = t
	}
	if t == nil {
		return location{URI: s.uriOf(abs), Range: lsp.Range{Start: lsp.Position{Line: line, Character: col}, End: lsp.Position{Line: line, Character: col + n}}}
	}
	return location{URI: s.uriOf(abs), Range: t.colRange(line, col, col+n)}
}

// tokenLen is the length in bytes of the name or number that starts at col.
func tokenLen(line string, col int) int {
	if col < 0 || col >= len(line) {
		return 1
	}
	e := identEnd(line, col)
	if e < len(line) && (line[e] == '$' || line[e] == '%') {
		e++ // a BASIC type suffix
	}
	return e - col
}

func lower(s string) string { return strings.ToLower(s) }

func itoa(n int) string { return strconv.Itoa(n) }

func hex4(n int) string {
	const digits = "0123456789ABCDEF"
	n &= 0xFFFF
	return string([]byte{digits[n>>12], digits[n>>8&15], digits[n>>4&15], digits[n&15]})
}
