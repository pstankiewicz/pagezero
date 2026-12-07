package tools

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Limits of the expression evaluator.
const (
	MaxExprLen   = 1024 // bytes of an expression
	maxExprDepth = 48   // nesting of parentheses, unary operators and calls
	maxExprNodes = 512  // operators and operands of one expression
)

// Errors of the evaluator. They are plain English: the dialogs show them as
// they are, next to the field that has the mistake.
var (
	ErrExprEmpty = errors.New("empty expression")
	ErrExprLong  = errors.New("expression is too long")
	ErrExprDeep  = errors.New("expression is nested too deeply")
	ErrExprBig   = errors.New("expression is too big")
	ErrDivZero   = errors.New("division by zero")
)

// Func is a function a caller adds to the expression language.
type Func func(args []float64) (float64, error)

// Expr is a compiled expression. It is immutable and safe to evaluate from
// several goroutines.
type Expr struct {
	root *node
}

type nodeKind uint8

const (
	nNum nodeKind = iota
	nVar
	nUnary
	nBinary
	nCall
)

type node struct {
	kind nodeKind
	num  float64
	idx  int    // variable index
	op   string // operator
	fn   Func
	name string
	args []*node
}

// Compile parses src. vars are the names of the variables the expression may
// use (for example "x"); they are given to Eval in the same order. extra adds
// functions to the built-in ones. Names are not case sensitive.
//
// The language is a C-like one over 64-bit floating point numbers:
//
//	numbers   123  1.5  1e3  $FF  0xFF  %1010  0b1010  'A'
//	operators + - * / %  **  << >>  &  ^  |  unary - + ~ ! < >
//	          (unary < and > take the low and the high byte, like an assembler)
//	constants pi tau
//	functions sin cos tan asin acos atan atan2 sqrt abs floor ceil round
//	          trunc min max pow exp ln log2 log10 lo hi
//
// The bit operators work on the integer part of their operands.
func Compile(src string, vars []string, extra map[string]Func) (*Expr, error) {
	if len(src) > MaxExprLen {
		return nil, ErrExprLong
	}
	p := &parser{s: src, vars: vars, extra: extra}
	p.next()
	if p.tok.kind == tkEOF {
		return nil, ErrExprEmpty
	}
	n, err := p.expr(0)
	if err != nil {
		return nil, err
	}
	if p.err != nil {
		return nil, p.err
	}
	if p.tok.kind != tkEOF {
		return nil, fmt.Errorf("unexpected %q", p.tok.text)
	}
	return &Expr{root: n}, nil
}

// Eval computes the value for the variables vals.
func (e *Expr) Eval(vals ...float64) (float64, error) {
	return e.root.eval(vals)
}

// EvalString compiles and evaluates src without variables.
func EvalString(src string, extra map[string]Func) (float64, error) {
	e, err := Compile(src, nil, extra)
	if err != nil {
		return 0, err
	}
	return e.Eval()
}

func (n *node) eval(vals []float64) (float64, error) {
	switch n.kind {
	case nNum:
		return n.num, nil
	case nVar:
		if n.idx < len(vals) {
			return vals[n.idx], nil
		}
		return 0, nil
	case nUnary:
		a, err := n.args[0].eval(vals)
		if err != nil {
			return 0, err
		}
		switch n.op {
		case "-":
			return -a, nil
		case "+":
			return a, nil
		case "~":
			return float64(^toInt(a)), nil
		case "!":
			if a == 0 {
				return 1, nil
			}
			return 0, nil
		case "<":
			return float64(toInt(a) & 0xFF), nil
		case ">":
			return float64(toInt(a) >> 8 & 0xFF), nil
		}
	case nBinary:
		a, err := n.args[0].eval(vals)
		if err != nil {
			return 0, err
		}
		b, err := n.args[1].eval(vals)
		if err != nil {
			return 0, err
		}
		return binary(n.op, a, b)
	case nCall:
		args := make([]float64, len(n.args))
		for i, a := range n.args {
			v, err := a.eval(vals)
			if err != nil {
				return 0, err
			}
			args[i] = v
		}
		v, err := n.fn(args)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", n.name, err)
		}
		return v, nil
	}
	return 0, errors.New("bad expression")
}

// toInt is the integer part of v, saturated so that a huge value cannot
// give an undefined conversion.
func toInt(v float64) int64 {
	switch {
	case math.IsNaN(v):
		return 0
	case v >= math.MaxInt64:
		return math.MaxInt64
	case v <= math.MinInt64:
		return math.MinInt64
	}
	return int64(v)
}

func binary(op string, a, b float64) (float64, error) {
	switch op {
	case "+":
		return a + b, nil
	case "-":
		return a - b, nil
	case "*":
		return a * b, nil
	case "/":
		if b == 0 {
			return 0, ErrDivZero
		}
		return a / b, nil
	case "%":
		if b == 0 {
			return 0, ErrDivZero
		}
		return math.Mod(a, b), nil
	case "**":
		return math.Pow(a, b), nil
	case "<<":
		return float64(toInt(a) << uint(min(max(toInt(b), 0), 63))), nil
	case ">>":
		return float64(toInt(a) >> uint(min(max(toInt(b), 0), 63))), nil
	case "&":
		return float64(toInt(a) & toInt(b)), nil
	case "^":
		return float64(toInt(a) ^ toInt(b)), nil
	case "|":
		return float64(toInt(a) | toInt(b)), nil
	}
	return 0, errors.New("bad operator")
}

// ---- scanner ----

type tkKind uint8

const (
	tkEOF tkKind = iota
	tkNum
	tkName
	tkOp
)

type token struct {
	kind tkKind
	text string
	num  float64
}

type parser struct {
	s     string
	pos   int
	tok   token
	err   error
	vars  []string
	extra map[string]Func
	nodes int
	depth int
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
func isNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (p *parser) next() {
	s := p.s
	for p.pos < len(s) && (s[p.pos] == ' ' || s[p.pos] == '\t' || s[p.pos] == '\r' || s[p.pos] == '\n') {
		p.pos++
	}
	if p.pos >= len(s) {
		p.tok = token{kind: tkEOF}
		return
	}
	start := p.pos
	c := s[p.pos]
	prevValue := p.tok.kind == tkNum || p.tok.kind == tkName || p.tok.kind == tkOp && p.tok.text == ")"
	switch {
	case isDigit(c) || c == '.' && p.pos+1 < len(s) && isDigit(s[p.pos+1]):
		p.scanNumber()
	case c == '$' && p.pos+1 < len(s) && isHex(s[p.pos+1]):
		p.pos++
		p.scanRadix(16, start)
	case c == '%' && p.pos+1 < len(s) && (s[p.pos+1] == '0' || s[p.pos+1] == '1') && !prevValue:
		p.pos++
		p.scanRadix(2, start)
	case c == '\'' && p.pos+2 < len(s) && s[p.pos+2] == '\'':
		p.tok = token{kind: tkNum, num: float64(s[p.pos+1]), text: s[start : start+3]}
		p.pos += 3
	case isNameStart(c):
		for p.pos < len(s) && (isNameStart(s[p.pos]) || isDigit(s[p.pos])) {
			p.pos++
		}
		if p.pos-start == 1 && p.pos+1 < len(s) && s[p.pos] == '#' && isDigit(s[p.pos+1]) {
			p.pos += 2 // a sharp note: c#3
		}
		p.tok = token{kind: tkName, text: strings.ToLower(s[start:p.pos])}
	default:
		p.pos++
		if p.pos < len(s) {
			switch two := s[start : p.pos+1]; two {
			case "**", "<<", ">>":
				p.pos++
				p.tok = token{kind: tkOp, text: two}
				return
			}
		}
		p.tok = token{kind: tkOp, text: s[start:p.pos]}
	}
}

func (p *parser) scanNumber() {
	s, start := p.s, p.pos
	if s[p.pos] == '0' && p.pos+2 < len(s) && (s[p.pos+1] == 'x' || s[p.pos+1] == 'X') && isHex(s[p.pos+2]) {
		p.pos += 2
		p.scanRadix(16, start)
		return
	}
	if s[p.pos] == '0' && p.pos+2 < len(s) && (s[p.pos+1] == 'b' || s[p.pos+1] == 'B') && (s[p.pos+2] == '0' || s[p.pos+2] == '1') {
		p.pos += 2
		p.scanRadix(2, start)
		return
	}
	for p.pos < len(s) && (isDigit(s[p.pos]) || s[p.pos] == '.') {
		p.pos++
	}
	if p.pos < len(s) && (s[p.pos] == 'e' || s[p.pos] == 'E') {
		q := p.pos + 1
		if q < len(s) && (s[q] == '+' || s[q] == '-') {
			q++
		}
		if q < len(s) && isDigit(s[q]) {
			for q < len(s) && isDigit(s[q]) {
				q++
			}
			p.pos = q
		}
	}
	v, err := strconv.ParseFloat(s[start:p.pos], 64)
	if err != nil || math.IsInf(v, 0) {
		p.err = fmt.Errorf("bad number %q", s[start:p.pos])
	}
	p.tok = token{kind: tkNum, num: v, text: s[start:p.pos]}
}

func (p *parser) scanRadix(base int, start int) {
	s, from := p.s, p.pos
	var v float64
	for p.pos < len(s) && p.pos-from < 64 {
		c := s[p.pos]
		d := -1
		switch {
		case isDigit(c):
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		}
		if d < 0 || d >= base {
			break
		}
		v = v*float64(base) + float64(d)
		p.pos++
	}
	p.tok = token{kind: tkNum, num: v, text: s[start:p.pos]}
}

// ---- parser ----

func prec(op string) (p int, right bool) {
	switch op {
	case "|":
		return 1, false
	case "^":
		return 2, false
	case "&":
		return 3, false
	case "<<", ">>":
		return 4, false
	case "+", "-":
		return 5, false
	case "*", "/", "%":
		return 6, false
	case "**":
		return 8, true
	}
	return 0, false
}

func (p *parser) count() error {
	p.nodes++
	if p.nodes > maxExprNodes {
		return ErrExprBig
	}
	return nil
}

func (p *parser) expr(min int) (*node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxExprDepth {
		return nil, ErrExprDeep
	}
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.tok.kind == tkOp {
		pr, right := prec(p.tok.text)
		if pr == 0 || pr < min {
			break
		}
		op := p.tok.text
		p.next()
		nextMin := pr + 1
		if right {
			nextMin = pr
		}
		r, err := p.expr(nextMin)
		if err != nil {
			return nil, err
		}
		if err := p.count(); err != nil {
			return nil, err
		}
		left = &node{kind: nBinary, op: op, args: []*node{left, r}}
	}
	return left, nil
}

func (p *parser) unary() (*node, error) {
	if p.err != nil {
		return nil, p.err
	}
	if err := p.count(); err != nil {
		return nil, err
	}
	t := p.tok
	switch t.kind {
	case tkNum:
		p.next()
		return &node{kind: nNum, num: t.num}, nil
	case tkName:
		return p.name()
	case tkOp:
		switch t.text {
		case "(":
			p.next()
			n, err := p.expr(0)
			if err != nil {
				return nil, err
			}
			if p.tok.kind != tkOp || p.tok.text != ")" {
				return nil, errors.New("missing )")
			}
			p.next()
			return n, nil
		case "-", "+", "~", "!", "<", ">":
			p.next()
			// A unary operator binds looser than ** (-2**2 is -4).
			a, err := p.expr(7)
			if err != nil {
				return nil, err
			}
			return &node{kind: nUnary, op: t.text, args: []*node{a}}, nil
		}
	case tkEOF:
		return nil, errors.New("unexpected end of expression")
	}
	return nil, fmt.Errorf("unexpected %q", t.text)
}

var constants = map[string]float64{"pi": math.Pi, "tau": 2 * math.Pi}

func (p *parser) name() (*node, error) {
	t := p.tok
	p.next()
	if p.tok.kind == tkOp && p.tok.text == "(" {
		fn := p.lookup(t.text)
		if fn == nil {
			return nil, fmt.Errorf("unknown function %q", t.text)
		}
		p.next()
		var args []*node
		if p.tok.kind != tkOp || p.tok.text != ")" {
			for {
				a, err := p.expr(0)
				if err != nil {
					return nil, err
				}
				args = append(args, a)
				if len(args) > 8 {
					return nil, ErrExprBig
				}
				if p.tok.kind == tkOp && p.tok.text == "," {
					p.next()
					continue
				}
				break
			}
		}
		if p.tok.kind != tkOp || p.tok.text != ")" {
			return nil, errors.New("missing )")
		}
		p.next()
		return &node{kind: nCall, name: t.text, fn: fn, args: args}, nil
	}
	for i, v := range p.vars {
		if strings.EqualFold(v, t.text) {
			return &node{kind: nVar, idx: i}, nil
		}
	}
	if v, ok := constants[t.text]; ok {
		return &node{kind: nNum, num: v}, nil
	}
	if v, ok := noteFreq(t.text); ok {
		return &node{kind: nNum, num: v}, nil
	}
	return nil, fmt.Errorf("unknown name %q", t.text)
}

func (p *parser) lookup(name string) Func {
	if f, ok := p.extra[name]; ok {
		return f
	}
	return builtin(name)
}

func fn1(f func(float64) float64) Func {
	return func(a []float64) (float64, error) {
		if len(a) != 1 {
			return 0, errors.New("needs 1 argument")
		}
		return f(a[0]), nil
	}
}

func fn2(f func(a, b float64) float64) Func {
	return func(a []float64) (float64, error) {
		if len(a) != 2 {
			return 0, errors.New("needs 2 arguments")
		}
		return f(a[0], a[1]), nil
	}
}

func builtin(name string) Func {
	switch name {
	case "sin":
		return fn1(math.Sin)
	case "cos":
		return fn1(math.Cos)
	case "tan":
		return fn1(math.Tan)
	case "asin":
		return fn1(math.Asin)
	case "acos":
		return fn1(math.Acos)
	case "atan":
		return fn1(math.Atan)
	case "atan2":
		return fn2(math.Atan2)
	case "sqrt":
		return fn1(math.Sqrt)
	case "abs":
		return fn1(math.Abs)
	case "floor":
		return fn1(math.Floor)
	case "ceil":
		return fn1(math.Ceil)
	case "round":
		return fn1(math.Round)
	case "trunc", "int":
		return fn1(math.Trunc)
	case "min":
		return fn2(math.Min)
	case "max":
		return fn2(math.Max)
	case "pow":
		return fn2(math.Pow)
	case "exp":
		return fn1(math.Exp)
	case "ln":
		return fn1(math.Log)
	case "log2":
		return fn1(math.Log2)
	case "log10":
		return fn1(math.Log10)
	case "lo":
		return fn1(func(a float64) float64 { return float64(toInt(a) & 0xFF) })
	case "hi":
		return fn1(func(a float64) float64 { return float64(toInt(a) >> 8 & 0xFF) })
	}
	return nil
}
