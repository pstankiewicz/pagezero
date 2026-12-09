package asm

// A line reader for the 6502 assemblers' common syntax (ACME, 64tass,
// KickAssembler, ca65): labels, instructions and their addressing mode,
// directives, constants and comments, enough for hovers, completion, go to
// label and the cycle counts of the gutter. It is not an assembler: macros
// and expressions beyond simple arithmetic are not evaluated.
//
// ca65 gets cheap local labels (@loop:, valid between two ordinary labels),
// unnamed labels (":" with ":-", ":+", ":--" in operands), .proc name as a
// label, zero page symbols (.importzp, .exportzp, .globalzp, labels in the
// ZEROPAGE segment), the z: and a: address size prefixes and .lobyte() /
// .hibyte().
//
// The reader follows c64_asm/parse.py of the C64 Studio plugin (MIT License,
// see THIRD_PARTY_NOTICES.md). It is written as hand scanners without regular
// expressions, and every scan is linear in the line it reads.

import (
	"strings"

	"pagezero/internal/m6502"
)

// Part is a stretch of a line: columns [Start, End) and the text there.
type Part struct {
	Start, End int
	Text       string
}

// Tok is a coloured stretch of a line.
type Tok struct {
	Start, End int
	Class      string // "comment", "label", "mnemonic", "directive", "string", "number"
}

// Line is one source line as the reader sees it.
type Line struct {
	Number    int   // 0-based
	Label     *Part // Text is the name as written (a trailing colon is not part of End)
	Mnemonic  *Part // Text is upper case
	Operand   *Part
	Directive *Part
	Comment   int // column where the comment starts, -1 for none
	// Constant is "name = expression": its name and expression.
	Constant *[2]string
	// Mode is the addressing mode of an instruction; HasMode says it has one.
	Mode    m6502.Mode
	HasMode bool
	Tokens  []Tok
	Unnamed bool // a ca65 unnamed label (":") starts the line
	// ZeroPage says the operand names a zero page symbol (ca65 .importzp ...).
	ZeroPage bool
	Args     string // a directive's arguments
}

const (
	maxExpr    = 256 // longest expression Value evaluates
	maxExprRec = 64  // deepest nesting of one expression
)

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' }
func isWordCh(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
func isAlpha(c byte) bool  { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isHexDig(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// commentStart returns the column of a ";" or "//" comment outside strings
// and character literals, or -1.
func commentStart(text string) int {
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case quote != 0:
			if ch == '\\' {
				i++
			} else if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'' && i+2 < len(text) && text[i+2] == '\'':
			quote = ch
		case ch == ';' || ch == '/' && i+1 < len(text) && text[i+1] == '/':
			return i
		}
	}
	return -1
}

func trimSpaceRight(s string) string {
	n := len(s)
	for n > 0 && isSpace(s[n-1]) {
		n--
	}
	return s[:n]
}

func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

// scanName reads [A-Za-z_.@][\w.@]* at i; the end is returned (i when none).
func scanName(s string, i int) int {
	if i >= len(s) || !(isAlpha(s[i]) || s[i] == '.' || s[i] == '@') {
		return i
	}
	i++
	for i < len(s) && (isWord(s[i]) || s[i] == '.' || s[i] == '@') {
		i++
	}
	return i
}

// wordIs reports whether s[i:] starts with the word w (any case) and the
// word ends there.
func wordIs(s string, i int, w string) bool {
	if i < 0 || len(s)-i < len(w) || !strings.EqualFold(s[i:i+len(w)], w) {
		return false
	}
	return i+len(w) == len(s) || !isWord(s[i+len(w)])
}

// matchAssign reads "[.const|.var|.label|.equ] name (=|:=|equ) expression".
func matchAssign(s string) (name Part, expr Part, ok bool) {
	i := skipSpace(s, 0)
	for _, kw := range [...]string{".const", ".var", ".label", ".equ"} {
		if wordIs(s, i, kw) {
			j := i + len(kw)
			if k := skipSpace(s, j); k > j {
				i = k
			}
			break
		}
	}
	e := scanName(s, i)
	if e == i {
		return
	}
	j := skipSpace(s, e)
	switch {
	case j < len(s) && s[j] == '=':
		j++
	case j+1 < len(s) && s[j] == ':' && s[j+1] == '=':
		j += 2
	case wordIs(s, j, "equ"):
		j += 3
	case j < len(s) && s[j] == '.' && wordIs(s, j+1, "equ"):
		j += 4
	default:
		return
	}
	k := skipSpace(s, j)
	rest := trimSpaceRight(s[k:])
	if rest == "" {
		return
	}
	return Part{i, e, s[i:e]}, Part{k, k + len(rest), rest}, true
}

// parseLine reads one line (without its line break).
func parseLine(cpu m6502.Variant, number int, text string) Line {
	ln := Line{Number: number, Comment: -1}
	cut := commentStart(text)
	code := text
	if cut >= 0 {
		ln.Comment = cut
		ln.Tokens = append(ln.Tokens, Tok{cut, len(text), "comment"})
		code = text[:cut]
	}
	trimmed := trimSpaceRight(code)
	if name, expr, ok := matchAssign(trimmed); ok {
		if _, isIns := LookupCPU(cpu, strings.ToUpper(name.Text)); !isIns {
			p := name
			ln.Label = &p
			ln.Constant = &[2]string{name.Text, expr.Text}
			ln.Tokens = append(ln.Tokens, Tok{name.Start, name.End, "label"})
			operandTokens(&ln, expr.Start, expr.Text)
			return finish(cpu, ln)
		}
	}
	if i := skipSpace(trimmed, 0); i < len(trimmed) && trimmed[i] == '*' {
		if j := skipSpace(trimmed, i+1); j < len(trimmed) && trimmed[j] == '=' {
			if rest := strings.TrimSpace(trimmed[j+1:]); rest != "" {
				ln.Directive = &Part{i, i + 1, "*="}
				ln.Tokens = append(ln.Tokens, Tok{i, i + 1, "directive"})
				operandTokens(&ln, j+1, code[j+1:])
				return finish(cpu, ln)
			}
		}
	}
	col := 0
	switch {
	case strings.HasPrefix(code, ":") && (len(code) == 1 || code[1] == ' ' || code[1] == '\t'):
		ln.Unnamed = true
		ln.Tokens = append(ln.Tokens, Tok{0, 1, "label"})
		col = 1
	case code != "" && !isSpace(code[0]):
		if end, ok := labelEnd(code); ok {
			name := code[:end]
			colon := end < len(code) && code[end] == ':'
			_, isIns := LookupCPU(cpu, strings.ToUpper(name))
			isDir := (isDirectiveWord(name) || name == "BasicUpstart" || name == "BasicUpstart2") && !colon
			if !(isIns && !colon) && !isDir {
				ln.Label = &Part{0, end, name}
				ln.Tokens = append(ln.Tokens, Tok{0, end, "label"})
				col = end
				if colon {
					col++
				}
			}
		}
	}
	rest := code[col:]
	i := skipSpace(rest, 0)
	j := i
	if j < len(rest) && (isAlpha(rest[j]) || rest[j] == '.' || rest[j] == '!') {
		j++
		for j < len(rest) && (isWord(rest[j]) || rest[j] == '.') {
			j++
		}
	} else {
		return finish(cpu, ln)
	}
	word := rest[i:j]
	start, end := col+i, col+j
	_, isIns := LookupCPU(cpu, strings.ToUpper(word))
	switch {
	case isIns:
		ln.Mnemonic = &Part{start, end, strings.ToUpper(word)}
		ln.Tokens = append(ln.Tokens, Tok{start, end, "mnemonic"})
		operand := code[end:]
		stripped := strings.TrimSpace(operand)
		if stripped != "" {
			lead := len(operand) - len(strings.TrimLeft(operand, " \t\r\f\v"))
			os := end + lead
			ln.Operand = &Part{os, os + len(stripped), stripped}
			operandTokens(&ln, os, stripped)
		}
	case word[0] == '.' || word[0] == '!' || word == "BasicUpstart" || word == "BasicUpstart2":
		ln.Directive = &Part{start, end, word}
		ln.Args = strings.TrimSpace(code[end:])
		ln.Tokens = append(ln.Tokens, Tok{start, end, "directive"})
		low := strings.ToLower(word)
		named := false
		if (low == ".proc" || low == ".scope") && ln.Label == nil {
			k := skipSpace(code, end)
			if k > end && k < len(code) && isAlpha(code[k]) {
				e := k + 1
				for e < len(code) && isWord(code[e]) {
					e++
				}
				ln.Label = &Part{k, e, code[k:e]}
				ln.Tokens = append(ln.Tokens, Tok{k, e, "label"})
				named = true
			}
		}
		if !named {
			operandTokens(&ln, end, code[end:])
		}
	case ln.Label == nil && !isSpace(code[0]):
		ln.Label = &Part{start, end, word}
		ln.Tokens = append(ln.Tokens, Tok{start, end, "label"})
	}
	return finish(cpu, ln)
}

// labelEnd reads ([A-Za-z_.@!][\w.@]*|[+-]+) at the start of s.
func labelEnd(s string) (int, bool) {
	c := s[0]
	if c == '+' || c == '-' {
		i := 1
		for i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		return i, true
	}
	if !(isAlpha(c) || c == '.' || c == '@' || c == '!') {
		return 0, false
	}
	i := 1
	for i < len(s) && (isWord(s[i]) || s[i] == '.' || s[i] == '@') {
		i++
	}
	return i, true
}

// operandTokens adds the strings and numbers of an operand to the tokens.
func operandTokens(ln *Line, start int, text string) {
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(text) && text[j] != '"' {
				if text[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(text))
			ln.Tokens = append(ln.Tokens, Tok{start + i, start + j, "string"})
			i = j
		case c == '$' && i+1 < len(text) && isHexDig(text[i+1]):
			j := i + 1
			for j < len(text) && isHexDig(text[j]) {
				j++
			}
			ln.Tokens = append(ln.Tokens, Tok{start + i, start + j, "number"})
			i = j
		case c == '%' && i+1 < len(text) && (text[i+1] == '0' || text[i+1] == '1'):
			j := i + 1
			for j < len(text) && (text[j] == '0' || text[j] == '1') {
				j++
			}
			ln.Tokens = append(ln.Tokens, Tok{start + i, start + j, "number"})
			i = j
		case isDigit(c) && (i == 0 || !isWord(text[i-1])):
			j := i
			for j < len(text) && isDigit(text[j]) {
				j++
			}
			if j < len(text) && isWord(text[j]) {
				i = j // 12ab is no number
				continue
			}
			ln.Tokens = append(ln.Tokens, Tok{start + i, start + j, "number"})
			i = j
		case c == '\'' && i+2 < len(text) && text[i+2] == '\'':
			ln.Tokens = append(ln.Tokens, Tok{start + i, start + i + 3, "number"})
			i += 3
		default:
			i++
		}
	}
}

// finish sorts the tokens and works out the addressing mode.
func finish(cpu m6502.Variant, ln Line) Line {
	for i := 1; i < len(ln.Tokens); i++ { // few tokens: insertion sort
		for j := i; j > 0 && (ln.Tokens[j].Start < ln.Tokens[j-1].Start ||
			ln.Tokens[j].Start == ln.Tokens[j-1].Start && ln.Tokens[j].End < ln.Tokens[j-1].End); j-- {
			ln.Tokens[j], ln.Tokens[j-1] = ln.Tokens[j-1], ln.Tokens[j]
		}
	}
	if ln.Mnemonic != nil {
		op := ""
		if ln.Operand != nil {
			op = ln.Operand.Text
		}
		ln.Mode, ln.HasMode = AddressingModeCPU(cpu, ln.Mnemonic.Text, op, nil, false)
	}
	return ln
}

// ---- values and modes ----

// Value works out a simple expression: numbers ($ff, 0xff, %1010, 42, 'a'),
// constants, "<" and ">" (low and high byte), .lobyte(x) and .hibyte(x), and
// + - * / between them. ok is false when it cannot be worked out. Expressions
// longer than 256 characters are not worked out.
func Value(expr string, symbols map[string]int) (v int, ok bool) {
	if len(expr) > maxExpr {
		return 0, false
	}
	return value(strings.TrimSpace(expr), symbols, 0)
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// byteFunc turns ca65's .lobyte(x) / .hibyte(x) into "<(x)" / ">(x)".
func byteFunc(expr string) (string, bool) {
	if len(expr) < 10 || expr[0] != '.' {
		return "", false
	}
	var ch byte
	switch {
	case strings.EqualFold(expr[1:7], "lobyte"):
		ch = '<'
	case strings.EqualFold(expr[1:7], "hibyte"):
		ch = '>'
	default:
		return "", false
	}
	rest := strings.TrimLeft(expr[7:], " \t")
	if len(rest) >= 2 && rest[0] == '(' && rest[len(rest)-1] == ')' && balanced(rest[1:len(rest)-1]) {
		return string(ch) + rest, true
	}
	return "", false
}

func value(expr string, symbols map[string]int, depth int) (int, bool) {
	if expr == "" || depth > maxExprRec {
		return 0, false
	}
	if e, ok := byteFunc(expr); ok {
		expr = e
	}
	if (expr[0] == '<' || expr[0] == '>') && len(expr) > 1 {
		v, ok := value(strings.TrimSpace(expr[1:]), symbols, depth+1)
		if !ok {
			return 0, false
		}
		if expr[0] == '<' {
			return v & 0xFF, true
		}
		return (v >> 8) & 0xFF, true
	}
	if expr[0] == '(' && expr[len(expr)-1] == ')' && balanced(expr[1:len(expr)-1]) {
		return value(strings.TrimSpace(expr[1:len(expr)-1]), symbols, depth+1)
	}
	d := 0
	for i := len(expr) - 1; i > 0; i-- { // the last + or - outside parentheses
		ch := expr[i]
		if ch == ')' {
			d++
		} else if ch == '(' {
			d--
		}
		if d == 0 && (ch == '+' || ch == '-') && !strings.ContainsRune("+-*/(<>", rune(expr[i-1])) {
			a, ok1 := value(strings.TrimSpace(expr[:i]), symbols, depth+1)
			b, ok2 := value(strings.TrimSpace(expr[i+1:]), symbols, depth+1)
			if !ok1 || !ok2 {
				return 0, false
			}
			if ch == '+' {
				return a + b, true
			}
			return a - b, true
		}
	}
	for i := len(expr) - 1; i > 0; i-- {
		if expr[i] == '*' || expr[i] == '/' {
			a, ok1 := value(strings.TrimSpace(expr[:i]), symbols, depth+1)
			b, ok2 := value(strings.TrimSpace(expr[i+1:]), symbols, depth+1)
			if !ok1 || !ok2 || expr[i] == '/' && b == 0 {
				return 0, false
			}
			if expr[i] == '*' {
				return a * b, true
			}
			return floorDiv(a, b), true
		}
	}
	if n, ok := literal(expr); ok {
		return n, true
	}
	v, ok := symbols[expr]
	return v, ok
}

// literal reads $ff, 0xff, %101, 42 and 'a'.
func literal(s string) (int, bool) {
	switch {
	case len(s) >= 2 && s[0] == '$':
		return parseBase(s[1:], 16)
	case len(s) >= 3 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X'):
		return parseBase(s[2:], 16)
	case len(s) >= 2 && s[0] == '%':
		return parseBase(s[1:], 2)
	case len(s) == 3 && s[0] == '\'' && s[2] == '\'':
		return int(s[1]), true
	case isDigit(s[0]):
		return parseBase(s, 10)
	}
	return 0, false
}

func parseBase(s string, base int) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		var d int
		switch {
		case isDigit(c):
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			return 0, false
		}
		if d >= base || n > 1<<40 {
			return 0, false
		}
		n = n*base + d
	}
	return n, true
}

func balanced(s string) bool {
	d := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			d++
		case ')':
			d--
			if d < 0 {
				return false
			}
		}
	}
	return d == 0
}

func stripSpace(s string) string {
	if !strings.ContainsAny(s, " \t\r\f\v") {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if !isSpace(s[i]) {
			b = append(b, s[i])
		}
	}
	return string(b)
}

// AddressingMode returns the mode an operand selects; ok is false when the
// instruction has no such mode. A plain address is zero page when its value
// is known and below $100, or when zeroPage says it names a symbol ca65
// knows is on the zero page; else it is absolute. ca65's z: and a: prefixes
// choose.
func AddressingMode(mnemonic, operand string, symbols map[string]int, zeroPage bool) (m6502.Mode, bool) {
	return AddressingModeCPU(m6502.NMOS6502, mnemonic, operand, symbols, zeroPage)
}

// AddressingModeCPU is AddressingMode for a CPU variant. The 65C02 adds (zp),
// JMP (nnnn,X) and the zp,label of BBR and BBS.
func AddressingModeCPU(cpu m6502.Variant, mnemonic, operand string, symbols map[string]int, zeroPage bool) (m6502.Mode, bool) {
	in, ok := LookupCPU(cpu, strings.ToUpper(mnemonic))
	if !ok {
		return 0, false
	}
	has := func(m m6502.Mode) bool { _, ok := in.ModeOf(m); return ok }
	if in.Branch {
		if has(m6502.RelativeWord) { // the 45GS02's LBNE, BSR
			return m6502.RelativeWord, true
		}
		return m6502.Relative, true
	}
	o := stripSpace(operand)
	if o == "" {
		if has(m6502.Implied) {
			return m6502.Implied, true
		}
		if has(m6502.Accumulator) {
			return m6502.Accumulator, true
		}
		return 0, false
	}
	if strings.EqualFold(o, "a") && has(m6502.Accumulator) {
		return m6502.Accumulator, true
	}
	if o[0] == '#' {
		if !has(m6502.Immediate) && has(m6502.ImmediateWord) { // PHW #nnnn
			return m6502.ImmediateWord, true
		}
		return m6502.Immediate, has(m6502.Immediate)
	}
	low := strings.ToLower(o)
	switch { // the 45GS02's modes
	case low[0] == '[' && strings.HasSuffix(low, "],z"):
		return m6502.FlatIndirectZ, has(m6502.FlatIndirectZ)
	case low[0] == '[' && strings.HasSuffix(low, "]"):
		return m6502.FlatIndirect, has(m6502.FlatIndirect)
	case low[0] == '(' && strings.HasSuffix(low, ",sp),y"):
		return m6502.StackIndirectY, has(m6502.StackIndirectY)
	case low[0] == '(' && strings.HasSuffix(low, "),z"):
		return m6502.IndirectZPZ, has(m6502.IndirectZPZ)
	}
	if has(m6502.ZeroPageRelative) { // BBR0 zp,label
		return m6502.ZeroPageRelative, strings.IndexByte(o, ',') > 0
	}
	switch {
	case low[0] == '(' && strings.HasSuffix(low, ",x)") && has(m6502.IndirectAbsX):
		return m6502.IndirectAbsX, true
	case low[0] == '(' && strings.HasSuffix(low, ",x)"):
		return m6502.IndirectX, has(m6502.IndirectX)
	case low[0] == '(' && strings.HasSuffix(low, "),y"):
		return m6502.IndirectY, has(m6502.IndirectY)
	case low[0] == '(' && strings.HasSuffix(low, ")") && balanced(o[1:len(o)-1]):
		if !has(m6502.Indirect) && has(m6502.IndirectZP) {
			return m6502.IndirectZP, true
		}
		return m6502.Indirect, has(m6502.Indirect)
	}
	index := byte(0)
	if strings.HasSuffix(low, ",x") || strings.HasSuffix(low, ",y") {
		index, o = low[len(low)-1], o[:len(o)-2]
	}
	if len(o) >= 2 && o[1] == ':' && (o[0] == 'z' || o[0] == 'Z' || o[0] == 'a' || o[0] == 'A') {
		zeroPage, o = o[0] == 'z' || o[0] == 'Z', o[2:]
	} else {
		v, ok := Value(o, symbols)
		zeroPage = ok && v >= 0 && v <= 0xFF || !ok && zeroPage
	}
	var cands [2]m6502.Mode
	switch index {
	case 'x':
		cands = [2]m6502.Mode{m6502.ZeroPageX, m6502.AbsoluteX}
	case 'y':
		cands = [2]m6502.Mode{m6502.ZeroPageY, m6502.AbsoluteY}
	default:
		cands = [2]m6502.Mode{m6502.ZeroPage, m6502.Absolute}
	}
	if !zeroPage {
		cands[0], cands[1] = cands[1], cands[0]
	}
	for _, c := range cands {
		if has(c) {
			return c, true
		}
	}
	return 0, false
}

// Cycles are the cycle count and the size of one instruction line.
type Cycles struct {
	Low, High, Size int
	Note            string // "+1 when the index crosses a page", ...
	Kind            NoteKind
}

// NoteKind says why an instruction can take more cycles than its base count.
type NoteKind uint8

// Note kinds.
const (
	NoteNone   NoteKind = iota
	NotePage            // an indexed address crosses a page
	NoteBranch          // a branch is taken, or taken to another page
)

// LineCycles returns the cycles of an instruction line; ok is false for
// lines without one (or with an operand the instruction cannot take).
func LineCycles(ln *Line, symbols map[string]int) (Cycles, bool) {
	return LineCyclesCPU(m6502.NMOS6502, ln, symbols)
}

// LineCyclesCPU is LineCycles for a CPU variant.
func LineCyclesCPU(cpu m6502.Variant, ln *Line, symbols map[string]int) (Cycles, bool) {
	if ln.Mnemonic == nil {
		return Cycles{}, false
	}
	in, ok := LookupCPU(cpu, ln.Mnemonic.Text)
	if !ok {
		return Cycles{}, false
	}
	operand := ""
	if ln.Operand != nil {
		operand = ln.Operand.Text
	}
	mode, ok := AddressingModeCPU(cpu, in.Name, operand, symbols, ln.ZeroPage)
	if !ok {
		return Cycles{}, false
	}
	m, ok := in.ModeOf(mode)
	if !ok {
		return Cycles{}, false
	}
	switch {
	case in.Name == "BRA":
		return Cycles{3, 4, 2, "3, 4 when the target is on another page", NoteBranch}, true
	case m.Mode == m6502.ZeroPageRelative:
		return Cycles{5, 6, m.Size, "5 not taken, 6 taken", NoteBranch}, true
	case in.Branch:
		return Cycles{2, 4, 2, "2 not taken, 3 taken, 4 taken to another page", NoteBranch}, true
	case m.Page:
		return Cycles{m.Cycles, m.Cycles + 1, m.Size, "+1 when the index crosses a page", NotePage}, true
	}
	return Cycles{m.Cycles, m.Cycles, m.Size, "", NoteNone}, true
}

// Text is the cycles as the gutter shows them: "4", "5+", "2+".
func (c Cycles) Text() string {
	s := itoa(c.Low)
	if c.High > c.Low {
		s += "+"
	}
	return s
}

// Tooltip is the text of the gutter's tooltip for an instruction line:
// "LDA nn: 3 cycles, 2 bytes", "LDA (nn),Y: 5-6 cycles, 2 bytes (+1 ...)".
func (c Cycles) Tooltip(ln *Line) string {
	name, syntax := "", ""
	if ln.Mnemonic != nil {
		name = ln.Mnemonic.Text
	}
	if ln.HasMode {
		syntax = ln.Mode.Syntax()
	}
	span := itoa(c.Low)
	if c.High > c.Low {
		span = itoa(c.Low) + "-" + itoa(c.High)
	}
	tip := name + " " + syntax + ": " + span + " cycles, " + itoa(c.Size) + " bytes"
	if c.Note != "" {
		tip += " (" + c.Note + ")"
	}
	return strings.TrimSpace(tip)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// ---- a whole source ----

// Program is a parsed source: its lines, the values of its constants and
// the line each label or constant is defined on.
type Program struct {
	Lines   []Line
	Symbols map[string]int // constants with a value
	Defined map[string]int // name (a trailing ":" removed) -> 0-based line
}

// SplitLines breaks text at \r\n, \r and \n only, as the editor does (not at
// form feeds or U+2028).
func SplitLines(text string) []string {
	var out []string
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\r':
			out = append(out, text[start:i])
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n':
			out = append(out, text[start:i])
			start = i + 1
		}
	}
	return append(out, text[start:])
}

// Parse reads a whole source.
func Parse(text string) *Program { return ParseRows(SplitLines(text)) }

// ParseRows reads a source that is already split into lines.
func ParseRows(rows []string) *Program { return ParseRowsCPU(m6502.NMOS6502, rows) }

// ParseRowsCPU is ParseRows for a CPU variant: on the 65C02 STZ, BRA and the
// others are instructions, and (zp) and (nnnn,X) are addressing modes.
func ParseRowsCPU(cpu m6502.Variant, rows []string) *Program {
	p := &Program{Lines: make([]Line, len(rows)), Symbols: map[string]int{}, Defined: map[string]int{}}
	for i, r := range rows {
		p.Lines[i] = parseLine(cpu, i, r)
	}
	zp := ZeroPageNames(p.Lines)
	for pass := 0; pass < 2; pass++ { // constants that use later constants
		for i := range p.Lines {
			ln := &p.Lines[i]
			if ln.Label != nil {
				name := strings.TrimRight(ln.Label.Text, ":")
				if _, dup := p.Defined[name]; !dup {
					p.Defined[name] = ln.Number
				}
			}
			if ln.Constant != nil {
				if v, ok := Value(ln.Constant[1], p.Symbols); ok {
					p.Symbols[ln.Constant[0]] = v
				}
			}
		}
	}
	for i := range p.Lines {
		ln := &p.Lines[i]
		if ln.Mnemonic == nil {
			continue
		}
		operand := ""
		if ln.Operand != nil {
			operand = strings.TrimSpace(ln.Operand.Text)
		}
		base := strings.TrimLeft(operand, "#(")
		e := 0
		if base != "" && (isAlpha(base[0]) || base[0] == '@') {
			e = 1
			for e < len(base) && (isWord(base[e]) || base[e] == '@') {
				e++
			}
		}
		ln.ZeroPage = e > 0 && zp[base[:e]]
		ln.Mode, ln.HasMode = AddressingModeCPU(cpu, ln.Mnemonic.Text, operand, p.Symbols, ln.ZeroPage)
	}
	return p
}

// ZeroPageNames returns ca65's zero page symbols: named by .importzp,
// .exportzp or .globalzp, or labels in the ZEROPAGE segment (.zeropage,
// .segment "ZEROPAGE").
func ZeroPageNames(lines []Line) map[string]bool {
	out := map[string]bool{}
	inZP := false
	for i := range lines {
		ln := &lines[i]
		if ln.Directive != nil {
			d := strings.ToLower(ln.Directive.Text)
			switch d {
			case ".importzp", ".exportzp", ".globalzp":
				for _, n := range strings.Split(ln.Args, ",") {
					n = strings.TrimSpace(n)
					if k := strings.IndexByte(n, ':'); k >= 0 {
						n = n[:k]
					}
					if n != "" {
						out[n] = true
					}
				}
				continue
			case ".zeropage", ".code", ".rodata", ".data", ".bss":
				inZP = d == ".zeropage"
				continue
			case ".segment":
				a := strings.TrimSpace(ln.Args)
				if len(a) >= 2 && a[0] == '"' {
					if e := strings.IndexByte(a[1:], '"'); e >= 0 {
						seg := strings.ToUpper(a[1 : 1+e])
						inZP = seg == "ZEROPAGE" || seg == "ZP"
						continue
					}
				}
			}
		}
		if inZP && ln.Label != nil {
			out[strings.TrimRight(ln.Label.Text, ":")] = true
		}
	}
	return out
}

// LabelLine returns the 0-based line that defines name as used on line at: a
// ca65 unnamed label reference (":+" the next ":", ":--" the second one back;
// the label on the line itself counts as back), a cheap local label ("@x":
// the one between the ordinary labels around at), else the label or constant
// that defined names.
func LabelLine(p *Program, name string, at int) (int, bool) {
	if n := len(name); n >= 2 && name[0] == ':' && (allOf(name[1:], '+') || allOf(name[1:], '-')) {
		count := n - 1
		seen := 0
		if name[1] == '+' {
			for i := at + 1; i < len(p.Lines); i++ {
				if p.Lines[i].Unnamed {
					if seen++; seen == count {
						return i, true
					}
				}
			}
			return 0, false
		}
		for i := min(at, len(p.Lines)-1); i >= 0; i-- {
			if p.Lines[i].Unnamed {
				if seen++; seen == count {
					return i, true
				}
			}
		}
		return 0, false
	}
	if strings.HasPrefix(name, "@") {
		start := 0
		for i := min(at, len(p.Lines)-1); i >= 0; i-- {
			if scopeLabel(&p.Lines[i]) {
				start = i
				break
			}
		}
		for i := start; i < len(p.Lines); i++ {
			if i > start && scopeLabel(&p.Lines[i]) {
				break
			}
			if l := p.Lines[i].Label; l != nil && strings.TrimRight(l.Text, ":") == name {
				return i, true
			}
		}
		return 0, false
	}
	if n, ok := p.Defined[name]; ok {
		return n, true
	}
	n, ok := p.Defined[strings.TrimRight(name, ":")]
	return n, ok
}

func allOf(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != c {
			return false
		}
	}
	return s != ""
}

// scopeLabel reports an ordinary label (not @local, not a constant): it ends
// a cheap local scope.
func scopeLabel(ln *Line) bool {
	return ln.Label != nil && ln.Constant == nil && !strings.HasPrefix(ln.Label.Text, "@")
}
