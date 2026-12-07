package addrref

import (
	"math"
	"strings"
)

// Why says why a reference has no known address.
type Why string

// The reasons.
const (
	WhyNone      Why = ""
	WhyUndefined Why = "undefined" // the name is defined nowhere the editor can see
	WhyLabel     Why = "label"     // a label of the project: its address is known after a build
	WhyDynamic   Why = "dynamic"   // PEEK, a function or another run-time value
	WhyVariable  Why = "variable"  // a BASIC variable that is not constant
	WhyAmbiguous Why = "ambiguous" // the name belongs to more than one cell
	WhyRange     Why = "range"     // the value is not an address of 0 to 65535
	WhySyntax    Why = "syntax"    // not a simple expression
	WhyMulti     Why = "multi"     // defined more than once with different values
	WhyCycle     Why = "cycle"     // defined by itself
)

// Part says that only one byte of an address is meant: <label or >label.
type Part string

// The parts.
const (
	PartNone Part = ""
	PartLo   Part = "lo"
	PartHi   Part = "hi"
)

// Via says how the address was found.
type Via string

// The ways.
const (
	ViaNumber   Via = "number"
	ViaExpr     Via = "expr"
	ViaSymbol   Via = "symbol"
	ViaCodeName Via = "name"
	ViaField    Via = "field"
)

// SymInfo is a symbol of the project the caller knows the value of.
type SymInfo struct {
	Value int64
	// Label says the symbol is an address in the program (a label) and not a
	// constant.
	Label bool
}

// Env is what the resolver asks the window: the symbols of the project and
// the names of headers and libraries. Every function may be nil.
type Env struct {
	// Symbol finds a symbol of the project by name: a label with the
	// address of the last build, a constant, a macro.
	Symbol func(name string) (SymInfo, bool)
	// CodeName gives the addresses of a built-in code name (EXTCOL, CHROUT);
	// more than one means the name is ambiguous.
	CodeName func(name string, fold bool) []int
	// Field gives the address of a member of a register block: base "VIC",
	// path "bordercolor" (cc65).
	Field func(base, path string) (int64, bool)
	// Base gives the address of a register block: "VIC" is $D000.
	Base func(name string) (int64, bool)
}

// value is the result of an evaluation.
type value struct {
	v      float64
	ok     bool
	why    Why
	detail string
	name   string // the first name that took part
	via    Via
	label  bool // a label of the project took part
	cands  []int
	cell   bool // the expression names the cell at the address (a deref, a mapped variable)
}

func known(v float64) value { return value{v: v, ok: true} }
func unknown(w Why, detail string) value {
	return value{why: w, detail: detail}
}

// merge combines the flags of two operands.
func merge(a, b value, v float64, ok bool) value {
	out := value{v: v, ok: ok, name: a.name, via: a.via, label: a.label || b.label, cell: a.cell || b.cell}
	if out.name == "" {
		out.name, out.via = b.name, b.via
	}
	if !ok {
		switch {
		case !a.ok:
			out.why, out.detail, out.cands = a.why, a.detail, a.cands
		default:
			out.why, out.detail, out.cands = b.why, b.detail, b.cands
		}
	}
	return out
}

const maxDepth = 8

type ev struct {
	toks  []token
	pos   int
	lang  string
	r     rules
	env   *Env
	doc   *Doc
	depth int
	guard map[string]bool
	// where the use is, for the BASIC variables that must be assigned before.
	useLine, useCol int
	// memo and budget are shared by the evaluators of one resolution: a name
	// is worked out once, and the whole work is capped.
	memo   map[string]value
	budget *int
}

// maxSteps caps the names looked up by one resolution.
const maxSteps = 4000

// spend takes one step from the budget; false when it is used up.
func (e *ev) spend() bool {
	if e.budget == nil {
		n := maxSteps
		e.budget = &n
	}
	*e.budget--
	return *e.budget >= 0
}

func (e *ev) peek() (token, bool) {
	if e.pos < len(e.toks) {
		return e.toks[e.pos], true
	}
	return token{}, false
}

// evalTokens evaluates a whole token list as one expression.
func (e *ev) evalTokens(toks []token) value {
	e.toks, e.pos = toks, 0
	if len(toks) == 0 {
		return unknown(WhySyntax, "")
	}
	v := e.expr(0)
	if e.pos != len(e.toks) && v.why != WhyDynamic {
		return unknown(WhySyntax, "")
	}
	return v
}

// binary operator precedences.
func (e *ev) prec(op string) int {
	switch op {
	case "|":
		return 1
	case "^":
		if e.r.basic {
			return 8
		}
		return 2
	case "&":
		return 3
	case "<<", ">>":
		return 4
	case "+", "-":
		return 5
	case "*", "/", "%":
		return 6
	}
	return -1
}

func (e *ev) expr(min int) value {
	left := e.unary()
	for {
		t, ok := e.peek()
		if !ok || t.kind != tOp {
			return left
		}
		p := e.prec(t.text)
		if p < 0 || p < min {
			return left
		}
		e.pos++
		next := p + 1
		if e.r.basic && t.text == "^" {
			next = p // right associative
		}
		right := e.expr(next)
		left = e.binary(t.text, left, right)
	}
}

func (e *ev) binary(op string, a, b value) value {
	if !a.ok || !b.ok {
		return merge(a, b, 0, false)
	}
	x, y := a.v, b.v
	var r float64
	needInt := op != "+" && op != "-" && op != "*" && op != "/" && op != "^"
	if needInt && (x != math.Trunc(x) || y != math.Trunc(y)) {
		return unknown(WhySyntax, "")
	}
	switch op {
	case "+":
		r = x + y
	case "-":
		r = x - y
	case "*":
		r = x * y
	case "/":
		if y == 0 {
			return unknown(WhySyntax, "")
		}
		r = x / y
		if !e.r.basic {
			r = math.Trunc(r) // integer division
		}
	case "%":
		if y == 0 {
			return unknown(WhySyntax, "")
		}
		r = float64(int64(x) % int64(y))
	case "<<":
		if y < 0 || y > 32 {
			return unknown(WhyRange, "")
		}
		r = float64(int64(x) << uint(y))
	case ">>":
		if y < 0 || y > 32 {
			return unknown(WhyRange, "")
		}
		r = float64(int64(x) >> uint(y))
	case "&":
		r = float64(int64(x) & int64(y))
	case "|":
		r = float64(int64(x) | int64(y))
	case "^":
		if e.r.basic {
			if y < 0 || y > 16 || x != math.Trunc(x) {
				return unknown(WhySyntax, "")
			}
			r = math.Pow(x, y)
		} else {
			r = float64(int64(x) ^ int64(y))
		}
	}
	if math.Abs(r) > 1e12 {
		return unknown(WhyRange, "")
	}
	return merge(a, b, r, true)
}

// typeWords are the words that make a parenthesis a C cast.
var typeWords = map[string]bool{
	"unsigned": true, "signed": true, "char": true, "int": true, "short": true, "long": true,
	"volatile": true, "const": true, "void": true, "struct": true, "uint8_t": true, "uint16_t": true,
	"int8_t": true, "int16_t": true, "size_t": true, "byte": true, "word": true, "uword": true, "ubyte": true,
}

// castAt reports whether the '(' at the position starts a cast and returns
// the position after its ')'. A cast has only names and stars inside, a star
// or a type word among them.
func (e *ev) castAt(i int) (end int, pointer bool, ok bool) {
	if !(e.r.c) {
		return 0, false, false
	}
	j := i + 1
	words, stars, types := 0, 0, 0
	for j < len(e.toks) {
		t := e.toks[j]
		switch {
		case t.kind == tIdent:
			words++
			if typeWords[t.text] {
				types++
			}
		case t.isOp("*"):
			stars++
		case t.isOp(")"):
			if words == 0 || stars == 0 && types == 0 {
				return 0, false, false
			}
			// What follows must start an operand.
			if j+1 >= len(e.toks) {
				return 0, false, false
			}
			n := e.toks[j+1]
			if n.kind == tNum || n.kind == tIdent || n.isOp("(") || n.isOp("-") || n.isOp("*") || n.isOp("~") {
				return j + 1, stars > 0, true
			}
			return 0, false, false
		default:
			return 0, false, false
		}
		j++
	}
	return 0, false, false
}

func (e *ev) unary() value {
	t, ok := e.peek()
	if !ok {
		return unknown(WhySyntax, "")
	}
	if t.kind == tOp {
		switch t.text {
		case "-", "+", "~", "!":
			e.pos++
			v := e.unary()
			if !v.ok {
				return v
			}
			switch t.text {
			case "-":
				v.v = -v.v
			case "~":
				v.v = float64(^int64(v.v))
			case "!":
				if v.v == 0 {
					v.v = 1
				} else {
					v.v = 0
				}
			}
			return v
		case "<", ">":
			if e.r.asm {
				e.pos++
				v := e.unary()
				if !v.ok {
					return v
				}
				n := int64(v.v)
				if t.text == "<" {
					v.v = float64(n & 0xFF)
				} else {
					v.v = float64(n >> 8 & 0xFF)
				}
				return v
			}
		case "*":
			if e.r.asm {
				e.pos++
				return unknown(WhyDynamic, "*")
			}
			// C and Prog8: the cell a pointer points to.
			e.pos++
			v := e.unary()
			v.cell = true
			return v
		case "(":
			if end, _, ok := e.castAt(e.pos); ok {
				e.pos = end
				return e.unary()
			}
			e.pos++
			v := e.expr(0)
			if n, ok := e.peek(); ok && n.isOp(")") {
				e.pos++
			} else if v.why != WhyDynamic {
				return unknown(WhySyntax, "")
			}
			return v
		}
		return unknown(WhySyntax, "")
	}
	e.pos++
	switch t.kind {
	case tNum:
		return known(t.num)
	case tIdent:
		return e.identifier(t)
	}
	return unknown(WhySyntax, "")
}

// skipParens skips a balanced parenthesis group that starts at the current
// position (the arguments of a function that is not evaluated).
func (e *ev) skipParens() {
	t, ok := e.peek()
	if !ok || !t.isOp("(") {
		return
	}
	depth := 0
	for e.pos < len(e.toks) {
		switch {
		case e.toks[e.pos].isOp("("):
			depth++
		case e.toks[e.pos].isOp(")"):
			depth--
		}
		e.pos++
		if depth == 0 {
			return
		}
	}
}

var loFuncs = map[string]bool{"lo": true, "lobyte": true, ".lobyte": true, "lsb": true, "<": true}
var hiFuncs = map[string]bool{"hi": true, "hibyte": true, ".hibyte": true, "msb": true}

func (e *ev) identifier(t token) value {
	if t.kw {
		// PEEK, a function of BASIC: the value is known only at run time.
		e.skipParens()
		return unknown(WhyDynamic, t.text)
	}
	low := strings.ToLower(t.text)
	if n, ok := e.peek(); ok && n.isOp("(") {
		if loFuncs[low] || hiFuncs[low] {
			e.pos++
			v := e.expr(0)
			if x, ok := e.peek(); ok && x.isOp(")") {
				e.pos++
			} else if v.why != WhyDynamic {
				return unknown(WhySyntax, "")
			}
			if !v.ok {
				return v
			}
			n := int64(v.v)
			if loFuncs[low] {
				v.v = float64(n & 0xFF)
			} else {
				v.v = float64(n >> 8 & 0xFF)
			}
			return v
		}
		if e.lang == LangC || e.lang == LangProg8 {
			// A function call or a function-like macro: not a constant.
			e.skipParens()
			return unknown(WhyDynamic, t.text)
		}
	}
	return e.name(t)
}
