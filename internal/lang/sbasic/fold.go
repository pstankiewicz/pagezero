package sbasic

import (
	"math"
	"strconv"
	"strings"
)

// foldValue is a constant a condition folds to.
type foldValue struct {
	str bool
	n   float64
	s   string
}

// folder evaluates a condition made only of numbers, strings and consts with
// the BASIC V2 operators (+ - * /, comparisons, NOT, AND, OR). Anything else
// (a variable, a function, ^) makes it not constant. One left to right pass:
// linear in the number of tokens.
type folder struct {
	c      *compiler
	toks   []tok
	pos    int
	bad    bool
	strict bool // only whole numbers within +-2^31, exact divisions: the C64 computes the same
	errAt  int  // index of the token where it went wrong
}

const foldLimit = 1 << 31

// whole reports whether a number is safe to compute here as the C64 would.
func whole(n float64) bool {
	return n == math.Trunc(n) && n > -foldLimit && n < foldLimit
}

// foldCond returns the truth of cond when it folds to a constant.
func (c *compiler) foldCond(cond []tok) (truth, ok bool) {
	if len(cond) == 0 {
		return false, false
	}
	f := &folder{c: c, toks: cond}
	v := f.or()
	if f.bad || f.pos != len(f.toks) || v.str {
		return false, false
	}
	return v.n != 0, true
}

func (f *folder) fail() foldValue {
	if !f.bad {
		f.errAt = f.pos - 1
		if f.errAt < 0 {
			f.errAt = 0
		}
		if f.errAt >= len(f.toks) {
			f.errAt = len(f.toks) - 1
		}
	}
	f.bad = true
	return foldValue{}
}

// foldConst evaluates a const expression: whole numbers and strings. On
// failure it returns the offending token.
func (c *compiler) foldConst(toks []tok) (foldValue, *tok) {
	f := &folder{c: c, toks: toks, strict: true}
	v := f.or()
	if !f.bad && f.pos != len(toks) {
		f.pos++
		f.fail()
	}
	if f.bad {
		return foldValue{}, &toks[f.errAt]
	}
	return v, nil
}

func (f *folder) peek() tok {
	if f.pos < len(f.toks) {
		return f.toks[f.pos]
	}
	return tok{}
}

func (f *folder) kw(text string) bool {
	if t := f.peek(); f.pos < len(f.toks) && t.kind == kKw && t.text == text {
		f.pos++
		return true
	}
	return false
}

func (f *folder) op(text string) bool {
	if t := f.peek(); f.pos < len(f.toks) && isOp(t, text) {
		f.pos++
		return true
	}
	return false
}

// word16 converts a value for AND, OR and NOT: BASIC V2 uses 16-bit integers.
func word16(v foldValue) (int16, bool) {
	if v.str || v.n < -32768 || v.n > 32767 {
		return 0, false
	}
	return int16(math.Trunc(v.n)), true
}

func (f *folder) or() foldValue {
	v := f.and()
	for !f.bad && f.kw("or") {
		w := f.and()
		a, ok1 := word16(v)
		b, ok2 := word16(w)
		if !ok1 || !ok2 {
			return f.fail()
		}
		v = foldValue{n: float64(a | b)}
	}
	return v
}

func (f *folder) and() foldValue {
	v := f.not()
	for !f.bad && f.kw("and") {
		w := f.not()
		a, ok1 := word16(v)
		b, ok2 := word16(w)
		if !ok1 || !ok2 {
			return f.fail()
		}
		v = foldValue{n: float64(a & b)}
	}
	return v
}

func (f *folder) not() foldValue {
	if f.kw("not") {
		v := f.not()
		a, ok := word16(v)
		if !ok {
			return f.fail()
		}
		return foldValue{n: float64(^a)}
	}
	return f.cmp()
}

var cmpOps = map[string]struct{ lt, eq, gt bool }{
	"<": {true, false, false}, ">": {false, false, true}, "=": {false, true, false},
	"<>": {true, false, true}, "><": {true, false, true},
	"<=": {true, true, false}, "=<": {true, true, false},
	">=": {false, true, true}, "=>": {false, true, true},
}

func (f *folder) cmp() foldValue {
	v := f.add()
	for !f.bad && f.pos < len(f.toks) && f.toks[f.pos].kind == kOp {
		m, ok := cmpOps[f.toks[f.pos].text]
		if !ok {
			break
		}
		f.pos++
		w := f.add()
		if f.bad || v.str != w.str {
			return f.fail()
		}
		d := 0
		if v.str {
			switch {
			case v.s < w.s:
				d = -1
			case v.s > w.s:
				d = 1
			}
		} else {
			switch {
			case v.n < w.n:
				d = -1
			case v.n > w.n:
				d = 1
			}
		}
		hit := d < 0 && m.lt || d == 0 && m.eq || d > 0 && m.gt
		v = foldValue{}
		if hit {
			v.n = -1
		}
	}
	return v
}

func (f *folder) add() foldValue {
	v := f.mul()
	for !f.bad {
		plus := f.op("+")
		if !plus && !f.op("-") {
			break
		}
		w := f.mul()
		switch {
		case f.bad || v.str != w.str:
			return f.fail()
		case v.str && plus:
			v = foldValue{str: true, s: v.s + w.s}
		case v.str:
			return f.fail()
		case plus:
			v.n += w.n
		default:
			v.n -= w.n
		}
		if f.strict && !v.str && !whole(v.n) {
			return f.fail()
		}
	}
	return v
}

func (f *folder) mul() foldValue {
	v := f.unary()
	for !f.bad {
		times := f.op("*")
		if !times && !f.op("/") {
			break
		}
		w := f.unary()
		switch {
		case f.bad || v.str || w.str:
			return f.fail()
		case times:
			v.n *= w.n
		case w.n == 0:
			return f.fail()
		default:
			v.n /= w.n
		}
		if f.strict && !whole(v.n) {
			return f.fail()
		}
	}
	return v
}

func (f *folder) unary() foldValue {
	if f.op("-") {
		v := f.unary()
		if v.str {
			return f.fail()
		}
		v.n = -v.n
		return v
	}
	return f.primary()
}

func (f *folder) primary() foldValue {
	if f.pos >= len(f.toks) {
		return f.fail()
	}
	t := f.toks[f.pos]
	f.pos++
	if t.kind == kName {
		val, ok := f.c.consts[t.text]
		if !ok {
			return f.fail()
		}
		if val[0] == '"' {
			return foldValue{str: true, s: unquote(val)}
		}
		n, err := strconv.ParseFloat(val, 64)
		if err != nil || f.strict && !whole(n) {
			return f.fail()
		}
		return foldValue{n: n}
	}
	switch {
	case t.kind == kNum:
		n, err := strconv.ParseFloat(t.text, 64)
		if err != nil || f.strict && !whole(n) {
			return f.fail()
		}
		return foldValue{n: n}
	case t.kind == kStr:
		return foldValue{str: true, s: unquote(t.text)}
	case isOp(t, "("):
		v := f.or()
		if !f.op(")") {
			return f.fail()
		}
		return v
	}
	return f.fail()
}

// unquote drops the quotes of a string token (the closing one may be absent).
func unquote(s string) string {
	s = strings.TrimPrefix(s, `"`)
	return strings.TrimSuffix(s, `"`)
}

// maxFoldTokens bounds the work of foldRuns on one statement.
const maxFoldTokens = 600

// runFolder computes constant runs of an expression the way BASIC V2 would:
// whole numbers only, + - * / and parentheses, left to right.
type runFolder struct{ toks []tok }

func (r *runFolder) number(i int) (float64, bool) {
	if i >= len(r.toks) || r.toks[i].kind != kNum {
		return 0, false
	}
	n, err := strconv.ParseFloat(r.toks[i].text, 64)
	if err != nil || !whole(n) {
		return 0, false
	}
	return n, true
}

func (r *runFolder) op(i int, text string) bool { return i < len(r.toks) && isOp(r.toks[i], text) }

// factor is a number or a parenthesized constant expression.
func (r *runFolder) factor(i int) (float64, int, bool) {
	if n, ok := r.number(i); ok {
		return n, i + 1, true
	}
	if r.op(i, "(") {
		v, end, ok := r.sum(i + 1)
		if ok && r.op(end, ")") {
			return v, end + 1, true
		}
	}
	return 0, i, false
}

// term is factor { (*|/) factor }, whole: a factor that is not constant, or
// an ^ after it, makes it fail.
func (r *runFolder) term(i int) (float64, int, bool) {
	v, end, ok := r.factor(i)
	for ok {
		times := r.op(end, "*")
		if !times && !r.op(end, "/") {
			break
		}
		w, e, ok2 := r.factor(end + 1)
		if !ok2 {
			return 0, i, false
		}
		if times {
			v *= w
		} else {
			if w == 0 || v/w != math.Trunc(v/w) {
				return 0, i, false
			}
			v /= w
		}
		if !whole(v) {
			return 0, i, false
		}
		end = e
	}
	if !ok || r.op(end, "^") {
		return 0, i, false
	}
	return v, end, true
}

// sum is the longest constant prefix term { (+|-) term } from i.
func (r *runFolder) sum(i int) (float64, int, bool) {
	v, end, ok := r.term(i)
	if !ok {
		return 0, i, false
	}
	for {
		plus := r.op(end, "+")
		if !plus && !r.op(end, "-") {
			return v, end, true
		}
		w, e, ok := r.term(end + 1)
		if !ok {
			return v, end, true
		}
		nv := v - w
		if plus {
			nv = v + w
		}
		if !whole(nv) {
			return v, end, true
		}
		v = nv
		end = e
	}
}

var startOps = map[string]bool{"(": true, ",": true, "=": true, ";": true, "<": true, ">": true,
	"<>": true, "><": true, "<=": true, "=<": true, ">=": true, "=>": true}

var parenKw = map[string]bool{"print": true, "to": true, "step": true, "then": true}

// foldRuns replaces constant arithmetic in an expression: a constant prefix
// of an expression (peek(63+1) becomes peek(64), map+20+o becomes 49172+o),
// or a constant product after + or -. Nothing that could change a result is
// touched: no reordering, no inexact division, nothing next to ^.
func foldRuns(toks []tok) []tok {
	if len(toks) > maxFoldTokens {
		return toks
	}
	r := &runFolder{toks: toks}
	var out []tok
	changed := false
	for i := 0; i < len(toks); {
		t := toks[i]
		if t.kind == kNum || isOp(t, "(") {
			var prev, prev2 *tok
			if n := len(out); n > 0 {
				prev = &out[n-1]
				if n > 1 {
					prev2 = &out[n-2]
				}
			}
			var v float64
			end, ok := i, false
			switch {
			case foldStart(prev, t):
				v, end, ok = r.sum(i)
			case prev != nil && (isOp(*prev, "+") || isOp(*prev, "-")) && prev2 != nil && valueEnd(*prev2):
				v, end, ok = r.term(i)
				if ok && v < 0 {
					ok = false
				}
			}
			if ok && end-i > 1 && !(v < 0 && r.op(end, "^")) {
				out = append(out, mk(kNum, strconv.FormatFloat(v, 'f', -1, 64), t))
				i = end
				changed = true
				continue
			}
		}
		out = append(out, t)
		i++
	}
	if !changed {
		return toks
	}
	return out
}

// valueEnd reports whether a token ends a value, so a following + or - is
// binary.
func valueEnd(t tok) bool {
	return t.kind == kNum || t.kind == kName || t.kind == kStr || isOp(t, ")")
}

// foldStart reports whether a constant expression starting with first at
// the token after prev is a whole expression operand: a start, not the right
// side of an operator.
func foldStart(prev *tok, first tok) bool {
	switch {
	case prev == nil, prev.kind == kColon:
		return true
	case prev.kind == kKw:
		return !isOp(first, "(") || parenKw[prev.text] || prev.text == "and" || prev.text == "or" || prev.text == "not"
	case prev.kind == kOp:
		return startOps[prev.text]
	}
	return false
}

// foldValueOf evaluates tokens with the constant folder (for tests).
func (c *compiler) foldValueOf(toks []tok) (foldValue, bool) {
	f := &folder{c: c, toks: toks}
	v := f.or()
	return v, !f.bad && f.pos == len(toks)
}
