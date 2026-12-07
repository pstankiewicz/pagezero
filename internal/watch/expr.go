// Package watch parses and evaluates the watch expressions of the debugger:
// symbols, address arithmetic, bytes and words read from memory, pointer
// dereferences and C64 specific display formats.
//
// A watch is an expression, optionally followed by a comma and a format:
//
//	counter                   a C variable: its value
//	&counter, hex             its address
//	$d020                     a number (also 0x.., %bits, decimal)
//	b($d020)                  the byte at an address
//	w(ptr)  sw(ptr)           the little-endian word, unsigned and signed
//	sb($fb)                   a signed byte
//	p($fb)  pw($fb)           the byte (word) at the address that the pointer
//	                          stored at $fb points to
//	b(w($fb)+Y)               what (zp),Y reads
//	label+3, lo(x), hi(x)     arithmetic: + - * / % & | ^ ~ << >> and brackets
//	A, X, Y, SP, PC, P        registers at the stop
//	$0400, scr40              40 screen codes at $0400 as text
//	P, flags                  the status register as NV-BDIZC
//
// A bare symbol that is a C variable (its size is known) is its value; any
// other symbol is its address. The formats are listed in [Formats].
//
// The scanner and the parser are hand written and linear in the length of
// the text, which is capped, as are the depth, the number of memory reads
// and the number of bytes a format shows.
package watch

import (
	"fmt"
	"strings"
)

// Limits.
const (
	MaxExprLen  = 256 // bytes of the text of a watch
	maxDepth    = 32
	maxNodes    = 200
	MaxReads    = 32  // memory reads of one evaluation
	MaxShown    = 256 // bytes a format such as bytes or scr shows
	maxIdentLen = 128
)

// Error codes of [Error].
const (
	ErrEmpty   = "empty"    // nothing to evaluate
	ErrTooLong = "too_long" // text, depth or node cap
	ErrSyntax  = "syntax"   // Arg is the offending text
	ErrUnknown = "unknown"  // Arg is the name that is no symbol
	ErrDivZero = "div_zero"
	ErrAddr    = "addr"     // Arg is the value that is no address
	ErrRead    = "read"     // memory could not be read; Arg is the cause
	ErrFormat  = "format"   // Arg is the format that is not known or not allowed
	ErrReads   = "reads"    // more than MaxReads memory reads
	ErrNoValue = "no_value" // the register or symbol has no value now
)

// Error is a failed parse or evaluation. Code is stable and is what the UI
// translates; Error gives the English text.
type Error struct {
	Code string
	Arg  string
}

func (e *Error) Error() string {
	switch e.Code {
	case ErrEmpty:
		return "empty expression"
	case ErrTooLong:
		return "the expression is too long or too deeply nested"
	case ErrSyntax:
		return fmt.Sprintf("syntax error near %q", e.Arg)
	case ErrUnknown:
		return fmt.Sprintf("%q is not a known symbol or register", e.Arg)
	case ErrDivZero:
		return "division by zero"
	case ErrAddr:
		return fmt.Sprintf("%s is not an address", e.Arg)
	case ErrRead:
		return "memory could not be read: " + e.Arg
	case ErrFormat:
		return fmt.Sprintf("%q is not a known format here", e.Arg)
	case ErrReads:
		return "too many memory reads"
	case ErrNoValue:
		return fmt.Sprintf("%q has no value now", e.Arg)
	}
	return e.Code
}

func errf(code, arg string) *Error {
	if len(arg) > 40 {
		arg = arg[:40]
	}
	return &Error{Code: code, Arg: arg}
}

// Sym is a symbol of the program.
type Sym struct {
	Addr uint16
	// Size is the size in bytes of a variable: 1, 2 or 4 make the symbol its
	// value. 0 (and any other size) makes it an address.
	Size int
}

// Env is what an expression is evaluated against: the program's symbols, the
// registers and the memory of the stopped machine.
type Env interface {
	Symbol(name string) (Sym, bool)
	Reg(name string) (uint16, bool)
	// Read returns n bytes (1 to MaxShown) of the CPU's view of memory at addr.
	Read(addr uint16, n int) ([]byte, error)
	// NameOf names an address ("label+3"), or returns "".
	NameOf(addr uint16) string
}

// Value is a number with what is known about its width.
type Value struct {
	N      int64
	Width  int  // bytes: 1, 2 or 4; 0 when the value has none (a constant)
	Signed bool // the value came from a signed read
	// Addr is set when the value is the address of a symbol (not its content).
	Addr bool
}

// Expr is a parsed watch.
type Expr struct {
	root node
	spec Format
	text string
}

// String returns the text the expression was parsed from.
func (e *Expr) String() string { return e.text }

type node interface {
	eval(c *evalCtx) (Value, error)
}

type evalCtx struct {
	env   Env
	reads int
}

func (c *evalCtx) read(addr int64, n int) ([]byte, error) {
	if addr < 0 || addr+int64(n) > 0x10000 {
		return nil, errf(ErrAddr, fmt.Sprintf("%d", addr))
	}
	if c.reads >= MaxReads {
		return nil, errf(ErrReads, "")
	}
	c.reads++
	b, err := c.env.Read(uint16(addr), n)
	if err != nil {
		return nil, errf(ErrRead, err.Error())
	}
	if len(b) < n {
		return nil, errf(ErrRead, "short read")
	}
	return b, nil
}

// ---- scanner ----

type tokKind uint8

const (
	tEOF tokKind = iota
	tNum
	tIdent
	tOp // one of + - * / % & | ^ ~ ( ) << >>
)

type token struct {
	kind tokKind
	text string
	num  int64
	pos  int
}

type scanner struct {
	s   string
	pos int
	// prevValue is set when the previous token ends a value, so that a "%"
	// is the modulo operator and not the start of a binary number.
	prevValue bool
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIdentPart(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func (sc *scanner) next() (token, error) {
	for sc.pos < len(sc.s) && (sc.s[sc.pos] == ' ' || sc.s[sc.pos] == '\t') {
		sc.pos++
	}
	if sc.pos >= len(sc.s) {
		return token{kind: tEOF, pos: sc.pos}, nil
	}
	start := sc.pos
	c := sc.s[sc.pos]
	switch {
	case c == '$' || c == '%' && !sc.prevValue:
		base := 16
		if c == '%' {
			base = 2
		}
		sc.pos++
		return sc.number(start, base)
	case c == '0' && sc.pos+1 < len(sc.s) && (sc.s[sc.pos+1] == 'x' || sc.s[sc.pos+1] == 'X'):
		sc.pos += 2
		return sc.number(start, 16)
	case c == '0' && sc.pos+2 < len(sc.s) && (sc.s[sc.pos+1] == 'b' || sc.s[sc.pos+1] == 'B') &&
		(sc.s[sc.pos+2] == '0' || sc.s[sc.pos+2] == '1'):
		sc.pos += 2
		return sc.number(start, 2)
	case c >= '0' && c <= '9':
		return sc.number(start, 10)
	case isIdentStart(c):
		for sc.pos < len(sc.s) && isIdentPart(sc.s[sc.pos]) {
			sc.pos++
		}
		if sc.pos-start > maxIdentLen {
			return token{}, errf(ErrTooLong, "")
		}
		sc.prevValue = true
		return token{kind: tIdent, text: sc.s[start:sc.pos], pos: start}, nil
	case c == '<' || c == '>':
		if sc.pos+1 < len(sc.s) && sc.s[sc.pos+1] == c {
			sc.pos += 2
			sc.prevValue = false
			return token{kind: tOp, text: sc.s[start:sc.pos], pos: start}, nil
		}
	case strings.IndexByte("+-*/%&|^~()", c) >= 0:
		sc.pos++
		sc.prevValue = c == ')'
		return token{kind: tOp, text: string(c), pos: start}, nil
	}
	return token{}, errf(ErrSyntax, sc.s[start:min(start+8, len(sc.s))])
}

func (sc *scanner) number(start, base int) (token, error) {
	digits := sc.pos
	var n int64
	for sc.pos < len(sc.s) {
		d := hexVal(sc.s[sc.pos])
		if d < 0 || d >= base {
			break
		}
		if n > (1<<62)/int64(base) {
			return token{}, errf(ErrSyntax, sc.s[start:min(start+8, len(sc.s))])
		}
		n = n*int64(base) + int64(d)
		sc.pos++
	}
	if sc.pos == digits || sc.pos < len(sc.s) && isIdentPart(sc.s[sc.pos]) {
		return token{}, errf(ErrSyntax, sc.s[start:min(start+8, len(sc.s))])
	}
	sc.prevValue = true
	return token{kind: tNum, num: n, text: sc.s[start:sc.pos], pos: start}, nil
}

// ---- parser ----

type parser struct {
	sc    scanner
	tok   token
	depth int
	nodes int
}

func (p *parser) advance() error {
	t, err := p.sc.next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func (p *parser) isOp(s string) bool { return p.tok.kind == tOp && p.tok.text == s }

func (p *parser) rest() string { return p.sc.s[min(p.tok.pos, len(p.sc.s)):] }

// Parse reads a watch: an expression and an optional ", format". Names are
// not resolved here (that happens when it is evaluated), so a watch can be
// entered before the program that defines its symbols is built.
func Parse(text string) (*Expr, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errf(ErrEmpty, "")
	}
	if len(text) > MaxExprLen {
		return nil, errf(ErrTooLong, "")
	}
	exprText, fmtText := splitFormat(text)
	p := &parser{sc: scanner{s: exprText}}
	if err := p.advance(); err != nil {
		return nil, err
	}
	root, err := p.parseBin(0)
	if err != nil {
		return nil, err
	}
	if p.tok.kind != tEOF {
		return nil, errf(ErrSyntax, p.rest())
	}
	e := &Expr{root: root, text: text}
	if fmtText != "" {
		if e.spec, err = parseFormat(fmtText); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// splitFormat cuts the text at the last top level comma.
func splitFormat(s string) (expr, format string) {
	depth := 0
	cut := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				cut = i
			}
		}
	}
	if cut < 0 {
		return s, ""
	}
	return strings.TrimSpace(s[:cut]), strings.TrimSpace(s[cut+1:])
}

// Binary operators by precedence, lowest first.
var levels = [][]string{
	{"|"}, {"^"}, {"&"}, {"<<", ">>"}, {"+", "-"}, {"*", "/", "%"},
}

func (p *parser) parseBin(level int) (node, error) {
	if level == len(levels) {
		return p.parseUnary()
	}
	left, err := p.parseBin(level + 1)
	if err != nil {
		return nil, err
	}
	for p.tok.kind == tOp && contains(levels[level], p.tok.text) {
		op := p.tok.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseBin(level + 1)
		if err != nil {
			return nil, err
		}
		if p.nodes++; p.nodes > maxNodes {
			return nil, errf(ErrTooLong, "")
		}
		left = &binNode{op: op, l: left, r: right}
	}
	return left, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (p *parser) parseUnary() (node, error) {
	if p.depth++; p.depth > maxDepth {
		return nil, errf(ErrTooLong, "")
	}
	defer func() { p.depth-- }()
	if p.tok.kind == tOp {
		switch p.tok.text {
		case "-", "~", "*", "&":
			op := p.tok.text
			if err := p.advance(); err != nil {
				return nil, err
			}
			x, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			if p.nodes++; p.nodes > maxNodes {
				return nil, errf(ErrTooLong, "")
			}
			return &unNode{op: op, x: x}, nil
		}
	}
	return p.parsePrimary()
}

// bracketed parses an expression up to the closing bracket.
func (p *parser) bracketed() (node, error) {
	if p.depth++; p.depth > maxDepth {
		return nil, errf(ErrTooLong, "")
	}
	defer func() { p.depth-- }()
	x, err := p.parseBin(0)
	if err != nil {
		return nil, err
	}
	if !p.isOp(")") {
		return nil, errf(ErrSyntax, p.rest())
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return x, nil
}

func (p *parser) parsePrimary() (node, error) {
	if p.nodes++; p.nodes > maxNodes {
		return nil, errf(ErrTooLong, "")
	}
	switch p.tok.kind {
	case tNum:
		n := p.tok.num
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &numNode{n}, nil
	case tIdent:
		name := p.tok.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.isOp("(") {
			fn, ok := funcs[strings.ToLower(name)]
			if !ok {
				return nil, errf(ErrUnknown, name)
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			arg, err := p.bracketed()
			if err != nil {
				return nil, err
			}
			return &callNode{fn: fn, x: arg}, nil
		}
		return &symNode{name: name}, nil
	case tOp:
		if p.tok.text == "(" {
			if err := p.advance(); err != nil {
				return nil, err
			}
			return p.bracketed()
		}
	}
	return nil, errf(ErrSyntax, p.rest())
}

// ---- nodes ----

type numNode struct{ n int64 }

func (n *numNode) eval(*evalCtx) (Value, error) { return Value{N: n.n}, nil }

type symNode struct{ name string }

// registers are the names that read the CPU, with their width in bytes. They
// win over symbols of the same name (A, X, Y); &name gets a symbol's address.
var registers = map[string]int{"a": 1, "x": 1, "y": 1, "sp": 1, "pc": 2, "p": 1}

func (n *symNode) eval(c *evalCtx) (Value, error) {
	if w, ok := registers[strings.ToLower(n.name)]; ok {
		v, ok := c.env.Reg(strings.ToUpper(n.name))
		if !ok {
			return Value{}, errf(ErrNoValue, n.name)
		}
		return Value{N: int64(v), Width: w}, nil
	}
	s, ok := c.env.Symbol(n.name)
	if !ok {
		return Value{}, errf(ErrUnknown, n.name)
	}
	return symValue(c, s, true)
}

// symValue is the content of a variable of 1, 2 or 4 bytes, else the address.
func symValue(c *evalCtx, s Sym, content bool) (Value, error) {
	if !content || s.Size != 1 && s.Size != 2 && s.Size != 4 {
		return Value{N: int64(s.Addr), Width: 2, Addr: true}, nil
	}
	b, err := c.read(int64(s.Addr), s.Size)
	if err != nil {
		return Value{}, err
	}
	return Value{N: littleEndian(b), Width: s.Size}, nil
}

func littleEndian(b []byte) int64 {
	var n int64
	for i := len(b) - 1; i >= 0; i-- {
		n = n<<8 | int64(b[i])
	}
	return n
}

type unNode struct {
	op string
	x  node
}

func (n *unNode) eval(c *evalCtx) (Value, error) {
	if n.op == "&" {
		// The address of a symbol; of anything else the value itself.
		if s, ok := n.x.(*symNode); ok {
			if _, isReg := registers[strings.ToLower(s.name)]; !isReg {
				sym, ok := c.env.Symbol(s.name)
				if !ok {
					return Value{}, errf(ErrUnknown, s.name)
				}
				return symValue(c, sym, false)
			}
		}
		return n.x.eval(c)
	}
	v, err := n.x.eval(c)
	if err != nil {
		return Value{}, err
	}
	switch n.op {
	case "-":
		return Value{N: -v.N, Width: v.Width, Signed: true}, nil
	case "~":
		return Value{N: ^v.N, Width: v.Width, Signed: v.Signed}, nil
	}
	// "*": the byte at an address.
	b, err := c.read(v.N, 1)
	if err != nil {
		return Value{}, err
	}
	return Value{N: int64(b[0]), Width: 1}, nil
}

type binNode struct {
	op   string
	l, r node
}

func (n *binNode) eval(c *evalCtx) (Value, error) {
	l, err := n.l.eval(c)
	if err != nil {
		return Value{}, err
	}
	r, err := n.r.eval(c)
	if err != nil {
		return Value{}, err
	}
	out := Value{Width: max(l.Width, r.Width), Signed: l.Signed || r.Signed}
	if (n.op == "+" || n.op == "-") && l.Addr != r.Addr {
		out.Addr = true // label+3 is still an address
		out.Width = 2
	}
	switch n.op {
	case "+":
		out.N = l.N + r.N
	case "-":
		out.N = l.N - r.N
	case "*":
		out.N = l.N * r.N
	case "/", "%":
		if r.N == 0 {
			return Value{}, errf(ErrDivZero, "")
		}
		if n.op == "/" {
			out.N = l.N / r.N
		} else {
			out.N = l.N % r.N
		}
	case "&":
		out.N = l.N & r.N
	case "|":
		out.N = l.N | r.N
	case "^":
		out.N = l.N ^ r.N
	case "<<", ">>":
		if r.N < 0 || r.N > 31 {
			return Value{}, errf(ErrSyntax, n.op)
		}
		if n.op == "<<" {
			out.N = l.N << uint(r.N)
		} else {
			out.N = l.N >> uint(r.N)
		}
	}
	// Keep numbers in a range the formats can show.
	const lim = 1 << 40
	if out.N > lim || out.N < -lim {
		out.N %= lim
	}
	return out, nil
}

type funcKind uint8

const (
	fByte funcKind = iota
	fWord
	fSByte
	fSWord
	fPtr
	fPtrWord
	fLo
	fHi
)

var funcs = map[string]funcKind{
	"b": fByte, "peek": fByte, "w": fWord, "peekw": fWord, "sb": fSByte, "sw": fSWord,
	"p": fPtr, "pw": fPtrWord, "lo": fLo, "hi": fHi,
}

type callNode struct {
	fn funcKind
	x  node
}

func (n *callNode) eval(c *evalCtx) (Value, error) {
	v, err := n.x.eval(c)
	if err != nil {
		return Value{}, err
	}
	switch n.fn {
	case fLo:
		return Value{N: v.N & 0xFF, Width: 1}, nil
	case fHi:
		return Value{N: v.N >> 8 & 0xFF, Width: 1}, nil
	case fPtr, fPtrWord:
		b, err := c.read(v.N, 2)
		if err != nil {
			return Value{}, err
		}
		v = Value{N: littleEndian(b), Width: 2}
	}
	size := 1
	if n.fn == fWord || n.fn == fSWord || n.fn == fPtrWord {
		size = 2
	}
	b, err := c.read(v.N, size)
	if err != nil {
		return Value{}, err
	}
	out := Value{N: littleEndian(b), Width: size}
	if n.fn == fSByte || n.fn == fSWord {
		out.Signed = true
		out.N = signExtend(out.N, size)
	}
	return out, nil
}

func signExtend(n int64, width int) int64 {
	bits := uint(width * 8)
	if n&(1<<(bits-1)) != 0 {
		n -= 1 << bits
	}
	return n
}
