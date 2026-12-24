package emu

import (
	"fmt"
	"strings"

	"pagezero/internal/vice/binmon"
)

// Conditions of breakpoints and watchpoints on the built-in machine use the
// grammar of VICE's monitor expressions, so a condition written for VICE
// works here too: registers A, X, Y, SP, PC, RL (the raster line), CY (the
// cycle in the line) and FL (the flags); numbers in hexadecimal ($20, or
// plain 20 as VICE reads it) or binary (%0010); memory as @bank:address
// (@cpu:$d012, @io:...,
// @ram:..., @rom:...) or @address; comparisons == != < > <= >=, && and ||,
// + - * / and parentheses. The parser is a hand-written recursive descent
// over at most binmon.MaxCondition bytes, linear in the length.

// condEnv is what a condition reads.
type condEnv interface {
	reg(r condReg) int
	mem(bank byte, addr uint16) int
}

type condReg uint8

const (
	regA condReg = iota
	regX
	regY
	regSP
	regPC
	regFL
	regRL
	regCY
)

// Memory banks of a condition.
const (
	bankCPU byte = iota
	bankRAM
	bankROM
	bankIO
)

type condOp uint8

const (
	opNum condOp = iota
	opReg
	opMem
	opNeg
	opAdd
	opSub
	opMul
	opDiv
	opEq
	opNe
	opLt
	opGt
	opLe
	opGe
	opAnd
	opOr
)

// cond is a compiled condition: a tree of nodes in one slice.
type cond struct {
	text  string
	nodes []condNode
	root  int
}

type condNode struct {
	op   condOp
	a, b int // children
	v    int // opNum: the value; opReg: the register; opMem: the address
	bank byte
}

// errCond is wrapped by every error of compileCond.
var errCond = binmon.ErrCondition

// maxCondNodes bounds the tree (the text is at most MaxCondition bytes).
const maxCondNodes = 256

// compileCond checks and compiles a condition; "" compiles to nil.
func compileCond(text string) (*cond, error) {
	text, err := binmon.ValidateCondition(text)
	if err != nil || text == "" {
		return nil, err
	}
	p := &condParser{s: text, c: &cond{text: text}}
	root, err := p.or()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i < len(p.s) {
		return nil, fmt.Errorf("%w: unexpected %q", errCond, p.s[p.i:])
	}
	p.c.root = root
	return p.c, nil
}

type condParser struct {
	s     string
	i     int
	c     *cond
	depth int
}

func (p *condParser) space() {
	for p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++
	}
}

func (p *condParser) peek(tok string) bool {
	p.space()
	return strings.HasPrefix(p.s[p.i:], tok)
}

func (p *condParser) take(tok string) bool {
	if p.peek(tok) {
		p.i += len(tok)
		return true
	}
	return false
}

func (p *condParser) node(n condNode) (int, error) {
	if len(p.c.nodes) >= maxCondNodes {
		return 0, fmt.Errorf("%w: too long", errCond)
	}
	p.c.nodes = append(p.c.nodes, n)
	return len(p.c.nodes) - 1, nil
}

func (p *condParser) binary(next func() (int, error), ops []string, codes []condOp) (int, error) {
	a, err := next()
	if err != nil {
		return 0, err
	}
	for {
		found := -1
		for k, o := range ops {
			if p.take(o) {
				found = k
				break
			}
		}
		if found < 0 {
			return a, nil
		}
		b, err := next()
		if err != nil {
			return 0, err
		}
		if a, err = p.node(condNode{op: codes[found], a: a, b: b}); err != nil {
			return 0, err
		}
	}
}

func (p *condParser) or() (int, error) {
	return p.binary(p.and, []string{"||"}, []condOp{opOr})
}

func (p *condParser) and() (int, error) {
	return p.binary(p.cmp, []string{"&&"}, []condOp{opAnd})
}

func (p *condParser) cmp() (int, error) {
	return p.binary(p.sum, []string{"==", "!=", "<=", ">=", "<", ">"}, []condOp{opEq, opNe, opLe, opGe, opLt, opGt})
}

func (p *condParser) sum() (int, error) {
	return p.binary(p.product, []string{"+", "-"}, []condOp{opAdd, opSub})
}

func (p *condParser) product() (int, error) {
	return p.binary(p.unary, []string{"*", "/"}, []condOp{opMul, opDiv})
}

func (p *condParser) unary() (int, error) {
	if p.take("-") {
		a, err := p.unary()
		if err != nil {
			return 0, err
		}
		return p.node(condNode{op: opNeg, a: a})
	}
	return p.atom()
}

func (p *condParser) atom() (int, error) {
	p.space()
	if p.i >= len(p.s) {
		return 0, fmt.Errorf("%w: the condition ends too early", errCond)
	}
	switch c := p.s[p.i]; {
	case c == '(':
		p.i++
		p.depth++
		if p.depth > 32 {
			return 0, fmt.Errorf("%w: too many parentheses", errCond)
		}
		a, err := p.or()
		if err != nil {
			return 0, err
		}
		if !p.take(")") {
			return 0, fmt.Errorf("%w: ) expected", errCond)
		}
		p.depth--
		return a, nil
	case c == '@':
		p.i++
		bank := bankCPU
		if j := strings.IndexByte(p.s[p.i:], ':'); j > 0 && j <= 4 {
			switch strings.ToLower(p.s[p.i : p.i+j]) {
			case "cpu":
			case "ram":
				bank = bankRAM
			case "rom":
				bank = bankROM
			case "io":
				bank = bankIO
			default:
				return 0, fmt.Errorf("%w: unknown memory bank %q", errCond, p.s[p.i:p.i+j])
			}
			p.i += j + 1
		}
		v, err := p.number()
		if err != nil {
			return 0, err
		}
		if v > 0xFFFF {
			return 0, fmt.Errorf("%w: address over $ffff", errCond)
		}
		return p.node(condNode{op: opMem, v: v, bank: bank})
	case c == '$' || c == '%' || isHex(c):
		if r, ok := p.register(); ok {
			return p.node(condNode{op: opReg, v: int(r)})
		}
		v, err := p.number()
		if err != nil {
			return 0, err
		}
		return p.node(condNode{op: opNum, v: v})
	default:
		if r, ok := p.register(); ok {
			return p.node(condNode{op: opReg, v: int(r)})
		}
	}
	return 0, fmt.Errorf("%w: unexpected %q", errCond, p.s[p.i:])
}

// register reads a register name that is a whole word.
func (p *condParser) register() (condReg, bool) {
	j := p.i
	for j < len(p.s) && isAlpha(p.s[j]) {
		j++
	}
	if j < len(p.s) && isDigit(p.s[j]) {
		return 0, false // a number like A0 or 1F
	}
	var r condReg
	switch strings.ToUpper(p.s[p.i:j]) {
	case "A":
		r = regA
	case "X":
		r = regX
	case "Y":
		r = regY
	case "SP":
		r = regSP
	case "PC":
		r = regPC
	case "FL":
		r = regFL
	case "RL":
		r = regRL
	case "CY":
		r = regCY
	default:
		return 0, false
	}
	p.i = j
	return r, true
}

// number reads $hex, %binary or a plain (hexadecimal) number.
func (p *condParser) number() (int, error) {
	p.space()
	base := 16
	switch {
	case p.take("$"):
	case p.take("%"):
		base = 2
	}
	v, n := 0, 0
	for p.i < len(p.s) {
		d := digit(p.s[p.i])
		if d < 0 || d >= base {
			break
		}
		v = v*base + d
		if v > 0xFFFFFF {
			return 0, fmt.Errorf("%w: number too large", errCond)
		}
		p.i++
		n++
	}
	if n == 0 {
		return 0, fmt.Errorf("%w: a number is expected", errCond)
	}
	return v, nil
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool   { return digit(c) >= 0 && digit(c) < 16 }

func digit(c byte) int {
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

// eval evaluates the condition: true when it holds. It does not allocate.
func (c *cond) eval(env condEnv) bool {
	if c == nil {
		return true
	}
	v, ok := c.value(c.root, env)
	return ok && v != 0
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// value computes a node; false on a division by zero.
func (c *cond) value(i int, env condEnv) (int, bool) {
	n := &c.nodes[i]
	switch n.op {
	case opNum:
		return n.v, true
	case opReg:
		return env.reg(condReg(n.v)), true
	case opMem:
		return env.mem(n.bank, uint16(n.v)), true
	case opNeg:
		a, ok := c.value(n.a, env)
		return -a, ok
	}
	a, ok := c.value(n.a, env)
	if !ok {
		return 0, false
	}
	// && and || short-circuit like VICE's.
	switch n.op {
	case opAnd:
		if a == 0 {
			return 0, true
		}
	case opOr:
		if a != 0 {
			return 1, true
		}
	}
	b, ok := c.value(n.b, env)
	if !ok {
		return 0, false
	}
	switch n.op {
	case opAdd:
		return a + b, true
	case opSub:
		return a - b, true
	case opMul:
		return a * b, true
	case opDiv:
		if b == 0 {
			return 0, true // VICE's monitor gives 0 too
		}
		return a / b, true
	case opEq:
		return b2i(a == b), true
	case opNe:
		return b2i(a != b), true
	case opLt:
		return b2i(a < b), true
	case opGt:
		return b2i(a > b), true
	case opLe:
		return b2i(a <= b), true
	case opGe:
		return b2i(a >= b), true
	case opAnd, opOr:
		return b2i(b != 0), true
	}
	return 0, false
}
