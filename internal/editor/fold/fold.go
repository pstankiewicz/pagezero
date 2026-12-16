// Package fold finds the foldable regions of a source text.
//
// A region is a header line followed by lines that a fold hides. Regions come
// from the indentation of the text and from hints of the language: block
// directives of the assemblers (!zone, .proc … .endproc, .block … .bend,
// !macro / .macro … .endm, .if … .endif), braces at the end and start of
// lines ({ … }, also !if cond { … }) and the structured BASIC blocks
// (if … end if, do … loop, while … wend, for … next, sub … end sub,
// proc … end proc, function … end function, repeat … until,
// select case … end select,
// asm … end asm).
//
// Everything is linear in the number of lines looked at and uses no regular
// expressions. A hint region keeps its closing line (.endproc, }) visible;
// an indentation region hides every line indented deeper than its header.
package fold

import (
	"bytes"
	"sort"
	"strings"

	"pagezero/internal/m6502"
)

// Text is what the finder needs from a buffer.
type Text interface {
	Lines() int
	Line(line int, dst []byte) []byte
}

// Region is a foldable range of lines (0-based). Folding it hides the
// lines Start+1 to End; End > Start.
type Region struct{ Start, End int }

// Rules selects the sources of regions.
type Rules uint16

const (
	Indent Rules = 1 << iota // deeper indentation
	Braces                   // "{" at the end of a line, "}" at the start of one
	Asm                      // assembler block directives
	SBasic                   // structured BASIC blocks
	Forth                    // : ... ; and code ... end-code
	Rascal                   // Turbo Rascal: procedure, begin, case, record ... end
	Logo                     // TO ... END
	Pascal                   // Pascal: as Rascal, with { } and (* *) comments and BASIC line numbers
	Comal                    // COMAL 80: PROC, FUNC, IF, FOR, WHILE, REPEAT, LOOP, CASE, TRAP blocks
	Labels                   // assembler: a global label at the start of a line folds up to the next one
)

// RulesFor returns the rules for a language ID of package lang. Unknown
// languages get the assembler and brace hints and indentation, which are
// harmless on other text.
func RulesFor(langID string) Rules {
	switch langID {
	case "asm":
		return Indent | Braces | Asm | Labels
	case "sbasic":
		return Indent | SBasic
	case "rascal":
		return Rascal
	case "basic":
		return 0 // numbered lines have no structure to fold
	case "text":
		return Indent
	case "forth":
		return Forth
	case "logo":
		return Logo
	case "comal":
		return Comal
	case "pascal":
		return Pascal
	}
	return Indent | Braces | Asm
}

// block kinds of the hints
type kind uint8

const (
	kNone kind = iota
	kBrace
	kZone
	kProc
	kBlock
	kMacro
	kIf
	kScope
	kStruct
	kRepeat
	kDo
	kWhile
	kFor
	kSub
	kAsm
	kSelect
	kPasProc  // Rascal procedure or function
	kPasBlock // Rascal begin, case, record
	kPasEnd   // Rascal end (closes the innermost block)
	kLabel    // assembler global label: a routine up to the next global label
)

// lineInfo is what one line says about regions.
type lineInfo struct {
	blank  bool // empty, or only a comment: does not take part in indentation
	indent int
	open   kind // a block starts on this line
	close  kind // a block ends on this line
	// reopen is set when the line both ends a block and starts another of
	// the same kind (else, "} else {").
	reopen bool
	// beginSame is set on a Rascal procedure line that holds its begin.
	beginSame bool
}

const tabStop = 8

// classify reads the structure of a line.
func classify(line []byte, r Rules) lineInfo {
	var li lineInfo
	if r&Rascal != 0 {
		return classifyPas(line, stripRascalComment)
	}
	if r&Pascal != 0 {
		return classifyPas(line, stripPascalComment)
	}
	i, ind := 0, 0
	for ; i < len(line); i++ {
		if line[i] == ' ' {
			ind++
		} else if line[i] == '\t' {
			ind += tabStop - ind%tabStop
		} else {
			break
		}
	}
	li.indent = ind
	body := line[i:]
	if r&Comal != 0 {
		comalHints(body, &li)
		return li
	}
	if r&Logo != 0 {
		if len(body) == 0 || body[0] == ';' {
			li.blank = true
			return li
		}
		logoHints(body, &li)
		return li
	}
	if r&Forth != 0 {
		if len(body) == 0 || body[0] == '\\' && (len(body) == 1 || body[1] == ' ') {
			li.blank = true
			return li
		}
		forthHints(body, &li)
		return li
	}
	if len(body) == 0 || body[0] == ';' || bytes.HasPrefix(body, []byte("//")) || r&SBasic != 0 && body[0] == '\'' {
		li.blank = true
		return li
	}
	body = stripComment(body, r&SBasic != 0)
	if r&Braces != 0 {
		if body[0] == '}' {
			li.close = kBrace
		}
		if body[len(body)-1] == '{' {
			li.open = kBrace
		}
		if li.close != kNone || li.open != kNone {
			li.reopen = li.close != kNone && li.open != kNone
			return li
		}
	}
	switch {
	case r&Asm != 0:
		asmHints(body, &li)
		if r&Labels != 0 && li.open == kNone && li.close == kNone && ind == 0 && globalLabel(body) {
			li.open = kLabel
		}
	case r&SBasic != 0:
		basicHints(body, &li)
	}
	return li
}

// globalLabel says the body (a line without its indentation, at column 0)
// starts with a label that is not local (.x, @x, _x), not a constant
// ("name = value") and not a mnemonic.
func globalLabel(body []byte) bool {
	if len(body) == 0 || !(body[0] >= 'a' && body[0] <= 'z' || body[0] >= 'A' && body[0] <= 'Z') {
		return false
	}
	i := 1
	for i < len(body) && (body[i] == '_' || body[i] >= '0' && body[i] <= '9' || body[i] >= 'a' && body[i] <= 'z' || body[i] >= 'A' && body[i] <= 'Z') {
		i++
	}
	colon := i < len(body) && body[i] == ':'
	if colon {
		i++
	}
	if !colon && m6502.IsMnemonic(strings.ToLower(string(body[:i]))) {
		return false
	}
	for i < len(body) && (body[i] == ' ' || body[i] == '\t') {
		i++
	}
	return !(i < len(body) && body[i] == '=')
}

// stripComment cuts a trailing comment (outside quotes) and the blanks
// before it. The result is never empty for a non-empty body that does not
// start with a comment.
func stripComment(b []byte, basic bool) []byte {
	var q byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'' && !basic:
			q = c
		case c == ';' || c == '\'' && basic || c == '/' && i+1 < len(b) && b[i+1] == '/':
			b = b[:i]
			i = len(b)
		}
	}
	return bytes.TrimRight(b, " \t")
}

// word returns the first word of b (up to a blank or brace) lower-cased into
// buf, and the rest of b after it.
func word(b []byte, buf []byte) (w, rest []byte) {
	b = bytes.TrimLeft(b, " \t")
	n := 0
	for n < len(b) && b[n] != ' ' && b[n] != '\t' && b[n] != '{' {
		n++
	}
	w = buf[:0]
	for _, c := range b[:n] {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		w = append(w, c)
	}
	return w, b[n:]
}

var asmOpen = map[string]kind{
	"!zone": kZone, "!zn": kZone, ".proc": kProc, ".block": kBlock,
	".macro": kMacro, "!macro": kMacro, ".scope": kScope, ".struct": kStruct,
	".repeat": kRepeat, ".rept": kRepeat, ".if": kIf, ".ifdef": kIf, ".ifndef": kIf,
}

var asmClose = map[string]kind{
	".endproc": kProc, ".pend": kProc, ".bend": kBlock,
	".endm": kMacro, ".endmacro": kMacro, ".endmac": kMacro, ".endscope": kScope,
	".endstruct": kStruct, ".endrep": kRepeat, ".endrept": kRepeat, ".endr": kRepeat,
	".endif": kIf, ".fi": kIf,
}

// asmHints finds a block directive. A label may come first (64tass:
// "name .proc", ca65: "name: .proc").
func asmHints(body []byte, li *lineInfo) {
	var buf [32]byte
	w, rest := word(body, buf[:])
	if len(w) == 0 {
		return
	}
	if w[0] != '.' && w[0] != '!' {
		w, _ = word(rest, buf[:])
	}
	if k, ok := asmClose[string(w)]; ok {
		li.close = k
		return
	}
	switch string(w) {
	case ".else", ".elseif", ".elif":
		li.close, li.open, li.reopen = kIf, kIf, true
		return
	}
	if k, ok := asmOpen[string(w)]; ok {
		li.open = k
	}
}

// basicHints finds a structured BASIC block word at the start of the
// statement (after an optional label).
func basicHints(body []byte, li *lineInfo) {
	var b1, b2 [16]byte
	w, rest := word(body, b1[:])
	if n := len(w); n > 1 && w[n-1] == ':' { // a label before the statement
		w, rest = word(rest, b1[:])
	}
	if len(w) == 0 {
		return
	}
	w2, _ := word(rest, b2[:])
	last := lastWord(body)
	switch string(w) {
	case "if":
		if last == "then" {
			li.open = kIf
		}
	case "elseif":
		li.close, li.open, li.reopen = kIf, kIf, true
	case "else":
		if string(w2) == "if" && last != "then" {
			return
		}
		li.close, li.open, li.reopen = kIf, kIf, true
	case "endif":
		li.close = kIf
	case "do":
		li.open = kDo
	case "loop":
		li.close = kDo
	case "while":
		li.open = kWhile
	case "wend":
		li.close = kWhile
	case "for":
		if !hasWord(rest, "next") {
			li.open = kFor
		}
	case "next":
		li.close = kFor
	case "sub":
		li.open = kSub
	case "proc", "function": // only with a name: "proc = 1" is a variable
		if len(w2) > 0 && (w2[0] >= 'a' && w2[0] <= 'z' || w2[0] == '_') {
			li.open = kSub
		}
	case "repeat":
		if len(w2) == 0 {
			li.open = kRepeat
		}
	case "until":
		li.close = kRepeat
	case "select":
		if string(w2) == "case" {
			li.open = kSelect
		}
	case "asm":
		li.open = kAsm
	case "end":
		switch string(w2) {
		case "if":
			li.close = kIf
		case "for":
			li.close = kFor
		case "sub", "proc", "function":
			li.close = kSub
		case "select":
			li.close = kSelect
		case "while":
			li.close = kWhile
		case "asm":
			li.close = kAsm
		}
	}
}

// lastWord returns the lower-cased last blank-separated word of b.
func lastWord(b []byte) string {
	b = bytes.TrimRight(b, " \t")
	i := bytes.LastIndexAny(b, " \t")
	w := append([]byte(nil), b[i+1:]...)
	for k, c := range w {
		if c >= 'A' && c <= 'Z' {
			w[k] = c + 'a' - 'A'
		}
	}
	return string(w)
}

// hasWord reports whether b holds w as a whole word, ignoring case.
func hasWord(b []byte, w string) bool {
	for len(b) > 0 {
		b = bytes.TrimLeft(b, " \t:")
		n := 0
		for n < len(b) && b[n] != ' ' && b[n] != '\t' && b[n] != ':' {
			n++
		}
		if n == len(w) && bytes.EqualFold(b[:n], []byte(w)) {
			return true
		}
		b = b[n:]
	}
	return false
}

type indentEntry struct{ start, indent int }
type hintEntry struct {
	start int
	kind  kind
	begun bool // a Rascal procedure whose begin was seen
}

// machine turns lines into regions in one pass.
type machine struct {
	rules    Rules
	indents  []indentEntry
	hints    []hintEntry
	pasState byte // Pascal: 0 code, 1 inside { }, 2 inside (* *)
	pending  bool // line pstart may start an indentation region
	pstart   int
	pindent  int
	lastNB   int // last line that is not blank
	out      []Region
	kinds    []kind // the kind of each region of out

	target int // find only the region starting here; -1 for all
	found  bool
	done   bool
}

func newMachine(r Rules, target int) *machine {
	return &machine{rules: r, lastNB: -1, target: target}
}

func (m *machine) emit(start, end int, k kind) {
	if end > start {
		m.out = append(m.out, Region{start, end})
		m.kinds = append(m.kinds, k)
		if start == m.target {
			m.found, m.done = true, true
		}
	}
}

// feed processes line i.
func (m *machine) feed(i int, line []byte) {
	if m.rules&Pascal != 0 {
		line = m.maskPascal(line)
	}
	li := classify(line, m.rules)
	if li.blank {
		if i == m.target {
			m.done = true // nothing starts here
		}
		return
	}
	if m.rules&Indent != 0 {
		if m.pending {
			m.pending = false
			if li.indent > m.pindent {
				m.indents = append(m.indents, indentEntry{m.pstart, m.pindent})
			} else if m.pstart == m.target {
				m.done = true // no deeper line follows
			}
		}
		for n := len(m.indents); n > 0 && m.indents[n-1].indent >= li.indent; n-- {
			e := m.indents[n-1]
			m.indents = m.indents[:n-1]
			m.emit(e.start, m.lastNB, kNone)
		}
	}
	if li.close != kNone || li.open == kLabel || li.open == kZone {
		m.closeLabel() // a closing directive or the next label ends the routine
	}
	if li.close == kPasEnd {
		m.closePas(i)
	} else if li.close != kNone {
		m.closeHint(li.close, i)
	}
	if li.open == kPasBlock && m.beginOfProc() {
		// "procedure ... begin": the procedure region holds the begin
	} else if li.open != kNone {
		if li.open == kPasProc {
			m.dropForward()
		}
		if li.open == kZone {
			m.closeZone()
		}
		m.hints = append(m.hints, hintEntry{i, li.open, li.beginSame})
	} else if m.rules&Indent != 0 {
		m.pending, m.pstart, m.pindent = true, i, li.indent
	}
	if i == m.target && li.open == kNone && m.rules&Indent == 0 {
		m.done = true
	}
	m.lastNB = i
}

// closeHint ends the open block of kind k on line i, if it is the innermost
// one. A closer that does not match is ignored: this keeps the region of a
// line independent of the lines before it, which RegionAt relies on.
func (m *machine) closeHint(k kind, i int) {
	if n := len(m.hints); n > 0 && m.hints[n-1].kind == k {
		start := m.hints[n-1].start
		m.hints = m.hints[:n-1]
		m.emit(start, i-1, k)
	}
}

// closeLabel ends the open label routines on top of the stack at the last
// non-blank line.
func (m *machine) closeLabel() {
	for n := len(m.hints); n > 0 && m.hints[n-1].kind == kLabel; n = len(m.hints) {
		start := m.hints[n-1].start
		m.hints = m.hints[:n-1]
		m.emit(start, m.lastNB, kLabel)
	}
}

// closeZone ends the open !zone, when it is the innermost block, at the last
// non-blank line: a zone lasts until the next one.
func (m *machine) closeZone() {
	if n := len(m.hints); n > 0 && m.hints[n-1].kind == kZone {
		start := m.hints[n-1].start
		m.hints = m.hints[:n-1]
		m.emit(start, m.lastNB, kZone)
	}
}

// finish closes what the end of the text closes.
func (m *machine) finish() {
	for n := len(m.indents); n > 0; n-- {
		e := m.indents[n-1]
		m.emit(e.start, m.lastNB, kNone)
	}
	m.indents = nil
	for n := len(m.hints); n > 0; n-- {
		if e := m.hints[n-1]; e.kind == kZone || e.kind == kLabel {
			m.emit(e.start, m.lastNB, e.kind)
		}
	}
	m.hints = nil
	m.pending = false
}

// Regions returns every region of t, ordered by start line and, for equal
// starts, outermost first.
func Regions(t Text, r Rules) []Region {
	if r == 0 {
		return nil
	}
	m := newMachine(r, -1)
	var buf []byte
	for i, n := 0, t.Lines(); i < n; i++ {
		buf = t.Line(i, buf[:0])
		m.feed(i, buf)
	}
	m.finish()
	sort.Slice(m.out, func(a, b int) bool {
		x, y := m.out[a], m.out[b]
		if x.Start != y.Start {
			return x.Start < y.Start
		}
		return x.End > y.End
	})
	return m.out
}

// RegionAt returns the region that starts on line. It reads only the lines
// up to the end of that region.
func RegionAt(t Text, r Rules, line int) (Region, bool) {
	if r == 0 || line < 0 || line >= t.Lines() {
		return Region{}, false
	}
	m := newMachine(r, line)
	var buf []byte
	for i, n := line, t.Lines(); i < n && !m.done; i++ {
		buf = t.Line(i, buf[:0])
		m.feed(i, buf)
	}
	if !m.found {
		m.finish()
	}
	for _, rg := range m.out {
		if rg.Start == line {
			return rg, true
		}
	}
	return Region{}, false
}

// lookahead bounds how far Foldable reads for the next non-blank line.
const lookahead = 64

// Foldable reports cheaply whether a region probably starts on line, for
// drawing a fold marker: the line starts a block, or the next non-blank line
// is indented deeper. It reads at most a few lines.
func Foldable(t Text, r Rules, line int) bool {
	if r == 0 || line < 0 || line >= t.Lines() {
		return false
	}
	buf := t.Line(line, nil)
	li := classify(buf, r)
	if li.blank {
		return false
	}
	if li.open == kLabel {
		// A routine needs a line after the label that is not the next label.
		for i := line + 1; i < t.Lines() && i <= line+lookahead; i++ {
			buf = t.Line(i, buf[:0])
			nx := classify(buf, r)
			if nx.blank {
				continue
			}
			return nx.open != kLabel
		}
		return false
	}
	if li.open != kNone {
		return true
	}
	if r&Indent == 0 {
		return false
	}
	for i := line + 1; i < t.Lines() && i <= line+lookahead; i++ {
		buf = t.Line(i, buf[:0])
		nx := classify(buf, r)
		if nx.blank {
			continue
		}
		return nx.indent > li.indent
	}
	return false
}
