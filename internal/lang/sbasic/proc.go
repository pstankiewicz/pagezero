package sbasic

import "strings"

// This file holds the second version of the language: PROC and FUNCTION with
// their own parameters and locals, function calls in expressions, recursion
// through a software stack, REPEAT … UNTIL and SELECT CASE. See "Structured
// BASIC: procedures, functions and blocks" in docs/basic-dialects.md.

// stackDepth is how many nested recursive calls the software stack holds.
const stackDepth = 32

// Names of the software stack: the arrays #stack() and #stack$() and the
// pointer #sp. "#" cannot be part of a source name.
const (
	stackName   = "#stack"
	stackPtr    = "#sp"
	resultLocal = "return" // a keyword: no local can be called that
)

// mangle is the name a parameter or local of a PROC or FUNCTION gets.
func mangle(d *subDef, name string) string { return d.name.text + "." + name }

// resultName is the variable a FUNCTION leaves its value in.
func resultName(d *subDef) string {
	return mangle(d, resultLocal) + suffixOf(d.name.text)
}

func suffixOf(name string) string { return name[len(stem(name)):] }

// zeroOf is 0, or "" for a string name.
func zeroOf(name string, at tok) tok {
	if strings.HasSuffix(name, "$") {
		return mk(kStr, `""`, at)
	}
	return mk(kNum, "0", at)
}

// collectLocal reads LOCAL a, b$ = "x", c of a PROC or FUNCTION.
func (c *compiler) collectLocal(d *subDef, toks []tok) {
	for _, part := range splitTop(toks[1:]) {
		if len(part) == 0 || part[0].kind != kName || len(part) > 1 && (!isOp(part[1], "=") || len(part) == 2) {
			at := toks[0]
			if len(part) > 0 {
				at = part[0]
			}
			c.problem(at, Error, CodeSub, "sb_local_syntax")
			return
		}
		name := part[0]
		if d.vars[name.text] {
			c.problem(name, Error, CodeName, "sb_local_again", name.text, d.name.text)
			continue
		}
		d.vars[name.text] = true
		d.locals = append(d.locals, name)
	}
}

// splitTop splits tokens at the commas outside parentheses.
func splitTop(toks []tok) [][]tok {
	var out [][]tok
	depth, start := 0, 0
	for i, t := range toks {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
		case isOp(t, ",") && depth == 0:
			out = append(out, toks[start:i])
			start = i + 1
		}
	}
	return append(out, toks[start:])
}

// checkLocals reports parameters and locals spelled like a label, a const or
// a procedure: they would be read as that.
func (c *compiler) checkLocals() {
	for _, d := range c.defs {
		if d.kind == dSub {
			continue
		}
		for _, list := range [][]tok{d.params, d.locals} {
			for _, p := range list {
				_, isConst := c.consts[p.text]
				if c.isLabel(p.text) || isConst {
					c.problem(p, Error, CodeName, "sb_local_clash", p.text)
				}
			}
		}
	}
}

// callGraph finds what every SUB, PROC and FUNCTION calls and splits the
// graph into strongly connected components (Tarjan, iterative): a call within
// a component can come back to the caller.
func (c *compiler) callGraph() {
	for _, d := range c.defs {
		for _, e := range c.defs {
			if d.names[e.name.text] {
				d.callees = append(d.callees, e)
			}
		}
	}
	index := map[*subDef]int{}
	low := map[*subDef]int{}
	on := map[*subDef]bool{}
	var stack []*subDef
	n, comp := 0, 0
	type frame struct {
		d *subDef
		i int
	}
	for _, root := range c.defs {
		if _, seen := index[root]; seen {
			continue
		}
		work := []frame{{root, 0}}
		index[root], low[root] = n, n
		n++
		stack = append(stack, root)
		on[root] = true
		for len(work) > 0 {
			f := &work[len(work)-1]
			if f.i < len(f.d.callees) {
				e := f.d.callees[f.i]
				f.i++
				if _, seen := index[e]; !seen {
					index[e], low[e] = n, n
					n++
					stack = append(stack, e)
					on[e] = true
					work = append(work, frame{e, 0})
				} else if on[e] && index[e] < low[f.d] {
					low[f.d] = index[e]
				}
				continue
			}
			d := f.d
			work = work[:len(work)-1]
			if len(work) > 0 && low[d] < low[work[len(work)-1].d] {
				low[work[len(work)-1].d] = low[d]
			}
			if low[d] == index[d] {
				comp++
				for {
					x := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					on[x] = false
					x.scc = comp
					if x == d {
						break
					}
				}
			}
		}
	}
}

// localize gives the parameters and locals of the PROC or FUNCTION being
// compiled their own names. x(…) stays the global array x; the parameter of
// DEF FN is renamed with its uses.
func (c *compiler) localize(toks []tok) []tok {
	d := c.scope
	if d == nil || len(d.vars) == 0 {
		return toks
	}
	var out []tok
	for i, t := range toks {
		if t.kind != kName || !d.vars[t.text] || i+1 < len(toks) && isOp(toks[i+1], "(") || i > 0 && isKw(toks[i-1], "fn") {
			continue
		}
		if out == nil {
			out = append([]tok(nil), toks...)
		}
		out[i].text = mangle(d, t.text)
	}
	if out == nil {
		return toks
	}
	return out
}

func (c *compiler) procStart(toks []tok) {
	head := toks[0]
	if len(toks) < 2 || toks[1].kind != kName {
		return // reported by collect
	}
	if c.hasOpen(bSub) || c.hasOpen(bProc) {
		c.fail(head, "sb_proc_nested", strings.ToUpper(head.text))
	}
	b := &block{kind: bProc, head: head, end: c.newLabel()}
	if !c.fallsOut() {
		c.emit([]tok{mk(kKw, "goto", head), c.ref(b.end, head)}, head, true)
	}
	if d, ok := c.subs[toks[1].text]; ok {
		c.place(toks[1].text)
		if d.name == toks[1] {
			b.def = d
			c.scope = d
		}
	}
	c.blocks = append(c.blocks, b)
}

func (c *compiler) procEnd(toks []tok) {
	head := toks[0]
	b := c.top()
	what := strings.ToUpper(toks[1].text)
	if b == nil || b.kind != bProc || b.head.text != toks[1].text {
		c.fail(head, "sb_without", "END "+what, what)
		return
	}
	c.blocks = c.blocks[:len(c.blocks)-1]
	if !c.fallsOut() {
		if b.def != nil && b.def.kind == dFunc {
			c.emit([]tok{mk(kName, resultName(b.def), head), mk(kOp, "=", head), zeroOf(b.def.name.text, head)}, head, false)
		}
		c.emit([]tok{mk(kKw, "return", head)}, head, true)
	}
	c.place(b.end)
	c.scope = nil
}

func (c *compiler) repeatEnd(toks []tok) {
	head := toks[0]
	b := c.top()
	if b == nil || b.kind != bRepeat {
		c.fail(head, "sb_without", "UNTIL", "REPEAT")
		return
	}
	c.blocks = c.blocks[:len(c.blocks)-1]
	c.condJump(toks[1:], b.top, head, true)
	c.place(b.end)
}

// isStringExpr guesses the type of an expression from its first operand.
func isStringExpr(toks []tok) bool {
	depth := 0
	for _, t := range toks {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
		case depth == 0 && t.kind == kOp && strings.ContainsAny(t.text, "<>="):
			return false // a comparison is a number
		}
	}
	for _, t := range toks {
		if isOp(t, "(") {
			continue
		}
		switch t.kind {
		case kStr:
			return true
		case kName:
			return strings.HasSuffix(t.text, "$")
		case kKw:
			return strings.HasSuffix(t.text, "$") || strings.HasSuffix(t.text, "$(")
		}
		return false
	}
	return false
}

// temp is a new temporary of the statement being compiled.
func (c *compiler) temp(suffix string, at tok) tok {
	c.hoistN++
	prefix := ""
	if c.scope != nil {
		prefix = c.scope.name.text
	}
	return mk(kName, prefix+"#"+itoa(c.hoistN)+suffix, at)
}

func (c *compiler) selectStart(toks []tok) {
	head := toks[0]
	b := &block{kind: bSelect, head: head, end: c.newLabel()}
	expr := toks[2:]
	if len(expr) == 0 {
		c.fail(head, "sb_select_value")
		expr = []tok{mk(kNum, "0", head)}
	}
	str := isStringExpr(expr)
	called := c.hasCalls(expr) // a result variable: a call in a CASE would change it
	if called {
		c.hoistRoot(expr)
		expr = c.hoist(expr)
	}
	expr = c.expression(expr)
	if !called && len(expr) == 1 && (expr[0].kind == kName || expr[0].kind == kNum || expr[0].kind == kStr) {
		b.value = expr
	} else {
		prefix := ""
		if c.scope != nil {
			prefix = c.scope.name.text
		}
		suffix := ""
		if str {
			suffix = "$"
		}
		t := mk(kName, prefix+"#case"+suffix, head)
		c.emit(append([]tok{t, mk(kOp, "=", head)}, expr...), head, false)
		b.value = []tok{t}
	}
	c.blocks = append(c.blocks, b)
}

func (c *compiler) caseStmt(toks []tok) {
	head := toks[0]
	b := c.top()
	if b == nil || b.kind != bSelect {
		c.fail(head, "sb_without", "CASE", "SELECT CASE")
		return
	}
	if b.hasElse {
		c.fail(head, "sb_case_after_else")
		return
	}
	if b.sawCase {
		if !c.fallsOut() {
			c.emit([]tok{mk(kKw, "goto", head), c.ref(b.end, head)}, head, true)
		}
		c.place(b.next)
	}
	b.sawCase = true
	b.next = ""
	if len(toks) >= 2 && isWord(toks[1], "else") {
		if len(toks) > 2 {
			c.fail(toks[2], "sb_else_alone")
		}
		b.hasElse = true
		return
	}
	if len(toks) == 1 {
		c.fail(head, "sb_case_value")
		return
	}
	v := b.value[0]
	paren := func(e []tok) []tok {
		if len(e) == 1 {
			return e
		}
		out := append([]tok{mk(kOp, "(", head)}, e...)
		return append(out, mk(kOp, ")", head))
	}
	var cond []tok
	for _, item := range splitTop(toks[1:]) {
		if len(item) == 0 {
			c.fail(head, "sb_case_value")
			return
		}
		if len(cond) > 0 {
			cond = append(cond, mk(kKw, "or", head))
		}
		to := -1
		for k, t := range item {
			if isKw(t, "to") {
				to = k
				break
			}
		}
		switch {
		case item[0].kind == kName && item[0].text == "is" && len(item) > 2 && item[1].kind == kOp && strings.ContainsAny(item[1].text, "<>="):
			cond = append(cond, v, item[1])
			cond = append(cond, paren(item[2:])...)
		case to > 0 && to < len(item)-1:
			cond = append(cond, v, mk(kOp, ">=", head))
			cond = append(cond, paren(item[:to])...)
			cond = append(cond, mk(kKw, "and", head), v, mk(kOp, "<=", head))
			cond = append(cond, paren(item[to+1:])...)
		case to >= 0:
			c.fail(item[to], "sb_case_value")
			return
		default:
			cond = append(cond, v, mk(kOp, "=", head))
			cond = append(cond, paren(item)...)
		}
	}
	b.next = c.newLabel()
	if v.kind == kName && strings.Contains(v.text, "#") {
		c.extraLive = []string{v.text}
	}
	c.condJump(cond, b.next, head, true)
	c.extraLive = nil
}

func (c *compiler) selectEnd(toks []tok) {
	head := toks[0]
	b := c.top()
	if b == nil || b.kind != bSelect {
		c.fail(head, "sb_without", "END SELECT", "SELECT CASE")
		return
	}
	c.blocks = c.blocks[:len(c.blocks)-1]
	if b.next != "" {
		c.place(b.next)
	}
	c.place(b.end)
}

// ---- statements with calls ----

// stmts compiles a line of statements. A line without the calls of
// version 2 takes the path of version 1, so its listing does not change.
func (c *compiler) stmts(toks []tok) {
	if !c.needsNew(toks) {
		c.statements(toks)
		return
	}
	c.stmtList(toks)
}

// callable returns the SUB, PROC or FUNCTION of a name.
func (c *compiler) callable(name string) *subDef { return c.subs[name] }

// stmtStarts walks the statements of a line: fn gets the index of every
// token, whether a statement starts there, whether that start follows THEN,
// and whether the token is a jump target (after GOTO, GOSUB, RUN, GO TO).
func stmtStarts(toks []tok, fn func(i int, start, afterThen, target bool) bool) {
	start, afterThen, target := true, false, false
	for i, t := range toks {
		switch {
		case t.kind == kColon:
			start, afterThen, target = true, false, false
			continue
		case isKw(t, "then"):
			start, afterThen, target = true, true, false
			continue
		case t.kind == kKw && (t.text == "goto" || t.text == "gosub" || t.text == "run"),
			isKw(t, "to") && i > 0 && isKw(toks[i-1], "go"):
			start, target = false, true
			continue
		}
		if target && t.kind != kName && !isOp(t, ",") {
			target = false
		}
		if !fn(i, start, afterThen, target) {
			return
		}
		start, afterThen = false, false
	}
}

// isCallAt reports whether toks[i] calls a FUNCTION inside an expression
// (target: it is a jump target, not a call).
func (c *compiler) isCallAt(toks []tok, i int, target bool) bool {
	t := toks[i]
	if t.kind != kName || target || i > 0 && isKw(toks[i-1], "fn") {
		return false
	}
	d := c.callable(t.text)
	return d != nil && d.kind == dFunc
}

// targets marks the jump targets of a token list in one pass.
func targets(toks []tok) []bool {
	out := make([]bool, len(toks))
	stmtStarts(toks, func(i int, _, _, target bool) bool {
		out[i] = target
		return true
	})
	return out
}

// needsNew reports whether a line needs the statement by statement path:
// it calls a PROC or FUNCTION, uses the call syntax without CALL, or holds
// LOCAL.
func (c *compiler) needsNew(toks []tok) bool {
	found := false
	stmtStarts(toks, func(i int, start, afterThen, target bool) bool {
		t := toks[i]
		if start {
			switch {
			case isWord(t, "call"):
				if i+1 < len(toks) && toks[i+1].kind == kName {
					if d := c.callable(toks[i+1].text); d == nil || d.kind != dSub {
						found = true
					}
				}
			case isLocalWord(t) && (t.kind == kWord || c.scope != nil && c.scope.kind != dSub):
				found = true
			case t.kind == kName && c.isCallStmt(toks[i:], afterThen):
				found = true
			}
			if found {
				return false
			}
		}
		if c.isCallAt(toks, i, target) {
			found = true
			return false
		}
		return true
	})
	return found
}

// isCallStmt reports whether a statement starting with a name is a call:
// the name of a SUB, PROC or FUNCTION not assigned to, or name(…) alone.
// After THEN the name of a SUB stays a jump, as in version 1.
func (c *compiler) isCallStmt(toks []tok, afterThen bool) bool {
	end := len(toks)
	for k, t := range toks {
		if t.kind == kColon {
			end = k
			break
		}
	}
	stmt := toks[:end]
	if assignsTo(stmt[1:]) {
		return false
	}
	if d := c.callable(stmt[0].text); d != nil {
		return !(afterThen && d.kind == dSub && (len(stmt) == 1 || !isOp(stmt[1], "(")))
	}
	if len(stmt) < 3 || !isOp(stmt[1], "(") || !isOp(stmt[len(stmt)-1], ")") || c.isLabel(stmt[0].text) {
		return false
	}
	depth := 0
	for k, t := range stmt[1:] {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
			if depth == 0 && k+2 != len(stmt) {
				return false
			}
		}
	}
	return true
}

// stmtList compiles statements one by one: each gets its own items, so
// hoisted calls land before it.
func (c *compiler) stmtList(toks []tok) {
	for len(toks) > 0 {
		if toks[0].kind == kColon {
			toks = toks[1:]
			continue
		}
		if isKw(toks[0], "if") {
			c.ifStmt(toks)
			return
		}
		end := len(toks)
		for k, t := range toks {
			if t.kind == kColon {
				end = k
				break
			}
		}
		c.oneStmt(toks[:end])
		toks = toks[end:]
	}
}

// ifStmt compiles a one-line IF. Calls in its condition run before it; when
// the part after THEN has calls, the line becomes an IF block so they run
// only when the condition holds.
func (c *compiler) ifStmt(toks []tok) {
	head := toks[0]
	k := -1
	for i, t := range toks {
		if i > 0 && (isKw(t, "then") || isKw(t, "goto")) {
			k = i
			break
		}
	}
	if k < 0 {
		c.statements(toks)
		return
	}
	cond := toks[1:k]
	rest := toks[k+1:]
	if isKw(toks[k], "goto") {
		rest = toks[k:]
	}
	if !c.needsNew(rest) {
		if c.hasCalls(cond) {
			c.hoistRoot(cond)
			cond = c.hoist(cond)
		}
		line := append([]tok{head}, cond...)
		c.statements(append(line, toks[k:]...))
		return
	}
	skip := c.newLabel()
	c.condJump(cond, skip, head, true)
	if len(rest) > 0 && rest[0].kind == kName && c.isLabel(rest[0].text) && c.callable(rest[0].text) == nil {
		c.statements(append([]tok{mk(kKw, "goto", rest[0])}, rest...)) // THEN label
	} else {
		c.stmtList(rest)
	}
	c.place(skip)
}

// oneStmt compiles one statement of the statement by statement path.
func (c *compiler) oneStmt(stmt []tok) {
	if len(stmt) == 0 {
		return
	}
	h := stmt[0]
	switch {
	case isWord(h, "call"):
		if len(stmt) > 1 && stmt[1].kind == kName {
			if d := c.callable(stmt[1].text); d != nil && d.kind == dSub {
				c.statements(stmt) // version 1: one piece
				return
			}
		}
		c.callStatement(stmt[1:], h, true)
		return
	case h.kind == kName && c.isCallStmt(stmt, false):
		c.callStatement(stmt, h, false)
		return
	case isLocalWord(h) && (h.kind == kWord || c.scope != nil && c.scope.kind != dSub):
		c.localStmt(stmt)
		return
	case isKw(h, "def") && c.hasCalls(stmt):
		c.fail(h, "sb_fn_call")
		return
	}
	if !c.hasCalls(stmt) {
		c.statements(stmt)
		return
	}
	c.hoistRoot(stmt)
	c.statements(c.hoist(stmt))
}

// localStmt compiles LOCAL a, b$ = "x": each local gets its value.
func (c *compiler) localStmt(stmt []tok) {
	h := stmt[0]
	if c.scope == nil || c.scope.kind == dSub {
		c.fail(h, "sb_local_outside")
		return
	}
	for _, part := range splitTop(stmt[1:]) {
		if len(part) == 0 || part[0].kind != kName {
			return // reported by collect
		}
		as := []tok{part[0], mk(kOp, "=", h)}
		if len(part) > 2 && isOp(part[1], "=") {
			as = append(as, part[2:]...)
		} else {
			as = append(as, zeroOf(part[0].text, h))
		}
		c.oneStmt(as)
	}
}

// callStatement compiles a call as a statement: toks is name [(args)].
// withCall tells that the word CALL came before it.
func (c *compiler) callStatement(toks []tok, at tok, withCall bool) {
	if len(toks) == 0 || toks[0].kind != kName {
		c.problem(at, Error, CodeSub, "sb_call_syntax")
		return
	}
	name := toks[0]
	args, next, ok := c.parseArgs(toks, 1, name)
	if !ok {
		return
	}
	if next < len(toks) {
		c.problem(toks[next], Error, CodeSub, "sb_call_syntax")
		return
	}
	d := c.callable(name.text)
	if d == nil {
		key := "sb_no_proc"
		if withCall {
			key = "sb_no_sub"
		}
		c.problem(name, Error, CodeLabel, key, name.text)
		return
	}
	if !c.argsFit(d, args, name) {
		return
	}
	c.hoistRoot(toks)
	for k := range args {
		args[k] = c.hoist(args[k])
	}
	c.emitCall(d, args, name, false)
}

// parseArgs reads (a, b) at toks[i]. Without a parenthesis there are no
// arguments.
func (c *compiler) parseArgs(toks []tok, i int, name tok) ([][]tok, int, bool) {
	if i >= len(toks) || !isOp(toks[i], "(") {
		return nil, i, true
	}
	depth := 0
	for k := i; k < len(toks); k++ {
		switch {
		case isOp(toks[k], "("):
			depth++
		case isOp(toks[k], ")"):
			depth--
			if depth == 0 {
				inner := toks[i+1 : k]
				if len(inner) == 0 {
					return nil, k + 1, true
				}
				return splitTop(inner), k + 1, true
			}
		}
	}
	c.problem(name, Error, CodeSub, "sb_args_close")
	return nil, len(toks), false
}

func (c *compiler) argsFit(d *subDef, args [][]tok, name tok) bool {
	if len(args) != len(d.params) {
		c.problem(name, Error, CodeSub, "sb_arg_count", name.text, itoa(len(d.params)), itoa(len(args)))
		return false
	}
	for _, a := range args {
		if len(a) == 0 {
			c.problem(name, Error, CodeSub, "sb_arg_missing")
			return false
		}
	}
	return true
}

// hasCalls reports whether an expression calls a FUNCTION.
func (c *compiler) hasCalls(toks []tok) bool {
	return c.countCalls(toks) > 0
}

func (c *compiler) countCalls(toks []tok) int {
	n := 0
	stmtStarts(toks, func(i int, _, _, target bool) bool {
		if c.isCallAt(toks, i, target) {
			n++
		}
		return true
	})
	return n
}

// hoistRoot starts the calls of one statement or condition.
func (c *compiler) hoistRoot(toks []tok) {
	c.hoistN = 0
	c.live = nil
	c.callsLeft = c.countCalls(toks)
}

// hoist emits the FUNCTION calls of an expression, inner and left ones
// first, and returns the expression with each call replaced by its value.
func (c *compiler) hoist(toks []tok) []tok {
	var out []tok
	tg := targets(toks)
	i := 0
	for i < len(toks) {
		t := toks[i]
		if c.isCallAt(toks, i, tg[i]) {
			d := c.callable(t.text)
			args, next, ok := c.parseArgs(toks, i+1, t)
			i = next
			if !ok || !c.argsFit(d, args, t) {
				c.callsLeft--
				out = append(out, zeroOf(t.text, t))
				continue
			}
			for k := range args {
				args[k] = c.hoist(args[k])
			}
			out = append(out, c.emitCall(d, args, t, true))
			continue
		}
		if t.kind == kName && (i == 0 || !isKw(toks[i-1], "fn")) {
			if d := c.callable(t.text); d != nil && d.kind == dProc && !tg[i] {
				c.problem(t, Error, CodeSub, "sb_proc_value", t.text)
			}
		}
		out = append(out, t)
		i++
	}
	return out
}

// emitCall emits a call: the caller's frame saved when the call can come
// back to it, the arguments copied to the parameters, the GOSUB, the frame
// restored. For a FUNCTION it returns what holds the value: the result
// variable for the last call of the statement, else a temporary.
func (c *compiler) emitCall(d *subDef, args [][]tok, at tok, keep bool) tok {
	frame := c.frame(d)
	c.push(frame, at)
	params := make([]string, len(d.params))
	for k, p := range d.params {
		params[k] = p.text
		if d.kind != dSub {
			params[k] = mangle(d, p.text)
		}
	}
	hazard := false
	for k := 1; k < len(args) && !hazard; k++ {
		for _, t := range args[k] {
			for j := 0; j < k; j++ {
				if t.kind == kName && t.text == params[j] {
					hazard = true
				}
			}
		}
	}
	vals := make([][]tok, len(args))
	for k, a := range args {
		vals[k] = c.expression(a)
		if hazard {
			t := c.temp(suffixOf(params[k]), at)
			c.emit(append([]tok{t, mk(kOp, "=", at)}, vals[k]...), at, false)
			vals[k] = []tok{t}
		}
	}
	for k, v := range vals {
		c.emit(append([]tok{mk(kName, params[k], at), mk(kOp, "=", at)}, v...), at, false)
	}
	// the arguments are read: their temporaries are free
	kept := c.live[:0]
	for _, l := range c.live {
		used := false
		for _, a := range args {
			for _, t := range a {
				used = used || t.kind == kName && t.text == l
			}
		}
		if !used {
			kept = append(kept, l)
		}
	}
	c.live = kept
	c.emit([]tok{mk(kKw, "gosub", at), c.userRef(d.name.text, at)}, at, false)
	c.pop(frame, at)
	if d.kind != dFunc || !keep {
		return tok{}
	}
	res := mk(kName, resultName(d), at)
	c.callsLeft--
	if c.callsLeft <= 0 {
		return res
	}
	t := c.temp(suffixOf(d.name.text), at)
	c.emit([]tok{t, mk(kOp, "=", at), res}, at, false)
	c.live = append(c.live, t.text)
	return t
}

// frame lists what a call must save: nothing unless the callee is in the
// caller's component of the call graph; then the caller's parameters,
// locals and live temporaries.
func (c *compiler) frame(d *subDef) []string {
	s := c.scope
	if s == nil || s.scc == 0 || s.scc != d.scc {
		return nil
	}
	var out []string
	if s.kind != dSub {
		for _, list := range [][]tok{s.params, s.locals} {
			for _, p := range list {
				out = append(out, mangle(s, p.text))
			}
		}
	}
	out = append(out, c.live...)
	return append(out, c.extraLive...)
}

func splitTypes(vars []string) (nums, strs []string) {
	for _, v := range vars {
		if strings.HasSuffix(v, "$") {
			strs = append(strs, v)
		} else {
			nums = append(nums, v)
		}
	}
	return nums, strs
}

// slot is #stack(#sp+k) or #stack$(#sp+k).
func slot(arr string, k int, at tok) []tok {
	out := []tok{mk(kName, arr, at), mk(kOp, "(", at), mk(kName, stackPtr, at)}
	if k > 0 {
		out = append(out, mk(kOp, "+", at), mk(kNum, itoa(k), at))
	}
	return append(out, mk(kOp, ")", at))
}

func (c *compiler) push(vars []string, at tok) {
	if len(vars) == 0 {
		return
	}
	nums, strs := splitTypes(vars)
	n := max(len(nums), len(strs))
	c.slots = max(c.slots, n)
	c.stackNum = c.stackNum || len(nums) > 0
	c.stackStr = c.stackStr || len(strs) > 0
	for k, v := range nums {
		c.emit(append(slot(stackName, k, at), mk(kOp, "=", at), mk(kName, v, at)), at, false)
	}
	for k, v := range strs {
		c.emit(append(slot(stackName+"$", k, at), mk(kOp, "=", at), mk(kName, v, at)), at, false)
	}
	c.emit([]tok{mk(kName, stackPtr, at), mk(kOp, "=", at), mk(kName, stackPtr, at), mk(kOp, "+", at), mk(kNum, itoa(n), at)}, at, false)
}

func (c *compiler) pop(vars []string, at tok) {
	if len(vars) == 0 {
		return
	}
	nums, strs := splitTypes(vars)
	n := max(len(nums), len(strs))
	c.emit([]tok{mk(kName, stackPtr, at), mk(kOp, "=", at), mk(kName, stackPtr, at), mk(kOp, "-", at), mk(kNum, itoa(n), at)}, at, false)
	for k, v := range nums {
		c.emit(append([]tok{mk(kName, v, at), mk(kOp, "=", at)}, slot(stackName, k, at)...), at, false)
	}
	for k, v := range strs {
		c.emit(append([]tok{mk(kName, v, at), mk(kOp, "=", at)}, slot(stackName+"$", k, at)...), at, false)
	}
}

// dimStack puts the DIM of the software stack in front of the program when
// a frame was saved.
func (c *compiler) dimStack() {
	if c.slots == 0 || len(c.items) == 0 {
		return
	}
	first := c.items[0]
	at := tok{file: first.file, line: first.line}
	size := mk(kNum, itoa(stackDepth*c.slots), at)
	toks := []tok{mk(kKw, "dim", at)}
	if c.stackNum {
		toks = append(toks, mk(kName, stackName, at), mk(kOp, "(", at), size, mk(kOp, ")", at))
	}
	if c.stackStr {
		if c.stackNum {
			toks = append(toks, mk(kOp, ",", at))
		}
		toks = append(toks, mk(kName, stackName+"$", at), mk(kOp, "(", at), size, mk(kOp, ")", at))
	}
	c.items = append([]item{{toks: toks, file: first.file, line: first.line}}, c.items...)
}
