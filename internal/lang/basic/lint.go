package basic

import (
	"fmt"
	"sort"
	"strings"
)

// Codes of the checks Lint makes. They are stable, like the codes of
// Tokenize.
const (
	CodeTarget       = "target"          // GOTO, GOSUB, THEN, RUN or LIST names a line that does not exist
	CodeSameVariable = "same-variable"   // names that BASIC V2 sees as one variable
	CodeKeywordName  = "keyword-in-name" // a keyword hides inside a name (FORT is FOR T)
	CodeCapitals     = "capitals"        // a keyword in capitals, which are shifted characters in petcat text
	CodeDialectWord  = "dialect-word"    // a word of Simons' BASIC or TSB in a program that is BASIC V2
	maxStatementTok  = 0xa2              // the tokens $80-$A2 are statements
	tokenFor         = 0x81              // FOR
	tokenFn          = 0xa5              // FN
	tokenIf          = 0x8b              // IF
	maxLintLineBytes = 1 << 20           // longer lines are not checked
)

// Lint makes the checks that go beyond what petcat does: line references
// that lead nowhere, names that are one variable to BASIC V2 (only the first
// two letters count), keywords found inside names (FORT is FOR T, TOTAL is
// TO TAL) and keywords written in capitals. It never changes the program.
// Lines, columns and the line ends are those of Tokenize, so the caller can
// show the result next to Tokenize's diagnostics. It is linear in the size of
// src.
func Lint(src []byte) []Diagnostic { return LintDialect(src, nil) }

// LintDialect is Lint for a program in a dialect (nil is BASIC V2); a
// #dialect directive in src overrides def. The words of the dialect count as
// keywords, and a program that is BASIC V2 gets a warning for a word of
// Simons' BASIC or TSB used as a command.
func LintDialect(src []byte, def *Dialect) []Diagnostic {
	d := ResolveDialect(src, def)
	type fileLine struct {
		line, start int // 0-based line, column of the text after the number
		text        []byte
		kws         []kwSpan
		targets     []target
	}
	var (
		lines   []fileLine
		numbers = map[int]bool{}
		srcLine = -1
		vars    []lintVar
		out     []Diagnostic
	)
	for pos := 0; pos <= len(src); {
		end := pos
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		srcLine++
		text := src[pos:end]
		if end < len(src) && src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n' {
			end++
		}
		pos = end + 1
		if len(text) == 0 || text[0] == ';' || len(text) > maxLintLineBytes {
			continue
		}
		num, numbered, rest := parseLineNumber(text)
		if !numbered || len(rest) == 0 {
			continue
		}
		start := len(text) - len(rest)
		fl := fileLine{line: srcLine, start: start, text: text}
		var ld lineDiags
		targetHook := collectTargets(text, &fl.targets)
		tokenizeBody(d, nil, rest, start, &ld, func(tok uint16, s, e int) {
			fl.kws = append(fl.kws, kwSpan{tok, s, e})
			targetHook(tok, s, e)
		})
		numbers[num] = true
		lines = append(lines, fl)
	}
	for _, fl := range lines {
		for _, t := range fl.targets {
			if !numbers[t.number] {
				out = append(out, Diagnostic{Line: fl.line, Col: t.start, End: t.end, Severity: Warning, Code: CodeTarget,
					Message: fmt.Sprintf("there is no line %d", t.number)})
			}
		}
		sc := scanLine(fl.text, fl.start, fl.kws)
		if d.IsV2() {
			out = append(out, dialectWords(fl.line, fl.text, fl.start, sc)...)
		}
		for _, v := range sc.vars {
			v.line = fl.line
			vars = append(vars, v)
		}
		out = append(out, keywordsInNames(fl.line, fl.text, sc)...)
		out = append(out, capitals(d, fl.line, fl.text, fl.start, sc)...)
	}
	out = append(out, sameVariables(vars)...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}

type kwSpan struct {
	tok  uint16
	s, e int // columns in the source line
}

type lintVar struct {
	line, s, e int
	name       string // upper case, as written: SCORE$
	key        string // what BASIC stores: SC$
	array      bool
}

// lineScan is what one pass over the text of a line finds.
type lineScan struct {
	vars    []lintVar
	kws     []kwSpan
	startAt map[int]bool // keyword column -> it starts a statement
	stmtOf  map[int]int  // keyword column -> its statement
	stmts   []map[uint16]bool
	covered []bool // columns inside strings, REM and DATA
}

func isLowerLetter(c byte) bool { return c >= 'a' && c <= 'z' }
func isDigitByte(c byte) bool   { return c >= '0' && c <= '9' }

// scanLine finds the variables of a line and the statement each keyword is
// in. start is the column where the text after the line number begins.
func scanLine(text []byte, start int, kws []kwSpan) *lineScan {
	sc := &lineScan{kws: kws, startAt: map[int]bool{}, stmtOf: map[int]int{},
		stmts: []map[uint16]bool{{}}, covered: make([]bool, len(text)+1)}
	at := map[int]kwSpan{}
	for _, k := range kws {
		at[k.s] = k
	}
	cover := func(a, b int) {
		for i := a; i < b && i < len(text); i++ {
			sc.covered[i] = true
		}
	}
	atStart := true
	prevFn := false
	for i := start; i < len(text); {
		if k, ok := at[i]; ok {
			sc.startAt[k.s] = atStart
			sc.stmtOf[k.s] = len(sc.stmts) - 1
			sc.stmts[len(sc.stmts)-1][k.tok] = true
			atStart = k.tok == tokenThen
			prevFn = k.tok == tokenFn
			i = k.e
			switch k.tok {
			case tokenRem:
				cover(i, len(text))
				return sc
			case tokenData:
				j := i
				quote := false
				for j < len(text) && (quote || text[j] != ':') {
					if text[j] == '"' {
						quote = !quote
					}
					j++
				}
				cover(i, j)
				i = j
			}
			continue
		}
		c := text[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(text) && text[j] != '"' {
				j++
			}
			if j < len(text) {
				j++
			}
			cover(i, j)
			i = j
			atStart, prevFn = false, false
		case c == ':':
			sc.stmts = append(sc.stmts, map[uint16]bool{})
			atStart, prevFn = true, false
			i++
		case c == ' ' || c == '\t':
			i++
		case isLowerLetter(c):
			j := i + 1
			for j < len(text) && (isLowerLetter(text[j]) || isDigitByte(text[j])) {
				if _, kw := at[j]; kw {
					break
				}
				j++
			}
			if j < len(text) && (text[j] == '$' || text[j] == '%') {
				if _, kw := at[j]; !kw {
					j++
				}
			}
			if !prevFn {
				name := strings.ToUpper(string(text[i:j]))
				suffix := ""
				stem := name
				if n := len(name); name[n-1] == '$' || name[n-1] == '%' {
					suffix, stem = name[n-1:], name[:n-1]
				}
				if len(stem) > 2 {
					stem = stem[:2]
				}
				sc.vars = append(sc.vars, lintVar{s: i, e: j, name: name, key: stem + suffix,
					array: j < len(text) && text[j] == '('})
			}
			prevFn, atStart = false, false
			i = j
		case isDigitByte(c) || c == '.':
			j := i + 1
			for j < len(text) && (isDigitByte(text[j]) || text[j] == '.' || text[j] == 'e') {
				j++
			}
			i, atStart, prevFn = j, false, false
		default:
			i++
			atStart, prevFn = false, false
		}
	}
	return sc
}

func sameVariables(vars []lintVar) []Diagnostic {
	type group struct {
		key   string
		array bool
	}
	groups := map[group]map[string]lintVar{}
	var order []group
	for _, v := range vars {
		g := group{v.key, v.array}
		if groups[g] == nil {
			groups[g] = map[string]lintVar{}
			order = append(order, g)
		}
		if _, ok := groups[g][v.name]; !ok {
			groups[g][v.name] = v
		}
	}
	var out []Diagnostic
	for _, g := range order {
		names := groups[g]
		if len(names) < 2 {
			continue
		}
		all := make([]string, 0, len(names))
		for n := range names {
			all = append(all, n)
		}
		sort.Strings(all)
		kind := "variable"
		if g.array {
			kind = "array"
		}
		for _, n := range all {
			v := names[n]
			// at most four others are named, so many names of one pair of
			// letters stay linear
			var others []string
			for _, o := range all {
				if o != n {
					others = append(others, o)
					if len(others) == 4 {
						break
					}
				}
			}
			list := strings.Join(others, ", ")
			if len(all)-1 > len(others) {
				list += ", ..."
			}
			out = append(out, Diagnostic{Line: v.line, Col: v.s, End: v.e, Severity: Warning, Code: CodeSameVariable,
				Message: fmt.Sprintf("%s and %s are the same %s %s: BASIC V2 only tells names apart by their first two letters",
					n, list, kind, g.key)})
		}
	}
	return out
}

// keywordsInNames flags a word written without spaces that the C64 splits
// around a keyword where that reads wrong: a name of two or more letters
// touches the keyword (SCORE is SC OR E), the word is used like a variable
// (FORT=1 without a TO, DONE$), or a statement keyword lands in the middle
// of a statement (X=FORT+1).
func keywordsInNames(line int, text []byte, sc *lineScan) []Diagnostic {
	var out []Diagnostic
	n := len(text)
	for i := 0; i < n; {
		if sc.covered[i] || !isLowerLetter(text[i]) {
			i++
			continue
		}
		a := i
		for i < n && !sc.covered[i] && (isLowerLetter(text[i]) || isDigitByte(text[i])) {
			i++
		}
		b := i
		// a word of 80 letters cannot be in a line a C64 accepts (250 bytes
		// at most); skipping it keeps the pair loop below bounded
		if b-a < 3 || b-a > 80 {
			continue
		}
		type piece struct{ s, e int }
		var inside []piece
		var kws []kwSpan
		var names []lintVar
		// kws and vars are in column order: look only at the word's own
		// stretch, so a line of many words stays linear
		for k := sort.Search(len(sc.kws), func(k int) bool { return sc.kws[k].s >= a }); k < len(sc.kws) && sc.kws[k].s < b; k++ {
			kws = append(kws, sc.kws[k])
		}
		for k := sort.Search(len(sc.vars), func(k int) bool { return sc.vars[k].s >= a }); k < len(sc.vars) && sc.vars[k].s < b; k++ {
			names = append(names, sc.vars[k])
		}
		if len(kws) == 0 || len(names) == 0 {
			continue
		}
		for k := range kws {
			inside = append(inside, piece{kws[k].s, kws[k].e})
		}
		for _, v := range names {
			inside = append(inside, piece{v.s, v.e})
		}
		sort.Slice(inside, func(x, y int) bool { return inside[x].s < inside[y].s })
		bad := false
		for _, kw := range kws {
			for _, v := range names {
				if v.e-v.s >= 2 && (v.e == kw.s || v.s == kw.e) {
					bad = true
				}
			}
		}
		first := kws[0]
		toks := sc.stmts[sc.stmtOf[first.s]]
		spelled := strings.ToLower(string(text[first.s:first.e]))
		if !bad && first.s == a && b < n && strings.IndexByte("=$%(", text[b]) >= 0 {
			bad = !((first.tok == tokenFor && toks[tokenTo]) || (first.tok == tokenIf && toks[tokenThen]) ||
				strings.HasSuffix(spelled, "(") || strings.HasSuffix(spelled, "$"))
		}
		if !bad {
			for _, kw := range kws {
				if kw.tok <= maxStatementTok && kw.tok != tokenGoto && kw.tok != tokenGosub && !sc.startAt[kw.s] {
					bad = true
				}
			}
		}
		if bad {
			parts := make([]string, len(inside))
			for k, p := range inside {
				parts[k] = strings.ToUpper(string(text[p.s:p.e]))
			}
			out = append(out, Diagnostic{Line: line, Col: a, End: b, Severity: Warning, Code: CodeKeywordName,
				Message: fmt.Sprintf("%s reads as %s: BASIC V2 finds keywords inside names; rename it or put spaces in",
					strings.ToUpper(string(text[a:b])), strings.Join(parts, " "))})
		}
	}
	return out
}

// capitals flags keywords written in capitals (PRINT): capitals are shifted
// characters in petcat's text form, so the C64 sees no keyword.
func capitals(d *Dialect, line int, text []byte, start int, sc *lineScan) []Diagnostic {
	var out []Diagnostic
	n := len(text)
	for i := start; i < n; {
		if sc.covered[i] || text[i] < 'A' || text[i] > 'Z' {
			i++
			continue
		}
		j := i
		for j < n && !sc.covered[j] && (text[j] >= 'A' && text[j] <= 'Z' || text[j] == '$' || text[j] == '#' || text[j] == '(') {
			j++
		}
		word := strings.ToLower(string(text[i:j]))
		if w, ok := d.matchWord([]byte(word), false); ok && len(w.Text) >= 3 {
			out = append(out, Diagnostic{Line: line, Col: i, End: j, Severity: Warning, Code: CodeCapitals,
				Message: fmt.Sprintf("%s is in capitals: in petcat's text form capitals are shifted characters, not a keyword; write %s",
					text[i:j], word)})
			i = j
			continue
		}
		for _, k := range Keywords {
			if len(k.Text) >= 3 && k.Text[0] >= 'a' && k.Text[0] <= 'z' && strings.HasPrefix(word, k.Text) {
				out = append(out, Diagnostic{Line: line, Col: i, End: j, Severity: Warning, Code: CodeCapitals,
					Message: fmt.Sprintf("%s is in capitals: in petcat's text form capitals are shifted characters, not a keyword; write %s",
						text[i:j], word)})
				break
			}
		}
		i = j
	}
	return out
}

// dialectWords flags a word of Simons' BASIC or TSB used as a command at the
// start of a statement in a program that is BASIC V2: the C64 reads HIRES as
// a variable and stops with a syntax error.
func dialectWords(line int, text []byte, start int, sc *lineScan) []Diagnostic {
	var out []Diagnostic
	n := len(text)
	stmtStart := true
	for i := start; i < n; {
		c := text[i]
		switch {
		case sc.covered[i]:
			i++
			stmtStart = false
			continue
		case c == ' ' || c == '\t':
			i++
			continue
		case c == ':':
			stmtStart = true
			i++
			continue
		}
		if e, ok := sc.keywordEnd(i); ok {
			i = e
			stmtStart = false
			continue
		}
		if !stmtStart || c < 'a' || c > 'z' {
			stmtStart = false
			i++
			continue
		}
		stmtStart = false
		w, ok := Simons.matchWord(text[i:], false)
		if !ok {
			w, ok = TSB.matchWord(text[i:], false)
		}
		if !ok {
			// a plain letter run is a variable: skip it whole
			for i < n && (text[i] >= 'a' && text[i] <= 'z' || text[i] >= '0' && text[i] <= '9') {
				i++
			}
			continue
		}
		e := i + len(w.Text)
		j := skipSpaces(text, e)
		letterAfter := e < n && (text[e] >= 'a' && text[e] <= 'z' || text[e] >= '0' && text[e] <= '9')
		assigned := j < n && text[j] == '=' // a variable named like the word
		if !letterAfter && !assigned {
			out = append(out, Diagnostic{Line: line, Col: i, End: e, Severity: Warning, Code: CodeDialectWord,
				Message: fmt.Sprintf("%s is a word of Simons' BASIC or TSB, not of BASIC V2: add #dialect simons (or tsb), or use a .sbs or .tsb file",
					strings.ToUpper(w.Text))})
		}
		i = e
	}
	return out
}

// keywordEnd returns the column after the keyword that starts at col, if
// one does.
func (sc *lineScan) keywordEnd(col int) (int, bool) {
	for _, k := range sc.kws {
		if k.s == col {
			return k.e, true
		}
		if k.s > col {
			break
		}
	}
	return 0, false
}
