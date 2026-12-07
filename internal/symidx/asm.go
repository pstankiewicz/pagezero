package symidx

import (
	"strings"

	"pagezero/internal/lang/asm"
)

// includeWords are the directives that read another source, lower case.
var includeWords = map[string]bool{
	".include": true, ".binclude": true, "!source": true, "!src": true,
	"include": true, "#import": true, "#importonce": false, ".import": true,
	".incbin": false,
}

// macroWords start a macro definition whose name follows.
var macroWords = map[string]Kind{
	".macro": KindMacro, "!macro": KindMacro, "macro": KindMacro, "mac": KindMacro,
	".function": KindFunc, ".proc": KindFunc, ".namespace": KindFunc,
	".struct": KindType, ".enum": KindType, ".union": KindType,
	"#define": KindConst,
}

func scanAsm(s *scanner, src []byte) {
	var rows []string
	lines(src, func(_ int, row string) { rows = append(rows, row) })
	p := asm.ParseRows(rows)
	for i := range p.Lines {
		ln := &p.Lines[i]
		row := rows[i]
		scanAsmIncludes(s, row)
		switch {
		case ln.Constant != nil:
			if ln.Label != nil {
				s.add(strings.TrimRight(ln.Label.Text, ":"), KindConst, i, ln.Label.Start, "= "+ln.Constant[1])
			}
		case ln.Label != nil:
			name := strings.TrimRight(ln.Label.Text, ":")
			if name == "" || name[0] == '@' || name[0] == '.' && ln.Directive == nil && len(name) > 1 {
				// cheap local labels belong to the routine above them
				continue
			}
			kind := KindLabel
			if ln.Directive != nil {
				// 64tass: "name .macro"
				if k, ok := macroWords[strings.ToLower(ln.Directive.Text)]; ok {
					kind = k
				}
			}
			s.add(name, kind, i, ln.Label.Start, "")
		}
		if ln.Directive != nil && ln.Label == nil {
			if k, ok := macroWords[strings.ToLower(ln.Directive.Text)]; ok {
				args := strings.TrimSpace(ln.Args)
				if e := ident(args, 0); e > 0 {
					col := strings.Index(row, args)
					s.add(args[:e], k, i, max(col, 0), "")
				}
			}
		}
	}
}

// scanAsmIncludes finds an include directive on a line: the first or second
// word is the directive (a label may come first), and the first quoted text
// is the file.
func scanAsmIncludes(s *scanner, row string) {
	if len(row) == 0 || !strings.ContainsAny(row, "\"'") {
		return
	}
	i := skipSpace(row, 0)
	words := 0
	for words < 3 && i < len(row) {
		j := i
		for j < len(row) && row[j] != ' ' && row[j] != '\t' && row[j] != '"' && row[j] != '\'' {
			j++
		}
		w := strings.ToLower(row[i:j])
		w = strings.TrimSuffix(w, ":")
		if includeWords[w] {
			rest := row[j:]
			if w == ".import" && !strings.HasPrefix(strings.TrimSpace(strings.ToLower(rest)), "source") {
				return // ca65 ".import symbol" and KickAssembler ".import text" are not sources
			}
			if name, ok := quoted(rest); ok {
				s.include(name)
			}
			return
		}
		if j < len(row) && (row[j] == '"' || row[j] == '\'') || w == "" {
			return
		}
		i = skipSpace(row, j)
		words++
	}
}
