package zpasm

import (
	"math"
	"strings"
)

// binary operator precedences, shared by both dialects (C-like).
const (
	precLowest = 0
	precLOr    = 1
	precLAnd   = 2
	precOr     = 3
	precXor    = 4
	precAnd    = 5
	precEq     = 6
	precRel    = 7
	precShift  = 8
	precAdd    = 9
	precMul    = 10
	precUnary  = 11
	precPow    = 12
)

// ev evaluates one expression from a token slice.
type ev struct {
	a    *asm
	toks []Token
	pos  int
	bad  bool
	// where errors are reported when the slice is exhausted
	at *Token
	// nesting depth of unary operators and parentheses
	depth int
	// cached end of the run of equal '-'/'+' tokens that contains pos
	runEnd int
}

// maxExprDepth caps nested unary operators and parentheses so a hostile
// line cannot exhaust the stack.
const maxExprDepth = 5000

func (e *ev) peek() *Token {
	if e.pos < len(e.toks) {
		return &e.toks[e.pos]
	}
	return nil
}

func (e *ev) fail(t *Token, msg string) Value {
	if !e.bad {
		e.bad = true
		if t == nil {
			t = e.at
		}
		e.a.errTok(t, msg)
	}
	return Value{}
}

// binOp returns the precedence of the binary operator at the current token,
// its canonical name and whether it is right associative; prec 0 means that
// the token is not a binary operator.
func (e *ev) binOp(t *Token) (prec int, name string, right bool) {
	if t.Kind == tIdent {
		if e.a.dialect == ACME {
			switch lowerASCII(t.Text) {
			case "xor", "eor":
				return precXor, "xor", false
			case "div":
				return precMul, "div", false
			case "mod":
				return precMul, "%", false
			case "and":
				return precAnd, "&", false
			case "or":
				return precOr, "|", false
			}
		}
		return 0, "", false
	}
	if t.Kind != tOp {
		return 0, "", false
	}
	s := t.Text
	tass := e.a.dialect == Tass64
	switch s {
	case "||":
		return precLOr, s, false
	case "&&":
		return precLAnd, s, false
	case "|":
		return precOr, s, false
	case "^":
		if tass {
			return precXor, "xor", false
		}
		return precPow, "pow", true
	case "**":
		return precPow, "pow", true
	case "&":
		return precAnd, s, false
	case "==", "!=":
		return precEq, s, false
	case "=":
		return precEq, "==", false
	case "<", ">", "<=", ">=":
		return precRel, s, false
	case "<<", ">>", ">>>":
		return precShift, s, false
	case "+", "-":
		return precAdd, s, false
	case "*", "/", "%":
		return precMul, s, false
	case "//":
		if tass {
			return precMul, "%", false
		}
	}
	return 0, "", false
}

// parse evaluates an expression with operators binding tighter than min.
func (e *ev) parse(min int) Value {
	left := e.unary()
	for !e.bad {
		t := e.peek()
		if t == nil {
			break
		}
		prec, name, right := e.binOp(t)
		if prec == 0 || prec < min {
			break
		}
		// "+" and "-" are not binary operators when what follows is the end
		// (anonymous label), handled by the caller of unary(); here they
		// always need a right operand.
		e.pos++
		next := prec + 1
		if right {
			next = prec
		}
		if e.peek() == nil {
			return e.fail(t, "missing operand after '"+t.Text+"'")
		}
		r := e.parse(next)
		if e.bad {
			return Value{}
		}
		left = e.a.binary(e, t, name, left, r)
	}
	return left
}

func (e *ev) unary() Value {
	t := e.peek()
	if t == nil {
		return e.fail(nil, "missing value")
	}
	e.depth++
	defer func() { e.depth-- }()
	if e.depth > maxExprDepth {
		return e.fail(t, "expression is nested too deep")
	}
	if t.Kind == tOp {
		switch t.Text {
		case "-", "+":
			if v, ok := e.anonRef(); ok {
				return v
			}
			e.pos++
			v := e.parse(precUnary)
			if e.bad {
				return v
			}
			if t.Text == "+" {
				return v
			}
			switch v.k {
			case vInt:
				return intVal(-v.i).withFlag1(v)
			case vFloat:
				return floatVal(-v.fl()).withFlag1(v)
			}
			return e.fail(t, "cannot negate a string")
		case "!":
			e.pos++
			v := e.parse(precUnary)
			if e.bad {
				return v
			}
			if e.a.dialect == ACME {
				n, ok := v.toInt()
				if !ok {
					return e.fail(t, "operator '!' needs a number")
				}
				return intVal(^n).withFlag1(v)
			}
			if v.truth() {
				return intVal(0).withFlag1(v)
			}
			return intVal(1).withFlag1(v)
		case "~":
			e.pos++
			v := e.parse(precUnary)
			if e.bad {
				return v
			}
			n, ok := v.toInt()
			if !ok {
				return e.fail(t, "operator '~' needs a number")
			}
			return intVal(^n).withFlag1(v)
		case "<", ">":
			// low byte / high byte of everything that follows
			e.pos++
			v := e.parse(precLowest + 1)
			if e.bad {
				return v
			}
			n, ok := v.toInt()
			if !ok {
				return e.fail(t, "operator '"+t.Text+"' needs a number")
			}
			r := intVal(n & 0xff)
			if t.Text == ">" {
				r = intVal(n >> 8 & 0xff)
			}
			r.fwd, r.unk = v.fwd, v.unk
			return r
		case "`":
			e.pos++
			v := e.parse(precLowest + 1)
			n, ok := v.toInt()
			if !ok {
				return e.fail(t, "operator '`' needs a number")
			}
			return intVal(n >> 16 & 0xff).withFlag1(v)
		}
	}
	return e.primary()
}

// anonRef recognises an anonymous label reference: a run of '-' or '+' that
// ends the expression.
func (e *ev) anonRef() (Value, bool) {
	t := e.peek()
	if e.runEnd <= e.pos {
		// the run is counted once; later signs of the same run reuse it
		end := e.pos
		for end < len(e.toks) && e.toks[end].Kind == tOp && e.toks[end].Text == t.Text {
			end++
		}
		e.runEnd = end
	}
	n := e.runEnd - e.pos
	if e.pos+n < len(e.toks) {
		nt := &e.toks[e.pos+n]
		if !(nt.Kind == tOp && (nt.Text == "," || nt.Text == ")" || nt.Text == "]")) {
			return Value{}, false
		}
	}
	e.pos += n
	return e.a.anonRef(t, t.Text[0], n), true
}

func (e *ev) primary() Value {
	t := e.peek()
	switch t.Kind {
	case tNum:
		e.pos++
		v := intVal(t.Num)
		v.wide = t.Flags&fWide != 0 && e.a.dialect == ACME
		return v
	case tFloat:
		e.pos++
		return floatVal(t.flt())
	case tStr:
		e.pos++
		return e.a.strToken(e, t)
	case tIdent:
		return e.ident(t)
	case tOp:
		switch t.Text {
		case "(", "[":
			closer := ")"
			if t.Text == "[" {
				closer = "]"
			}
			e.pos++
			v := e.parse(precLowest + 1)
			if e.bad {
				return v
			}
			c := e.peek()
			if c == nil || !c.is(closer) {
				return e.fail(t, "missing '"+closer+"'")
			}
			e.pos++
			return v
		case "*":
			e.pos++
			return e.a.pcValue(t)
		}
	}
	return e.fail(t, "syntax error: unexpected "+tokenText(t))
}

func (e *ev) ident(t *Token) Value {
	e.pos++
	// function call?
	if n := e.peek(); n != nil && n.is("(") && n.Flags&fSpace == 0 {
		if fn := lookupFunc(lowerASCII(t.Text), e.a.dialect); fn != nil {
			return e.call(t, fn)
		}
	}
	if v, ok := e.a.constant(t.Text); ok {
		return v
	}
	return e.a.symbolValue(t)
}

type funcDef struct {
	min, max int
	f        func(args []Value) (Value, string)
}

func (e *ev) call(t *Token, fn *funcDef) Value {
	e.pos++ // (
	var args []Value
	if p := e.peek(); p != nil && p.is(")") {
		e.pos++
	} else {
		for {
			v := e.parse(precLowest + 1)
			if e.bad {
				return v
			}
			args = append(args, v)
			p := e.peek()
			if p == nil {
				return e.fail(t, "missing ')'")
			}
			e.pos++
			if p.is(")") {
				break
			}
			if !p.is(",") {
				return e.fail(p, "expected ',' or ')'")
			}
		}
	}
	if len(args) < fn.min || len(args) > fn.max {
		return e.fail(t, "wrong number of arguments for "+t.Text)
	}
	r, msg := fn.f(args)
	if msg != "" {
		return e.fail(t, msg)
	}
	for _, a := range args {
		r.fwd = r.fwd || a.fwd
		r.unk = r.unk || a.unk
	}
	return r
}

func num1(f func(x float64) float64) *funcDef {
	return &funcDef{1, 1, func(a []Value) (Value, string) {
		if !a[0].isNum() {
			return Value{}, "argument must be a number"
		}
		return floatVal(f(a[0].float())), ""
	}}
}

func lookupFunc(name string, d Dialect) *funcDef {
	switch name {
	case "sin":
		return num1(math.Sin)
	case "cos":
		return num1(math.Cos)
	case "tan":
		return num1(math.Tan)
	case "arcsin":
		return num1(math.Asin)
	case "arccos":
		return num1(math.Acos)
	case "arctan":
		return num1(math.Atan)
	case "asin", "acos", "atan":
		if d != Tass64 {
			return nil
		}
		return num1(map[string]func(float64) float64{"asin": math.Asin, "acos": math.Acos, "atan": math.Atan}[name])
	case "len":
		return &funcDef{1, 1, func(a []Value) (Value, string) {
			if a[0].k != vStr {
				return Value{}, "argument must be a string"
			}
			return intVal(int64(len(a[0].s))), ""
		}}
	case "int":
		return &funcDef{1, 1, func(a []Value) (Value, string) {
			n, ok := a[0].toInt()
			if !ok {
				return Value{}, "argument must be a number"
			}
			return intVal(n), ""
		}}
	case "float":
		return &funcDef{1, 1, func(a []Value) (Value, string) {
			if !a[0].isNum() {
				return Value{}, "argument must be a number"
			}
			return floatVal(a[0].float()), ""
		}}
	}
	if d == ACME {
		switch name {
		case "addr", "address":
			return &funcDef{1, 1, func(a []Value) (Value, string) { return a[0], "" }}
		}
		return nil
	}
	switch name {
	case "sqrt":
		return num1(math.Sqrt)
	case "exp":
		return num1(math.Exp)
	case "log":
		return num1(math.Log10)
	case "ln":
		return num1(math.Log)
	case "sinh":
		return num1(math.Sinh)
	case "cosh":
		return num1(math.Cosh)
	case "tanh":
		return num1(math.Tanh)
	case "floor":
		return num1(math.Floor)
	case "ceil":
		return num1(math.Ceil)
	case "trunc":
		return num1(math.Trunc)
	case "round":
		return num1(math.Round)
	case "abs":
		return &funcDef{1, 1, func(a []Value) (Value, string) {
			switch a[0].k {
			case vInt:
				if a[0].i < 0 {
					return intVal(-a[0].i), ""
				}
				return a[0], ""
			case vFloat:
				return floatVal(math.Abs(a[0].fl())), ""
			}
			return Value{}, "argument must be a number"
		}}
	case "len":
		return &funcDef{1, 1, func(a []Value) (Value, string) {
			if a[0].k != vStr {
				return Value{}, "argument must be a string"
			}
			return intVal(int64(len(a[0].s))), ""
		}}
	}
	return nil
}

// binary applies a binary operator.
func (a *asm) binary(e *ev, t *Token, op string, l, r Value) Value {
	if op == "&&" || op == "||" {
		var res bool
		if op == "&&" {
			res = l.truth() && r.truth()
		} else {
			res = l.truth() || r.truth()
		}
		if res {
			return intVal(1).withFlags(l, r)
		}
		return intVal(0).withFlags(l, r)
	}
	if l.k == vStr || r.k == vStr {
		if l.k == vStr && r.k == vStr {
			switch op {
			case "+":
				return strVal(l.s+r.s).withFlags(l, r)
			case "==":
				return boolVal(l.s == r.s).withFlags(l, r)
			case "!=":
				return boolVal(l.s != r.s).withFlags(l, r)
			case "<":
				return boolVal(l.s < r.s).withFlags(l, r)
			case ">":
				return boolVal(l.s > r.s).withFlags(l, r)
			case "<=":
				return boolVal(l.s <= r.s).withFlags(l, r)
			case ">=":
				return boolVal(l.s >= r.s).withFlags(l, r)
			}
		}
		return e.fail(t, "operator '"+t.Text+"' cannot be used with strings")
	}
	if l.k == vFloat || r.k == vFloat {
		x, y := l.float(), r.float()
		switch op {
		case "+":
			return floatVal(x+y).withFlags(l, r)
		case "-":
			return floatVal(x-y).withFlags(l, r)
		case "*":
			return floatVal(x*y).withFlags(l, r)
		case "/":
			if y == 0 {
				return e.divZero(t, l, r)
			}
			return floatVal(x/y).withFlags(l, r)
		case "div":
			if y == 0 {
				return e.divZero(t, l, r)
			}
			return intVal(int64(math.Floor(x/y))).withFlags(l, r)
		case "%":
			if y == 0 {
				return e.divZero(t, l, r)
			}
			return floatVal(math.Mod(x, y)).withFlags(l, r)
		case "pow":
			return floatVal(math.Pow(x, y)).withFlags(l, r)
		case "==":
			return boolVal(x == y).withFlags(l, r)
		case "!=":
			return boolVal(x != y).withFlags(l, r)
		case "<":
			return boolVal(x < y).withFlags(l, r)
		case ">":
			return boolVal(x > y).withFlags(l, r)
		case "<=":
			return boolVal(x <= y).withFlags(l, r)
		case ">=":
			return boolVal(x >= y).withFlags(l, r)
		}
		// bitwise operators on floats work on the integer part
	}
	x, ok1 := l.toInt()
	y, ok2 := r.toInt()
	if !ok1 || !ok2 {
		return e.fail(t, "value out of range")
	}
	tass := a.dialect == Tass64
	var res int64
	switch op {
	case "+":
		res = x + y
	case "-":
		res = x - y
	case "*":
		res = x * y
	case "/":
		if y == 0 {
			return e.divZero(t, l, r)
		}
		if tass && x%y != 0 {
			return floatVal(float64(x)/float64(y)).withFlags(l, r)
		}
		res = x / y
	case "div":
		if y == 0 {
			return e.divZero(t, l, r)
		}
		res = x / y
		if tass && (x%y != 0) && (x < 0) != (y < 0) {
			res--
		}
	case "%":
		if y == 0 {
			return e.divZero(t, l, r)
		}
		res = x % y
		if tass && res != 0 && (res < 0) != (y < 0) {
			res += y
		}
	case "xor":
		res = x ^ y
	case "pow":
		if y < 0 {
			return floatVal(math.Pow(float64(x), float64(y))).withFlags(l, r)
		}
		res = 1
		for i := int64(0); i < y; i++ {
			res *= x
			if res > 1<<53 || res < -(1<<53) {
				return e.fail(t, "value out of range")
			}
		}
	case "|":
		res = x | y
	case "&":
		res = x & y
	case "<<":
		if y < 0 || y > 62 {
			if y >= 0 && y < 64 {
				res = x << uint(y)
				break
			}
			return e.fail(t, "shift count out of range")
		}
		res = x << uint(y)
	case ">>":
		if y < 0 || y > 63 {
			return e.fail(t, "shift count out of range")
		}
		res = x >> uint(y)
	case ">>>":
		if y < 0 || y > 63 {
			return e.fail(t, "shift count out of range")
		}
		res = int64(uint64(x) >> uint(y))
	case "==":
		return boolVal(x == y).withFlags(l, r)
	case "!=":
		return boolVal(x != y).withFlags(l, r)
	case "<":
		return boolVal(x < y).withFlags(l, r)
	case ">":
		return boolVal(x > y).withFlags(l, r)
	case "<=":
		return boolVal(x <= y).withFlags(l, r)
	case ">=":
		return boolVal(x >= y).withFlags(l, r)
	default:
		return e.fail(t, "unsupported operator '"+t.Text+"'")
	}
	v := intVal(res).withFlags(l, r)
	return v
}

func boolVal(b bool) Value {
	if b {
		return intVal(1)
	}
	return intVal(0)
}

func (e *ev) divZero(t *Token, l, r Value) Value {
	if l.unk || r.unk || l.fwd || r.fwd {
		// the operands are not final yet: no error in this pass
		return intVal(0).withFlags(l, r)
	}
	return e.fail(t, "division by zero")
}

// evalSlice evaluates all of toks as one expression.
func (a *asm) evalSlice(toks []Token, at *Token) (Value, bool) {
	e := &ev{a: a, toks: toks, at: at}
	if len(toks) == 0 {
		a.errTok(at, "missing value")
		return Value{}, false
	}
	v := e.parse(precLowest + 1)
	if !e.bad && e.pos < len(toks) {
		e.fail(&toks[e.pos], "syntax error: unexpected "+tokenText(&toks[e.pos]))
	}
	return v, !e.bad
}

// splitArgs splits tokens at top-level commas.
func splitArgs(toks []Token) [][]Token {
	// count the parts first: one allocation of the right size
	n, depth := 1, 0
	for i := range toks {
		if t := &toks[i]; t.Kind == tOp {
			switch t.Text {
			case "(", "[":
				depth++
			case ")", "]":
				depth--
			case ",":
				if depth == 0 {
					n++
				}
			}
		}
	}
	out := make([][]Token, 0, n)
	depth = 0
	start := 0
	for i := range toks {
		t := &toks[i]
		if t.Kind != tOp {
			continue
		}
		switch t.Text {
		case "(", "[":
			depth++
		case ")", "]":
			depth--
		case ",":
			if depth == 0 {
				out = append(out, toks[start:i])
				start = i + 1
			}
		}
	}
	return append(out, toks[start:])
}

func lowerEq(s, lower string) bool {
	return len(s) == len(lower) && strings.EqualFold(s, lower)
}
