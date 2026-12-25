package basic

import (
	"sort"
	"strconv"
	"strings"
)

// The BASIC assistant: checks made while the program is typed, each with the
// reason in one line, where to read more, and the edits that fix it. Assist
// runs the checks of Lint and adds those of the interpreter's run time
// errors that can be seen in the text: loops that cannot close, a RETURN
// that has no GOSUB, arrays used past their size, values out of range, READ
// beyond the DATA. Everything is linear in the size of the source, and the
// walk over the program's flow is bounded (maxFlowLines). A check that
// cannot be decided from the text stays silent or says "may".

// Codes of the checks Assist adds to those of Lint.
const (
	CodeNextWithoutFor = "next-without-for"     // NEXT with no FOR anywhere
	CodeNextCross      = "next-cross"           // NEXT X closes an inner loop too
	CodeForDepth       = "for-depth"            // more than 10 FOR loops nested
	CodeGosubRecursion = "gosub-recursion"      // a subroutine can call itself
	CodeReturnNoGosub  = "return-without-gosub" // RETURN reached without GOSUB
	CodeFallInto       = "fall-into-sub"        // the main program runs on into a subroutine
	CodeUnreachable    = "unreachable"          // a line nothing leads to
	CodeArrayNoDim     = "array-no-dim"         // index above 10 without DIM
	CodeRedim          = "redim"                // DIM twice, or DIM after use
	CodeFnUndefined    = "fn-undefined"         // FN without DEF FN
	CodeRange          = "range"                // a constant out of range
	CodeOutOfData      = "out-of-data"          // more READ than DATA
	CodeTypeMismatch   = "type-mismatch"        // a string into a number variable or back
)

// Limits of the assistant.
const (
	// MaxAssistBytes is the largest source Assist reads; a longer one gets
	// the checks of Lint only.
	MaxAssistBytes = 1 << 20
	// maxFlowLines bounds the lines the flow checks walk.
	maxFlowLines = 20000
	// maxSubs bounds the subroutines whose calls are followed.
	maxSubs = 256
	// maxForDepth is how many FOR loops can be open at once: each takes 18
	// bytes of the 6502 stack.
	maxForDepth = 10
	// maxGosubDepth is a depth of pending GOSUBs that is close to the end
	// of the stack (5 bytes each, with some FOR loops open).
	maxGosubDepth = 24
	// maxRenameEdits bounds the edits of one rename.
	maxRenameEdits = 2000
	// maxListLen is the longest listing line a fix makes (the screen
	// editor takes 80 characters).
	maxListLen = 80
)

// Edit replaces Start..End of the source (byte offsets) with Text.
type Edit struct {
	Start, End int
	Text       string
}

// Fix is a quick fix: its title (a message key and its arguments, English
// text in Title) and the edits that make it. The edits do not overlap and
// are sorted by Start.
type Fix struct {
	Key   string
	Args  []string
	Title string
	Edits []Edit
}

// Finding is a diagnostic of the assistant: the problem, one line on why it
// is a problem (WhyKey, English in Why), the topic of the F1 help (a BASIC
// keyword in lower case, or "" for none), a memory address with
// documentation (Addr, -1 for none), and the quick fixes.
type Finding struct {
	Diagnostic
	WhyKey string
	Why    string
	Help   string
	Addr   int
	Fixes  []Fix
}

// Assist checks a BASIC program (nil dialect is BASIC V2; a #dialect
// directive in src overrides def). It returns the findings of Lint and of
// the assistant's own checks, sorted by line and column.
func Assist(src []byte, def *Dialect) []Finding {
	d := ResolveDialect(src, def)
	var out []Finding
	if len(src) > MaxAssistBytes {
		for _, x := range LintDialect(src, def) {
			out = append(out, finding(x, "", ""))
		}
		return out
	}
	p := parseProgram(src, d)
	for _, x := range LintDialect(src, def) {
		out = append(out, p.lintFinding(x))
	}
	out = append(out, p.check(AllChecks)...)
	sortFindings(out)
	return out
}

// Checks selects the checks of the assistant; the structured BASIC
// compiler's output gets only those that hold for generated code.
type Checks uint

// The groups of checks.
const (
	CheckValues Checks = 1 << iota // ranges, overflow, division by zero, types
	CheckArrays                    // DIM
	CheckFn                        // DEF FN
	CheckData                      // READ and DATA
	CheckLoops                     // FOR and NEXT
	CheckFlow                      // GOSUB, RETURN, unreachable lines
	AllChecks   = CheckValues | CheckArrays | CheckFn | CheckData | CheckLoops | CheckFlow
)

// AssistChecks runs only the assistant's own checks of the given groups,
// without those of Lint and without fixes that need the source's lines to
// stay as they are. It is for programs made by a compiler (structured
// BASIC), whose findings are mapped back to another source.
func AssistChecks(src []byte, d *Dialect, which Checks) []Finding {
	return AssistChecksRoutines(src, d, which, nil)
}

// AssistChecksRoutines is AssistChecks with the numbers of the lines that
// hold subroutine bodies (see program.routine).
func AssistChecksRoutines(src []byte, d *Dialect, which Checks, routine map[int]bool) []Finding {
	if len(src) > MaxAssistBytes {
		return nil
	}
	p := parseProgram(src, ResolveDialect(src, d))
	p.routine = routine
	out := p.check(which)
	sortFindings(out)
	return out
}

func sortFindings(out []Finding) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
}

// whyOf gives the reason and the help topic of the codes of Lint.
var whyOf = map[string][2]string{
	CodeTarget:       {"bas_why_target", "goto"},
	CodeSameVariable: {"bas_why_two_letters", ""},
	CodeKeywordName:  {"bas_why_keywords", ""},
	CodeCapitals:     {"bas_why_capitals", ""},
	CodeDialectWord:  {"bas_why_dialect", ""},
}

func finding(x Diagnostic, why, help string) Finding {
	f := Finding{Diagnostic: x, WhyKey: why, Help: help, Addr: -1}
	if why != "" {
		f.Why = MessageText(why)
	}
	return f
}

func (p *program) newFinding(l *aLine, s, e int, sev Severity, code, key, why, help string, args ...string) Finding {
	return finding(newDiag(l.idx, s, e, sev, code, key, args...), why, help)
}

func newFix(key string, edits []Edit, args ...string) Fix {
	sort.Slice(edits, func(i, j int) bool { return edits[i].Start < edits[j].Start })
	return Fix{Key: key, Args: args, Title: MessageText(key, args...), Edits: edits}
}

// ---- the program as the checks see it ----

type aKind uint8

const (
	tKw    aKind = iota // a keyword; tok
	tNum                // a number; num, numOK
	tStr                // a string; slen
	tVar                // a variable; name, key, arr
	tFn                 // the name after FN; key
	tOp                 // an operator or separator; op
	tColon              // ':'
	tData               // the items after DATA; items, strs
)

type atok struct {
	kind  aKind
	tok   uint16
	s, e  int // columns in the line
	name  string
	key   string
	arr   bool
	num   float64
	numOK bool
	op    byte
	slen  int
	items int
	strs  int // DATA items that are not numbers
}

type aLine struct {
	idx    int // 0-based source line
	off    int // byte offset of the line in the source
	num    int
	numS   int // column of the line number
	numE   int // column after it
	start  int // column of the text after the number
	text   []byte
	toks   []atok
	stmts  [][]atok // split at ':' and after THEN
	conds  []bool   // statement runs only when an IF on the line was true
	target []target
	gotoX  bool // GOTO/GOSUB/THEN with something other than a line number
}

type program struct {
	src     []byte
	d       *Dialect
	lines   []*aLine
	byNum   map[int]int // line number -> index in lines
	ordered bool        // line numbers go up
	// routine holds the line numbers of subroutine bodies (a compiler told
	// us): a use there does not count as "before" a DIM in other code, as
	// the body only runs when called.
	routine map[int]bool
	vars    []varUse
	words   []wordUse

	toks  []atok   // scratch of lexLine
	spans [][2]int // scratch of lexLine: the statements in toks
}

// varUse is a variable written in the program.
type varUse struct {
	line   *aLine
	s, e   int
	name   string // upper case as written, with the suffix
	key    string // what BASIC stores: SC$
	arr    bool
	assign bool // the variable of a LET (start of a statement, = follows)
}

// wordUse is a run of letters and digits in code, as keywordsInNames sees
// it, with its suffix.
type wordUse struct {
	line *aLine
	s, e int // the run, without the suffix
	text string
	suf  byte // '$', '%' or 0
}

func parseProgram(src []byte, d *Dialect) *program {
	p := &program{src: src, d: d, byNum: map[int]int{}, ordered: true}
	idx := 0
	for pos := 0; pos <= len(src); idx++ {
		end := pos
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		text := src[pos:end]
		off := pos
		if end < len(src) && src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n' {
			end++
		}
		pos = end + 1
		if len(text) == 0 || text[0] == ';' || len(text) > maxLintLineBytes || isDirectiveLine(text) {
			continue
		}
		num, numbered, rest := parseLineNumber(text)
		if !numbered || len(rest) == 0 {
			continue
		}
		l := &aLine{idx: idx, off: off, num: num, start: len(text) - len(rest), text: text}
		l.numS, l.numE = numberSpan(text)
		var kws []kwSpan
		var ld lineDiags
		targetHook := collectTargets(text, &l.target)
		tokenizeBody(d, nil, rest, l.start, &ld, func(tok uint16, s, e int) {
			kws = append(kws, kwSpan{tok, s, e})
			targetHook(tok, s, e)
		})
		p.lexLine(l, kws)
		if n := len(p.lines); n > 0 && p.lines[n-1].num >= num {
			p.ordered = false
		}
		if _, dup := p.byNum[num]; !dup {
			p.byNum[num] = len(p.lines)
		}
		p.lines = append(p.lines, l)
	}
	return p
}

// lexLine reads the tokens of a line. kws are the keywords the tokenizer
// found, in column order.
func (p *program) lexLine(l *aLine, kws []kwSpan) {
	text := l.text
	k := 0
	prevFn := false
	stmtStart := true
	cond := false
	// The tokens go to the program's scratch buffers first and are copied
	// to the line once, at their final size; a statement is a part of the
	// line's tokens (every token but ':' belongs to one), not a copy.
	toks, spans, from := p.toks[:0], p.spans[:0], 0
	endStmt := func() {
		spans = append(spans, [2]int{from, len(toks)})
		from = len(toks)
		l.conds = append(l.conds, cond)
		stmtStart = true
	}
	for i := l.start; i < len(text); {
		if k < len(kws) && kws[k].s == i {
			kw := kws[k]
			k++
			t := atok{kind: tKw, tok: kw.tok, s: kw.s, e: kw.e}
			if kw.tok >= tokenPlus && kw.tok <= tokenLess {
				// + - * / ^ AND OR > = < are operators
				t = atok{kind: tOp, tok: kw.tok, s: kw.s, e: kw.e, op: operatorByte(kw.tok, text[kw.s])}
			}
			toks = append(toks, t)
			i = kw.e
			prevFn = kw.tok == tokenFn
			stmtStart = false
			switch kw.tok {
			case tokenRem:
				i = len(text)
			case tokenData:
				dt := atok{kind: tData, s: i}
				j := i
				for j < len(text) && text[j] != ':' {
					a := skipSpaces(text, j)
					b := a
					quote := false
					for b < len(text) && (quote || text[b] != ',' && text[b] != ':') {
						if text[b] == '"' {
							quote = !quote
						}
						b++
					}
					dt.items++
					if item := strings.TrimSpace(string(text[a:b])); !isNumberText(item) {
						dt.strs++
					}
					j = b
					if j < len(text) && text[j] == ',' {
						j++
						if j >= len(text) || text[j] == ':' {
							dt.items++ // an empty last item
						}
					}
				}
				dt.e = j
				toks = append(toks, dt)
				i = j
			case tokenThen:
				endStmt()
				cond = true
			case tokenIf:
				cond = true
			}
			continue
		}
		c := text[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '"':
			j := i + 1
			n := 0
			for j < len(text) && text[j] != '"' {
				if text[j] == '{' {
					if e := indexByte(text, '}', j+1); e > 0 && e-j < 40 {
						j = e
					}
				}
				n++
				j++
			}
			t := atok{kind: tStr, s: i, slen: n}
			if j < len(text) {
				j++
			}
			t.e = j
			toks = append(toks, t)
			i, prevFn, stmtStart = j, false, false
		case c == ':':
			endStmt()
			toks = append(toks, atok{kind: tColon, s: i, e: i + 1})
			from = len(toks)
			i++
			prevFn = false
		case isLowerLetter(c):
			j := i + 1
			for j < len(text) && (isLowerLetter(text[j]) || isDigitByte(text[j])) && !(k < len(kws) && kws[k].s == j) {
				j++
			}
			if j < len(text) && (text[j] == '$' || text[j] == '%') && !(k < len(kws) && kws[k].s == j) {
				j++
			}
			name := strings.ToUpper(string(text[i:j]))
			stem, suffix := name, ""
			if n := len(name); name[n-1] == '$' || name[n-1] == '%' {
				stem, suffix = name[:n-1], name[n-1:]
			}
			if len(stem) > 2 {
				stem = stem[:2]
			}
			t := atok{kind: tVar, s: i, e: j, name: name, key: stem + suffix}
			a := skipSpaces(text, j)
			t.arr = a < len(text) && text[a] == '('
			if prevFn {
				t.kind = tFn
			} else {
				p.vars = append(p.vars, varUse{line: l, s: i, e: j, name: name, key: t.key, arr: t.arr,
					assign: stmtStart && !t.arr && a < len(text) && text[a] == '='})
			}
			toks = append(toks, t)
			i, prevFn, stmtStart = j, false, false
		case isDigitByte(c) || c == '.':
			j := i
			for j < len(text) && (isDigitByte(text[j]) || text[j] == '.') {
				j++
			}
			if j < len(text) && text[j] == 'e' && !(k < len(kws) && kws[k].s == j) {
				m := j + 1
				if m < len(text) && (text[m] == '+' || text[m] == '-') {
					m++
				}
				if m < len(text) && isDigitByte(text[m]) {
					for m < len(text) && isDigitByte(text[m]) {
						m++
					}
					j = m
				}
			}
			t := atok{kind: tNum, s: i, e: j}
			t.num, t.numOK = parseNumber(string(text[i:j]))
			toks = append(toks, t)
			i, prevFn, stmtStart = j, false, false
		default:
			t := atok{kind: tOp, s: i, e: i + 1, op: c}
			toks = append(toks, t)
			i++
			prevFn, stmtStart = false, false
		}
	}
	endStmt()
	l.toks = append(make([]atok, 0, len(toks)), toks...)
	l.stmts = make([][]atok, len(spans))
	for i, sp := range spans {
		l.stmts[i] = l.toks[sp[0]:sp[1]:sp[1]]
	}
	p.toks, p.spans = toks, spans
	// a GOTO, GOSUB or THEN followed by something that is not a number
	for _, st := range l.stmts {
		for j, t := range st {
			if t.kind != tKw || (t.tok != tokenGoto && t.tok != tokenGosub && t.tok != tokenGo) {
				continue
			}
			n := j + 1
			if t.tok == tokenGo && n < len(st) && st[n].kind == tKw && st[n].tok == tokenTo {
				n++
			}
			if n >= len(st) || st[n].kind != tNum {
				l.gotoX = true
			}
		}
	}
	p.collectWords(l)
}

// collectWords records the runs of letters and digits in the code of a line.
func (p *program) collectWords(l *aLine) {
	text := l.text
	covered := make([]bool, len(text)+1)
	for _, t := range l.toks {
		if t.kind == tStr || t.kind == tData {
			for i := t.s; i < t.e && i < len(text); i++ {
				covered[i] = true
			}
		}
		if t.kind == tKw && t.tok == tokenRem {
			for i := t.e; i < len(text); i++ {
				covered[i] = true
			}
		}
	}
	for i := l.start; i < len(text); {
		if covered[i] || !isLowerLetter(text[i]) {
			i++
			continue
		}
		a := i
		for i < len(text) && !covered[i] && (isLowerLetter(text[i]) || isDigitByte(text[i])) {
			i++
		}
		w := wordUse{line: l, s: a, e: i, text: string(text[a:i])}
		if i < len(text) && (text[i] == '$' || text[i] == '%') {
			w.suf = text[i]
		}
		p.words = append(p.words, w)
	}
}

// isNumberText reports whether a DATA item reads as a number.
func isNumberText(s string) bool {
	if s == "" {
		return true // an empty item reads as 0
	}
	_, ok := parseNumber(s)
	return ok
}

// parseNumber reads a number as BASIC writes it: digits, a point, an
// exponent.
func parseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(s, " ", "")
	if s == "" || s == "." {
		return 0, s == "."
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		if _, ok := parseNumber(s[1:]); !ok {
			return 0, false
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(isDigitByte(c) || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// a huge exponent: ParseFloat says out of range and gives Inf
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return v, true
		}
		return 0, false
	}
	return v, true
}

// lineOf returns the line with a number, or nil.
func (p *program) lineOf(num int) *aLine {
	if i, ok := p.byNum[num]; ok {
		return p.lines[i]
	}
	return nil
}

const (
	tokenPlus  = 0xaa
	tokenSlash = 0xad
	tokenAnd   = 0xaf
	tokenOr    = 0xb0
	tokenLess  = 0xb3
)

// operatorByte is the character the checks use for an operator token: its
// own for + - * / ^ > = <, & for AND and | for OR.
func operatorByte(tok uint16, c byte) byte {
	switch tok {
	case tokenAnd:
		return '&'
	case tokenOr:
		return '|'
	}
	return c
}

// numText is a line number as text.
func numText(n int) string { return strconv.Itoa(n) }

// kwName is the name of a keyword token, in capitals.
func kwName(tok uint16) string {
	if tok <= 0xff {
		for _, k := range Keywords {
			if uint16(k.Token) == tok {
				return strings.ToUpper(strings.TrimSuffix(k.Text, "("))
			}
		}
	}
	return ""
}
