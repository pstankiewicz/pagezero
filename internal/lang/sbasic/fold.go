package sbasic

import (
	"bytes"
	"math"
	"pagezero/internal/lang/basic"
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
	strict bool   // only whole numbers within +-2^31, exact divisions: the C64 computes the same
	errAt  int    // index of the token where it went wrong
	why    string // the first cause: var, pow, frac, div or range ("" when none fits)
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
	f := &folder{c: c, toks: cond, strict: true}
	v := f.or()
	if f.bad || f.pos != len(f.toks) || v.str {
		return c.foldPartial(cond)
	}
	return v.n != 0, true
}

// Operand kinds of the error-free check below.
const (
	kindBad  = iota // not error-free
	kindNum         // a number that may be outside 16 bits: fine in a comparison only
	kindWord        // a whole number within 16 bits, or a comparison result: fine for AND, OR and NOT
	kindStr         // a string
)

// safeCond reports whether evaluating the whole condition can never raise a
// BASIC error and never changes anything, so that dropping a part of it (or
// all of it) is invisible. The rule is deliberately narrow and the same for
// every operand wherever it stands, so the result does not depend on the
// order of the operands:
//
//   - operands of AND, OR and NOT are comparisons or whole constants within
//     16 bits. A bare variable is out: it may hold 40000 and the C64 then
//     says ?ILLEGAL QUANTITY. A string there is ?TYPE MISMATCH.
//   - comparisons compare two numbers or two strings, never one of each.
//   - numbers are literals, constants, simple numeric variables, TI, ST,
//     unary minus, parentheses and ABS, SGN, INT (they accept every number).
//     No + - * / ^ (overflow, division by zero), no SQR (negative numbers),
//     no arrays (bad subscript), no functions, no RND, PEEK, FRE, FN.
//   - strings are literals, constants and simple string variables, only to
//     be compared; no string functions or + (string too long).
//
// A dropped variable is then also never created at its first use. That is
// visible only in FRE and in the order of the variable table, never in a
// value, so it does not stop the fold: the point of folding is that a debug
// switch removes its code, and the code often has its own variables.
func (c *compiler) safeCond(cond []tok) bool {
	s := &safety{c: c, toks: cond}
	k := s.or()
	return k != kindBad && s.pos == len(cond)
}

type safety struct {
	c    *compiler
	toks []tok
	pos  int
}

func (s *safety) kw(text string) bool {
	if s.pos < len(s.toks) && isKw(s.toks[s.pos], text) {
		s.pos++
		return true
	}
	return false
}

func (s *safety) op(text string) bool {
	if s.pos < len(s.toks) && isOp(s.toks[s.pos], text) {
		s.pos++
		return true
	}
	return false
}

func (s *safety) or() int {
	k := s.and()
	for k != kindBad && s.kw("or") {
		if k != kindWord || s.and() != kindWord {
			return kindBad
		}
	}
	return k
}

func (s *safety) and() int {
	k := s.not()
	for k != kindBad && s.kw("and") {
		if k != kindWord || s.not() != kindWord {
			return kindBad
		}
	}
	return k
}

func (s *safety) not() int {
	if s.kw("not") {
		if s.not() != kindWord {
			return kindBad
		}
		return kindWord
	}
	return s.cmp()
}

func (s *safety) cmp() int {
	k := s.value()
	for k != kindBad && s.pos < len(s.toks) && s.toks[s.pos].kind == kOp {
		if _, ok := cmpOps[s.toks[s.pos].text]; !ok {
			break
		}
		s.pos++
		w := s.value()
		if w == kindBad || (k == kindStr) != (w == kindStr) {
			return kindBad
		}
		k = kindWord
	}
	return k
}

// value is one operand of a comparison.
func (s *safety) value() int {
	if s.pos >= len(s.toks) {
		return kindBad
	}
	t := s.toks[s.pos]
	s.pos++
	switch {
	case isOp(t, "-"):
		if s.pos < len(s.toks) && s.toks[s.pos].kind == kNum { // -32768 is a 16-bit value
			s.pos++
			return numKind("-" + s.toks[s.pos-1].text)
		}
		if k := s.value(); k == kindNum || k == kindWord {
			return kindNum
		}
		return kindBad
	case isOp(t, "("):
		k := s.or()
		if k == kindBad || !s.op(")") {
			return kindBad
		}
		return k
	case t.kind == kNum:
		return numKind(t.text)
	case t.kind == kStr:
		return kindStr
	case t.kind == kKw && (t.text == "ti" || t.text == "st"):
		return kindNum
	case t.kind == kKw && (t.text == "abs" || t.text == "sgn" || t.text == "int"):
		if !s.op("(") {
			return kindBad
		}
		k := s.or()
		if (k != kindNum && k != kindWord) || !s.op(")") {
			return kindBad
		}
		return kindNum
	case t.kind == kName:
		if s.c.callable(t.text) != nil || s.pos < len(s.toks) && isOp(s.toks[s.pos], "(") {
			return kindBad // a function or an array
		}
		if val, ok := s.c.consts[t.text]; ok {
			if val[0] == '"' {
				return kindStr
			}
			return numKind(val)
		}
		if strings.HasSuffix(t.text, "$") {
			return kindStr
		}
		return kindNum
	}
	return kindBad
}

// numKind classifies a number literal.
func numKind(text string) int {
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return kindBad
	}
	if _, ok := word16(foldValue{n: n}); ok && n == math.Trunc(n) {
		return kindWord
	}
	return kindNum
}

// splitKw cuts toks at the keyword word outside parentheses.
func splitKw(toks []tok, word string) [][]tok {
	var parts [][]tok
	depth, from := 0, 0
	for i, t := range toks {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
		case depth == 0 && isKw(t, word):
			parts = append(parts, toks[from:i])
			from = i + 1
		}
	}
	return append(parts, toks[from:])
}

// foldPartial decides a condition that has a variable in it when the
// constant part settles the result whatever the rest is: "0 and x" is false
// and "x or 1" is true (AND and OR are bitwise, so a zero operand of AND
// gives 0 and a non-zero operand of OR keeps its bits). The whole condition
// must be error-free (see safeCond), since part of it is never run. One pass per operator level.
func (c *compiler) foldPartial(cond []tok) (truth, ok bool) {
	if !c.safeCond(cond) {
		return false, false
	}
	return c.foldDecided(cond)
}

// foldDecided is foldPartial for a condition already known to be error-free.
func (c *compiler) foldDecided(cond []tok) (truth, ok bool) {
	terms := splitKw(cond, "or")
	allFalse := true
	for _, term := range terms {
		if len(term) == 0 {
			return false, false
		}
		if v, ok := c.foldTerm(term); ok {
			if v {
				// a non-zero term decides an OR: its bits stay set
				return true, true
			}
			continue
		}
		allFalse = false
	}
	if allFalse {
		return false, true
	}
	return false, false
}

// foldTerm folds one OR operand: constant, or false because a conjunct is.
func (c *compiler) foldTerm(term []tok) (truth, ok bool) {
	f := &folder{c: c, toks: term, strict: true}
	if v := f.or(); !f.bad && f.pos == len(f.toks) && !v.str {
		// AND and OR take 16-bit operands: 40000 is ?ILLEGAL QUANTITY on the C64
		_, in := word16(v)
		return v.n != 0 && in, in
	}
	for _, part := range splitKw(term, "and") {
		if len(part) == 0 {
			return false, false
		}
		if n := len(part); n > 2 && isOp(part[0], "(") && isOp(part[n-1], ")") && wrapped(part) {
			// "(0 and x)": the same decision inside the parentheses
			if v, ok := c.foldDecided(part[1 : n-1]); ok && !v {
				return false, true
			}
		}
		g := &folder{c: c, toks: part, strict: true}
		if v := g.not(); !g.bad && g.pos == len(g.toks) && !v.str {
			if _, in := word16(v); !in {
				return false, false
			}
			if v.n == 0 {
				return false, true
			}
		}
	}
	return false, false
}

// failWhy fails and remembers the first cause.
func (f *folder) failWhy(why string) foldValue {
	if f.why == "" && !f.bad {
		f.why = why
	}
	return f.fail()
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
func (c *compiler) foldConst(toks []tok) (foldValue, *tok, string) {
	f := &folder{c: c, toks: toks, strict: true}
	v := f.or()
	if !f.bad && f.pos != len(toks) {
		why := ""
		if isOp(toks[f.pos], "^") {
			why = "pow"
		}
		f.pos++
		f.failWhy(why)
	}
	if f.bad {
		return foldValue{}, &toks[f.errAt], f.why
	}
	return v, nil, ""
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
	return int16(math.Floor(v.n)), true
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
			var ok bool
			if d, ok = petsciiCompare(f.c.dialect, v.s, w.s); !ok {
				return f.fail()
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
			return f.failWhy("range")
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
			return f.failWhy("div")
		default:
			v.n /= w.n
			if f.strict && !whole(v.n) && v.n > -foldLimit && v.n < foldLimit {
				return f.failWhy("div")
			}
		}
		if f.strict && !whole(v.n) {
			return f.failWhy("range")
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
			return f.failWhy("var")
		}
		if val[0] == '"' {
			return foldValue{str: true, s: unquote(val)}
		}
		n, err := strconv.ParseFloat(val, 64)
		if err != nil || f.strict && !whole(n) {
			return f.failWhy(numWhy(n))
		}
		return foldValue{n: n}
	}
	switch {
	case t.kind == kNum:
		n, err := strconv.ParseFloat(t.text, 64)
		if err != nil || f.strict && !whole(n) {
			return f.failWhy(numWhy(n))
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

// petsciiCompare orders two string constants the way the C64 does, byte by
// byte in PETSCII (lower case is $41-$5A, capitals $C1-$DA). It reports false
// when that cannot be known here: a string with {control codes} is folded
// only when both are the same text.
func petsciiCompare(d *basic.Dialect, a, b string) (int, bool) {
	if a == b {
		return 0, true
	}
	if strings.ContainsAny(a+b, "{}") {
		return 0, false
	}
	pa, ok1 := petscii(d, a)
	pb, ok2 := petscii(d, b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return bytes.Compare(pa, pb), true
}

// petscii converts the text of a string the way the tokenizer does.
func petscii(d *basic.Dialect, s string) ([]byte, bool) {
	prg, _, _ := basic.Tokenize([]byte(`1 "`+s+`"`), basic.Options{Dialect: d})
	// load address, link, line number, "text", end of line, end of program
	if len(prg) < 6+2+3 || prg[6] != '"' || prg[len(prg)-4] != '"' {
		return nil, false
	}
	return prg[7 : len(prg)-4], true
}

// numWhy names why a number is not a whole number the folder can use.
func numWhy(n float64) string {
	if n != math.Trunc(n) {
		return "frac"
	}
	return "range"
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

// lineArgKw are the statements whose arguments are line numbers or ranges
// (LIST 10-20), which foldRuns must leave as they are.
var lineArgKw = map[string]bool{"list": true, "delete": true, "renumber": true, "renum": true, "auto": true, "edit": true}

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
		if lineArgKw[t.text] && t.kind == kKw && (len(out) == 0 || out[len(out)-1].kind == kColon || isKw(out[len(out)-1], "then")) {
			// the arguments are line numbers (LIST 10-20), not an expression
			for i < len(toks) && toks[i].kind != kColon {
				out = append(out, toks[i])
				i++
			}
			continue
		}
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

// wrapped reports whether the first parenthesis of toks closes at the end.
func wrapped(toks []tok) bool {
	depth := 0
	for i, t := range toks {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
			if depth == 0 {
				return i == len(toks)-1
			}
		}
	}
	return false
}
