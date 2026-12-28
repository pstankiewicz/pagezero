package sbasic

import (
	"pagezero/internal/lang/basic"
	"sort"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

// item is the statements of one source line on their way into a numbered
// line.
type item struct {
	toks     []tok
	file     int
	line     int
	labels   []string
	endsLine bool // nothing may follow it on its numbered line
	alone    bool // #pack off: nothing comes before or after it on its line
	inSub    bool // inside a SUB, PROC or FUNCTION body
}

type blockKind uint8

const (
	bIf blockKind = iota
	bLoop
	bFor
	bSub
	bRepeat
	bSelect
	bProc // PROC or FUNCTION
)

type block struct {
	kind      blockKind
	head      tok
	next, end string // labels: where a false IF goes, where the block ends
	top       string // loop start
	hasElse   bool
	wend      bool // started with WHILE
	loopVar   *tok // FOR
	def       *subDef
	sawCase   bool  // SELECT: a CASE came
	value     []tok // SELECT: what the cases compare with
	// IF whose conditions fold to constants so far: no test is emitted.
	cfold bool
	live  bool // cfold: the branch being compiled is the one that runs
	taken bool // cfold: a branch that runs has come, the rest is dropped
}

// defKind tells SUB (global parameters) from PROC and FUNCTION (their own
// parameters and locals).
type defKind uint8

const (
	dSub defKind = iota
	dProc
	dFunc
)

type subDef struct {
	name    tok
	params  []tok
	kind    defKind
	locals  []tok
	vars    map[string]bool // PROC, FUNCTION: parameters and locals as written
	names   map[string]bool // every name the body uses (for the call graph)
	callees []*subDef
	scc     int  // strongly connected component of the call graph
	endTok  *tok // the END SUB / PROC / FUNCTION, nil when missing
}

type compiler struct {
	opts    Options
	dialect *basic.Dialect          // never nil
	dw      *dialectInfo            // nil for BASIC V2
	dirs    map[int]basic.Directive // #dialect lines of the main file by 0-based line
	files   []string
	diags   []Diagnostic
	units   []unit
	total   int
	noPack  bool // #pack off is in force while loading
	alone   bool // the unit being compiled is under #pack off

	lines      [][]tok // parallel to units; nil for asm
	items      []item
	pending    []string
	counter    int
	used       map[string]bool // generated and restore labels something jumps to
	blocks     []*block
	open       [16]int // open blocks per kind, kept by pushBlock and popBlock
	labelTok   map[string]tok
	following  []tok             // the logical line after the one being compiled
	varConsts  []varConst        // var const declarations, in order
	restoreTo  map[string]bool   // labels some RESTORE points to
	alias      map[string]string // generated and user labels that stand for another label
	dead       *block            // the constant IF whose dropped branch is being skipped
	deadIfs    int               // IF blocks opened inside the dropped branch
	dropped    map[string]bool   // labels inside dropped branches
	consts     map[string]string
	overridden map[string]bool // consts whose value a define or override set
	implicit   map[string]bool // consts that a define made, with no const in the source
	skipDefs   []string        // profile defines dropped because the program binds the name
	dupOver    []string        // override names that fold to the same lower-case name
	subs       map[string]*subDef
	refs       []Ref
	names      map[string]string
	asmNext    int
	usesAddr   bool
	tempN      int

	defs      []*subDef // in the order of the source
	scope     *subDef   // the SUB, PROC or FUNCTION being compiled, nil outside
	hoistN    int       // temporaries of the statement being compiled
	callsLeft int       // function calls of the statement not emitted yet
	live      []string  // temporaries that hold a value while calls run
	extraLive []string  // the SELECT temporary while a CASE is tested
	slots     int       // largest frame saved on the software stack
	stackNum  bool      // a frame held a number
	stackStr  bool      // a frame held a string

	backs []backJump // loop ends that jump back to the loop's start

	res Result
}

// backJump is the jump a loop end makes back to its start: BASIC V2 finds a
// line below the running one by searching from the first line of the program.
type backJump struct {
	item  int    // the index in items of the jump
	label string // the loop start
	kw    string // DO, WHILE or REPEAT
	at    tok    // the LOOP, WEND or UNTIL
}

// noteBack records that the item just emitted jumps back to label.
func (c *compiler) noteBack(before int, label, kw string, at tok) {
	if len(c.items) > before {
		c.backs = append(c.backs, backJump{item: len(c.items) - 1, label: label, kw: kw, at: at})
	}
}

func (c *compiler) diag(file, line, col, end int, sev Severity, code, key string, args ...string) {
	name := ""
	if file >= 0 && file < len(c.files) {
		name = c.files[file]
	}
	c.diags = append(c.diags, Diagnostic{
		Pos: Pos{File: name, Line: line + 1, Col: col + 1}, EndCol: end + 1,
		Severity: sev, Code: code, Message: text(key, args), Key: key, Args: args,
	})
}

func (c *compiler) problem(t tok, sev Severity, code, key string, args ...string) {
	end := t.end
	if end <= t.col {
		end = t.col + 1
	}
	c.diag(t.file, t.line, t.col, end, sev, code, key, args...)
}

func (c *compiler) fail(t tok, key string, args ...string) {
	c.problem(t, Error, CodeSyntax, key, args...)
}

func mk(k kind, text string, at tok) tok {
	return tok{kind: k, text: text, file: at.file, line: at.line, col: at.col, end: at.end}
}

func (c *compiler) newLabel() string {
	c.counter++
	return "\x00" + itoa(c.counter)
}

func (c *compiler) place(label string) { c.pending = append(c.pending, label) }

func (c *compiler) emit(toks []tok, at tok, ends bool) {
	toks = shortenThenGoto(toks)
	c.items = append(c.items, item{toks: toks, file: at.file, line: at.line, labels: c.pending, endsLine: ends, alone: c.alone, inSub: c.scope != nil})
	c.pending = nil
}

// shortenThenGoto turns THEN GOTO <line> into THEN <line>: both jump, the
// second is 5 characters shorter.
func shortenThenGoto(toks []tok) []tok {
	for i := 0; i+2 < len(toks); i++ {
		if isKw(toks[i], "then") && isKw(toks[i+1], "goto") && toks[i+2].kind == kRef {
			out := make([]tok, 0, len(toks)-1)
			out = append(out, toks[:i+1]...)
			return shortenThenGoto(append(out, toks[i+2:]...))
		}
	}
	return toks
}

func (c *compiler) ref(label string, at tok) tok {
	c.used[label] = true
	t := mk(kRef, label, at)
	t.label = label
	return t
}

func (c *compiler) userRef(label string, at tok) tok {
	t := c.ref(label, at)
	c.refs = append(c.refs, Ref{Label: label, Pos: Pos{File: c.files[at.file], Line: at.line + 1, Col: at.col + 1}, EndCol: at.end + 1})
	return t
}

func (c *compiler) addr(label string, at tok, hi bool) tok {
	c.used[label] = true
	c.usesAddr = true
	t := mk(kAddr, label, at)
	t.label, t.hi = label, hi
	return t
}

func isKw(t tok, text string) bool   { return t.kind == kKw && t.text == text }
func isWord(t tok, text string) bool { return t.kind == kWord && t.text == text }
func isOp(t tok, text string) bool   { return t.kind == kOp && t.text == text }

func stem(name string) string {
	if n := len(name); n > 0 && (name[n-1] == '$' || name[n-1] == '%') {
		return name[:n-1]
	}
	return name
}

// lexUnits tokenizes every unit.
func (c *compiler) lexUnits() {
	c.lines = make([][]tok, len(c.units))
	for ui, u := range c.units {
		c.alone = u.alone
		if u.asm != nil {
			continue
		}
		var toks []tok
		data := false
		for _, p := range u.parts {
			start := len(toks)
			toks, data = scanLine(toks, p.text, p.file, p.line, data, c.dw)
			c.keywordNames(toks[start:])
			for _, t := range toks[start:] {
				if t.kind == kErr && t.text != "" {
					c.problem(t, Error, CodeSyntax, "sb_cannot_here", t.text)
				}
				if t.kind == kNum && (p.text[t.col] == '$' || p.text[t.col] == '%') {
					if v, _ := strconv.Atoi(t.text); v > 0xFFFF {
						c.problem(t, Error, CodeNumberRange, "sb_over_65535", p.text[t.col:t.end])
					}
				}
			}
		}
		out := toks[:0]
		for _, t := range toks {
			if t.kind != kComment && t.kind != kErr {
				out = append(out, t)
			}
		}
		promote(out)
		c.lines[ui] = out
	}
}

// collect finds labels, constants, subs, procs and functions with their
// locals, and the call graph.
func (c *compiler) collect() {
	var cur *subDef
	c.implicitConsts()
	for _, toks := range c.lines {
		if len(toks) >= 2 && toks[0].kind == kName && toks[1].kind == kColon {
			name := toks[0].text
			if name[len(name)-1] == '$' || name[len(name)-1] == '%' {
				c.fail(toks[0], "sb_label_end", name[len(name)-1:])
			} else {
				c.defineLabel(toks[0])
			}
			toks = toks[2:]
		}
		if len(toks) == 0 {
			continue
		}
		switch {
		case isVarConst(toks):
			c.collectVarConst(toks)
		case isWord(toks[0], "const"):
			c.collectConst(toks)
		case isWord(toks[0], "sub"):
			cur = c.collectSub(toks, dSub)
		case isWord(toks[0], "proc"):
			cur = c.collectSub(toks, dProc)
		case isWord(toks[0], "function"):
			cur = c.collectSub(toks, dFunc)
		case isKw(toks[0], "end") && len(toks) == 2 && (isWord(toks[1], "sub") || isWord(toks[1], "proc") || isWord(toks[1], "function")):
			if cur != nil {
				end := toks[0]
				cur.endTok = &end
			}
			cur = nil
		case cur != nil && cur.kind != dSub && isLocalWord(toks[0]):
			c.collectLocal(cur, toks)
		}
		if cur != nil {
			for _, t := range toks {
				if t.kind == kName {
					cur.names[t.text] = true
				}
			}
		}
	}
	c.checkImplicit()
	for name, v := range c.consts {
		_ = v
		if lt, ok := c.labelTok[name]; ok && !c.implicit[name] {
			c.problem(lt, Error, CodeName, "sb_const_label", name)
		}
	}
	c.checkOverrides()
	c.checkLocals()
	c.callGraph()
}

// isLocalWord reports whether t is LOCAL: structured BASIC's word, or a
// dialect's keyword of the same spelling inside a PROC or FUNCTION.
func isLocalWord(t tok) bool {
	return (t.kind == kWord || t.kind == kKw) && t.text == "local"
}

func (c *compiler) defineLabel(t tok) bool {
	if first, ok := c.labelTok[t.text]; ok {
		c.problem(t, Error, CodeDupLabel, "sb_label_again", t.text, itoa(first.line+1))
		return false
	}
	c.labelTok[t.text] = t
	return true
}

func (c *compiler) collectConst(toks []tok) {
	defer c.applyDefine(toks)
	head := len(toks) >= 4 && toks[1].kind == kName && isOp(toks[2], "=")
	ok := head && (len(toks) == 4 && (toks[3].kind == kNum || toks[3].kind == kStr) ||
		len(toks) == 5 && isOp(toks[3], "-") && toks[4].kind == kNum)
	if !head {
		c.problem(toks[0], Error, CodeConst, "sb_const_syntax")
		return
	}
	if _, dup := c.consts[toks[1].text]; dup {
		c.problem(toks[1], Error, CodeName, "sb_const_again", toks[1].text)
		return
	}
	if ok {
		var sb strings.Builder
		for _, t := range toks[3:] {
			sb.WriteString(t.text)
		}
		c.consts[toks[1].text] = sb.String()
		return
	}
	v, bad, why := c.foldConst(toks[3:])
	if bad != nil {
		key := "sb_const_expr"
		if why != "" {
			key += "_" + why
		}
		c.problem(*bad, Error, CodeConst, key, toks[1].text)
		return
	}
	if v.str {
		c.consts[toks[1].text] = `"` + v.s + `"`
	} else {
		c.consts[toks[1].text] = strconv.FormatFloat(v.n, 'f', -1, 64)
	}
}

// applyDefine replaces the value of the const that toks declared with the
// define or override of the same name. A string const cannot be replaced.
func (c *compiler) applyDefine(toks []tok) {
	if len(toks) < 2 || toks[1].kind != kName {
		return
	}
	name := toks[1].text
	val, ok := c.opts.Overrides[name]
	if !ok {
		if val, ok = c.opts.Defines[name]; !ok {
			return
		}
	}
	cur, have := c.consts[name]
	if !have {
		return
	}
	if strings.HasPrefix(cur, `"`) {
		if _, strict := c.opts.Overrides[name]; strict {
			c.problem(toks[1], Error, CodeConst, "sb_define_string", name)
		}
		return
	}
	c.consts[name] = strconv.FormatInt(val, 10)
	c.overridden[name] = true
}

// implicitConsts makes a numeric const of every define or override whose name
// the source does not declare with const, as if `const name = value` stood at
// the top of the program. A name that is no plain identifier is left out.
func (c *compiler) implicitConsts() {
	declared := map[string]bool{}
	for _, toks := range c.lines {
		if len(toks) >= 2 && toks[0].kind == kName && toks[1].kind == kColon {
			toks = toks[2:]
		}
		if len(toks) >= 2 && isWord(toks[0], "const") && toks[1].kind == kName {
			declared[toks[1].text] = true
		}
	}
	add := func(m map[string]int64) {
		for name, val := range m {
			if declared[name] || c.implicit[name] || !plainName(name) {
				continue
			}
			c.consts[name] = strconv.FormatInt(val, 10)
			c.overridden[name] = true
			c.implicit[name] = true
		}
	}
	add(c.opts.Overrides)
	add(c.opts.Defines)
}

// plainName reports whether s is a lower-case identifier without a type suffix.
func plainName(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= 'a' && b <= 'z' || i > 0 && (b >= '0' && b <= '9' || b == '_')) {
			return false
		}
	}
	return s != ""
}

// checkImplicit reports a define that made a const of a name the program uses
// as a variable, an array, a label or a procedure: the define would change what
// the program means. An override whose name the program never uses is the
// typo sb_define_unknown; a define that is not used leaves no const.
func (c *compiler) checkImplicit() {
	if len(c.implicit) == 0 {
		return
	}
	reported := map[string]bool{}
	clash := func(t tok) {
		if reported[t.text] {
			return
		}
		reported[t.text] = true
		if _, strict := c.opts.Overrides[t.text]; !strict {
			// A profile define is shared by every target: skip it for this
			// program (Compile runs again without it) instead of failing.
			c.skipDefs = append(c.skipDefs, t.text)
			return
		}
		c.problem(t, Error, CodeName, "sb_define_clash", t.text)
	}
	// Clashes another check reports as an error already (var const, a PROC or
	// FUNCTION parameter, LOCAL): only a profile define is dropped here.
	quiet := func(t tok) {
		if reported[t.text] {
			return
		}
		reported[t.text] = true
		if _, strict := c.opts.Overrides[t.text]; !strict {
			c.skipDefs = append(c.skipDefs, t.text)
		}
	}
	for _, toks := range c.lines {
		if isVarConst(toks) && len(toks) > 2 && c.implicit[toks[2].text] {
			quiet(toks[2])
		}
	}
	for _, d := range c.defs {
		if d.kind != dSub {
			for _, list := range [][]tok{d.params, d.locals} {
				for _, p := range list {
					if c.implicit[p.text] {
						quiet(p)
					}
				}
			}
		}
	}
	// Names the compiler binds elsewhere: SUB parameters (PROC and FUNCTION
	// parameters and LOCAL are reported by checkLocals), DEF FN names and
	// parameters, and the targets assignStatement knows (LET, FOR, INPUT,
	// INPUT#, GET, GET#, READ, DIM and a plain assignment).
	for _, d := range c.defs {
		if d.kind == dSub {
			for _, p := range d.params {
				if c.implicit[p.text] {
					clash(p)
				}
			}
		}
	}
	bound := map[string]bool{}
	used := map[string]bool{}
	for _, toks := range c.lines {
		if len(toks) >= 2 && toks[0].kind == kName && toks[1].kind == kColon {
			toks = toks[2:]
		}
		start := 0
		for k := 0; k <= len(toks); k++ {
			if k < len(toks) && toks[k].kind != kColon && !isKw(toks[k], "then") && !isKw(toks[k], "else") {
				continue
			}
			stmt := toks[start:k]
			start = k + 1
			if len(stmt) > 0 && isKw(stmt[0], "def") {
				for _, t := range stmt {
					if isOp(t, "=") {
						break
					}
					if t.kind == kName && c.implicit[t.text] {
						clash(t)
					}
				}
				continue
			}
			c.assignStatement(stmt, bound, nil, nil, nil)
			for _, t := range stmt {
				if t.kind == kName && bound[t.text] && c.implicit[t.text] {
					clash(t)
				}
			}
		}
	}
	for _, toks := range c.lines {
		for i, t := range toks {
			if t.kind == kName && c.implicit[t.text] && i+1 < len(toks) && isOp(toks[i+1], "(") &&
				(i == 0 || !isKw(toks[i-1], "fn")) {
				clash(t) // an array read or written
			}
		}
		start := true // the first token of a statement
		var head string
		for i, t := range toks {
			if t.kind == kColon || isKw(t, "then") || isKw(t, "else") {
				start, head = true, ""
				continue
			}
			if t.kind != kName {
				if start && (t.kind == kKw || t.kind == kWord) {
					head = t.text
					if head != "let" {
						start = false
					}
				} else {
					start = false
				}
				continue
			}
			used[t.text] = true
			if !c.implicit[t.text] {
				start = false
				continue
			}
			next := tok{}
			if i+1 < len(toks) {
				next = toks[i+1]
			}
			switch {
			case start && (isOp(next, "=") || isOp(next, "(")):
				clash(t) // an assignment to a variable or an array element
			case head == "for":
				if i > 0 && isKw(toks[i-1], "for") {
					clash(t) // the loop variable
				}
			case head == "dim" || head == "read" || head == "input" || head == "get" ||
				head == "next":
				clash(t)
			}
			start = false
		}
	}
	for name := range c.implicit {
		if _, ok := c.labelTok[name]; ok {
			clash(c.labelTok[name])
		}
		if d := c.subs[name]; d != nil {
			clash(d.name)
		}
	}
	for name := range c.implicit {
		if !used[name] {
			delete(c.implicit, name)
			delete(c.consts, name)
			delete(c.overridden, name)
		}
	}
}

// checkOverrides reports an override that matched no numeric const.
func (c *compiler) checkOverrides() {
	for _, n := range c.dupOver {
		c.diag(0, 0, 0, 1, Error, CodeConst, "sb_define_dup", n)
	}
	names := make([]string, 0, len(c.opts.Overrides))
	for n := range c.opts.Overrides {
		if !c.overridden[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if cur, ok := c.consts[n]; ok && strings.HasPrefix(cur, `"`) {
			continue // reported at the const
		}
		c.diag(0, 0, 0, 1, Error, CodeConst, "sb_define_unknown", n)
	}
}

// collectSub reads the head of a SUB, PROC or FUNCTION. It returns the
// definition, or nil when the head is wrong.
func (c *compiler) collectSub(toks []tok, kind defKind) *subDef {
	if len(toks) < 2 || toks[1].kind != kName || kind != dFunc && stem(toks[1].text) != toks[1].text {
		key := "sb_sub_syntax"
		switch kind {
		case dProc:
			key = "sb_proc_syntax"
		case dFunc:
			key = "sb_func_syntax"
		}
		c.problem(toks[0], Error, CodeSub, key)
		return nil
	}
	def := &subDef{name: toks[1], kind: kind, vars: map[string]bool{}, names: map[string]bool{}}
	rest := toks[2:]
	if len(rest) > 0 {
		if !isOp(rest[0], "(") || !isOp(rest[len(rest)-1], ")") {
			c.problem(rest[0], Error, CodeSub, "sb_sub_parens")
			return nil
		}
		inner := rest[1 : len(rest)-1]
		for i := 0; i < len(inner); i += 2 {
			if inner[i].kind != kName || i+1 < len(inner) && !isOp(inner[i+1], ",") {
				c.problem(inner[i], Error, CodeSub, "sb_sub_params")
				return nil
			}
			for _, p := range def.params {
				if p.text == inner[i].text {
					c.problem(inner[i], Error, CodeName, "sb_param_again", p.text)
				}
			}
			def.params = append(def.params, inner[i])
			if kind != dSub {
				def.vars[inner[i].text] = true
			}
		}
	}
	if !c.defineLabel(toks[1]) {
		return nil
	}
	c.subs[toks[1].text] = def
	c.defs = append(c.defs, def)
	return def
}

// compile runs all passes.
func (c *compiler) compile() {
	c.lexUnits()
	c.collect()
	c.emitVarConsts()
	c.restoreTo = map[string]bool{}
	for _, toks := range c.lines {
		for i := 0; i+1 < len(toks); i++ {
			if isKw(toks[i], "restore") && toks[i+1].kind == kName {
				c.restoreTo[toks[i+1].text] = true
			}
		}
	}
	for ui, u := range c.units {
		c.alone = u.alone
		if u.asm != nil {
			if c.dead == nil {
				c.asmUnit(u.asm)
			}
		} else {
			c.following = nil
			if ui+1 < len(c.lines) {
				c.following = c.lines[ui+1]
			}
			c.line(c.lines[ui])
		}
	}
	for _, b := range c.blocks {
		var need string
		switch b.kind {
		case bIf:
			need = "END IF"
		case bLoop:
			need = "LOOP / WEND"
		case bFor:
			need = "NEXT / END FOR"
		case bSub:
			need = "END SUB"
		case bRepeat:
			need = "UNTIL"
		case bSelect:
			need = "END SELECT"
		case bProc:
			need = "END " + strings.ToUpper(b.head.text)
		}
		c.problem(b.head, Error, CodeBlock, "sb_no_end", strings.ToUpper(b.head.text), need)
	}
	c.dimStack()
	for _, r := range c.refs {
		if c.dropped[r.Label] {
			c.diags = append(c.diags, Diagnostic{Pos: r.Pos, EndCol: r.EndCol, Severity: Error, Code: CodeLabel,
				Message: text("sb_label_dropped", []string{r.Label}), Key: "sb_label_dropped", Args: []string{r.Label}})
		}
	}
	c.checkAssigned()
	c.mapNames()
	c.checkEmitted()
	c.number()
}

// line compiles one logical line.
func (c *compiler) line(toks []tok) {
	if len(toks) == 0 {
		return
	}
	if c.dead != nil && c.deadLine(toks) {
		return
	}
	if len(toks) >= 2 && toks[0].kind == kName && toks[1].kind == kColon {
		if lt, ok := c.labelTok[toks[0].text]; ok && lt.line == toks[0].line && lt.file == toks[0].file && lt.col == toks[0].col {
			c.place(toks[0].text)
		}
		toks = toks[2:]
		if len(toks) == 0 {
			return
		}
	}
	toks = c.localize(toks)
	c.forBounds(toks)
	head := toks[0]
	word := ""
	if head.kind == kWord || head.kind == kKw {
		word = head.text
	}
	if b := c.top(); b != nil && b.kind == bSelect && !b.sawCase &&
		!isWord(head, "case") && !(isKw(head, "end") && len(toks) == 2 && isWord(toks[1], "select")) {
		c.problem(head, Error, CodeBlock, "sb_case_first")
		return
	}
	switch {
	case word == "const" || isVarConst(toks):
		return
	case word == "sub" && head.kind == kWord:
		c.subStart(toks)
		return
	case (word == "proc" || word == "function") && head.kind == kWord:
		c.procStart(toks)
		return
	case isKw(head, "end") && len(toks) == 2 && (isWord(toks[1], "proc") || isWord(toks[1], "function")):
		c.procEnd(toks)
		return
	case word == "select" && head.kind == kWord:
		c.selectStart(toks)
		return
	case word == "case" && head.kind == kWord:
		c.caseStmt(toks)
		return
	case isKw(head, "end") && len(toks) == 2 && isWord(toks[1], "select"):
		c.selectEnd(toks)
		return
	case word == "repeat" && head.kind == kWord:
		b := &block{kind: bRepeat, head: head, top: c.newLabel(), end: c.newLabel()}
		c.place(b.top)
		c.pushBlock(b)
		return
	case word == "until" && head.kind == kWord:
		c.repeatEnd(toks)
		return
	case isKw(head, "end") && len(toks) == 2 && isWord(toks[1], "while"):
		c.loopEnd(toks[:1], "wend")
		return
	case word == "if" && head.kind == kKw && isKw(toks[len(toks)-1], "then") && len(toks) > 2:
		if truth, ok := c.foldCond(toks[1 : len(toks)-1]); ok {
			b := &block{kind: bIf, head: head, end: c.newLabel(), cfold: true, live: truth, taken: truth}
			c.pushBlock(b)
			if !truth {
				c.dead, c.deadIfs = b, 0
			}
			return
		}
		b := &block{kind: bIf, head: head, next: c.newLabel(), end: c.newLabel()}
		c.pushBlock(b)
		c.condJump(toks[1:len(toks)-1], b.next, head, true)
		return
	case head.kind == kWord && (word == "elseif" || word == "else" || word == "endif"),
		isKw(head, "end") && len(toks) == 2 && (isKw(toks[1], "if") || isKw(toks[1], "for") || isWord(toks[1], "sub")):
		c.endWord(toks, word)
		return
	case head.kind == kWord && (word == "do" || word == "while"):
		b := &block{kind: bLoop, head: head, top: c.newLabel(), end: c.newLabel(), wend: word == "while"}
		c.place(b.top)
		c.pushBlock(b)
		cond := toks[1:]
		if word == "while" {
			cond = append([]tok{head}, toks[1:]...)
		}
		if len(cond) > 0 {
			c.loopCond(cond, b.end, head, true)
		}
		return
	case head.kind == kWord && (word == "loop" || word == "wend"):
		c.loopEnd(toks, word)
		return
	case isKw(head, "for") && !hasKw(toks, "next"):
		b := &block{kind: bFor, head: head, end: c.newLabel()}
		if len(toks) > 1 && toks[1].kind == kName {
			v := toks[1]
			b.loopVar = &v
		}
		c.pushBlock(b)
		c.stmts(toks)
		return
	case isKw(head, "next"):
		c.nextStmt(toks)
		return
	case head.kind == kWord && word != "exit" && word != "call" && word != "local":
		c.fail(head, "sb_cannot_start", strings.ToUpper(word))
		return
	}
	if isKw(head, "if") && c.constIf(toks) {
		return
	}
	c.stmts(toks)
}

// constIf compiles a one-line IF at the start of a line whose condition
// folds to a constant: false drops the whole line, true keeps the statements
// after THEN. It reports whether it did.
func (c *compiler) constIf(toks []tok) bool {
	k := -1
	for i, t := range toks {
		if i > 0 && (isKw(t, "then") || isKw(t, "goto")) {
			k = i
			break
		}
	}
	if k < 0 {
		return false
	}
	truth, ok := c.foldCond(toks[1:k])
	if !ok {
		return false
	}
	rest := toks[k+1:]
	if isKw(toks[k], "goto") {
		rest = toks[k:]
	}
	if len(rest) > 0 && rest[0].kind == kNum && isKw(toks[k], "then") {
		c.fail(rest[0], "sb_no_numbers")
		return true
	}
	if !truth {
		c.checkDropped(rest)
		c.keepData(rest, false)
		return true
	}
	rest = skipThenData(rest)
	if len(rest) == 0 {
		return true
	}
	if rest[0].kind == kName && c.isLabel(rest[0].text) && c.callable(rest[0].text) == nil {
		c.statements(append([]tok{mk(kKw, "goto", rest[0])}, rest...))
	} else {
		c.stmts(rest)
	}
	return true
}

// skipThenData removes a DATA statement that stands right after THEN: the
// C64 never lets READ find it, so it must not move to the start of a
// statement. The statements behind it stay.
func skipThenData(rest []tok) []tok {
	if len(rest) == 0 || !isKw(rest[0], "data") {
		return rest
	}
	i := 1
	if i < len(rest) && rest[i].kind == kRaw {
		i++
	}
	if i < len(rest) && rest[i].kind == kColon {
		i++
	}
	return rest[i:]
}

// checkDropped compiles the text of a dropped one-line IF only to report its
// errors (labels that do not exist, a misplaced ELSE) and throws the output
// away.
func (c *compiler) checkDropped(rest []tok) {
	if len(rest) == 0 {
		return
	}
	items, pending, refs := len(c.items), c.pending, len(c.refs)
	used := make(map[string]bool, len(c.used))
	for k, v := range c.used {
		used[k] = v
	}
	c.stmts(rest)
	c.items, c.pending, c.refs, c.used = c.items[:items], pending, c.refs[:refs], used
}

// keepData emits the DATA statements of dropped code: READ finds DATA
// wherever it is, whether or not an IF around it runs. It must be at the
// start of a statement, as READ sees nothing else: the start of the code
// (atStart) or right after a colon. DATA right after THEN or ELSE is part of
// the IF and is dropped with it.
func (c *compiler) keepData(toks []tok, atStart bool) {
	for i, t := range toks {
		if !isKw(t, "data") {
			continue
		}
		if i == 0 && !atStart || i > 0 && toks[i-1].kind != kColon {
			continue
		}
		item := []tok{t}
		if i+1 < len(toks) && toks[i+1].kind == kRaw {
			item = append(item, toks[i+1])
		}
		c.emit(item, t, false)
	}
}

// deadLine skips a line inside a branch that a constant IF removed. It
// returns false for the ELSE, ELSEIF or END IF that ends the skipping, which
// the caller then compiles.
func (c *compiler) deadLine(toks []tok) bool {
	rest := toks
	var label *tok
	if len(rest) >= 2 && rest[0].kind == kName && rest[1].kind == kColon {
		label = &rest[0]
		rest = rest[2:]
	}
	if len(rest) > 0 {
		head := rest[0]
		word := ""
		if head.kind == kWord || head.kind == kKw {
			word = head.text
		}
		switch {
		case word == "if" && head.kind == kKw && isKw(rest[len(rest)-1], "then") && len(rest) > 2:
			c.deadIfs++
		case head.kind == kWord && word == "endif",
			isKw(head, "end") && len(rest) == 2 && isKw(rest[1], "if"):
			if c.deadIfs == 0 {
				c.dead = nil
				return false
			}
			c.deadIfs--
		case head.kind == kWord && (word == "else" || word == "elseif"):
			if c.deadIfs == 0 && !c.dead.taken {
				c.dead = nil
				return false
			}
		case head.kind == kWord && (word == "sub" || word == "proc" || word == "function") && len(rest) > 1:
			c.problem(rest[1], Error, CodeSub, "sb_def_dropped", rest[1].text)
		}
	}
	if label != nil {
		if lt, ok := c.labelTok[label.text]; ok && lt.line == label.line && lt.file == label.file && lt.col == label.col {
			c.dropped[label.text] = true
		}
	}
	c.keepData(rest, true)
	return true
}

func hasKw(toks []tok, text string) bool {
	for _, t := range toks {
		if isKw(t, text) {
			return true
		}
	}
	return false
}

func (c *compiler) top() *block {
	if n := len(c.blocks); n > 0 {
		return c.blocks[n-1]
	}
	return nil
}

func (c *compiler) nextStmt(toks []tok) {
	count := 1
	if names := countNames(toks[1:]); names > 1 {
		count = names
	}
	var ended []*block
	for k := 0; k < count; k++ {
		b := c.top()
		if b == nil || b.kind != bFor {
			if b != nil && k == 0 && c.hasOpen(bFor) {
				c.fail(toks[0], "sb_next_open", blockName(b))
			}
			break
		}
		c.popBlock()
		ended = append(ended, b)
	}
	c.statements(toks)
	for _, b := range ended {
		c.place(b.end)
	}
}

func countNames(toks []tok) int {
	n := 0
	for _, t := range toks {
		if t.kind == kName {
			n++
		}
	}
	return n
}

func (c *compiler) hasOpen(k blockKind) bool { return c.open[k] > 0 }

func (c *compiler) pushBlock(b *block) {
	c.blocks = append(c.blocks, b)
	c.open[b.kind]++
}

func (c *compiler) popBlock() {
	n := len(c.blocks) - 1
	c.open[c.blocks[n].kind]--
	c.blocks = c.blocks[:n]
}

func blockName(b *block) string {
	switch b.kind {
	case bIf:
		return "IF"
	case bLoop:
		return "DO / WHILE"
	case bFor:
		return "FOR"
	case bRepeat:
		return "REPEAT"
	case bSelect:
		return "SELECT CASE"
	case bProc:
		return strings.ToUpper(b.head.text)
	}
	return "SUB"
}

func (c *compiler) subStart(toks []tok) {
	head := toks[0]
	if len(toks) < 2 || toks[1].kind != kName {
		return // reported by collect
	}
	if c.hasOpen(bSub) {
		c.fail(head, "sb_sub_nested")
	} else if c.hasOpen(bProc) {
		c.fail(head, "sb_proc_nested", "SUB")
	}
	b := &block{kind: bSub, head: head, end: c.newLabel()}
	c.jumpOver(b.end, head)
	if d, ok := c.subs[toks[1].text]; ok {
		c.place(toks[1].text)
		if d.name == toks[1] {
			c.scope = d
			b.def = d
		}
	}
	c.pushBlock(b)
}

func (c *compiler) endWord(toks []tok, word string) {
	head := toks[0]
	what := strings.ToUpper(head.text)
	if len(toks) > 1 {
		what += " " + strings.ToUpper(toks[1].text)
	}
	if isKw(head, "end") {
		word = "end " + toks[1].text
	}
	b := c.top()
	want := bIf
	switch word {
	case "end for":
		want = bFor
	case "end sub":
		want = bSub
	}
	if b == nil || b.kind != want {
		c.fail(head, "sb_without", what, map[blockKind]string{bIf: "IF … THEN", bFor: "FOR", bSub: "SUB"}[want])
		return
	}
	switch word {
	case "elseif", "else":
		if b.hasElse {
			c.fail(head, "sb_else_twice")
			return
		}
		if b.cfold && b.live {
			// the branch that runs is done: the rest is dropped
			b.live = false
			c.dead, c.deadIfs = b, 0
			return
		}
		if !b.cfold {
			if !c.fallsOut() {
				c.emit([]tok{mk(kKw, "goto", head), c.ref(b.end, head)}, head, true)
			}
			c.place(b.next)
		}
		cond := toks[1:]
		if word == "else" && len(cond) > 0 && isKw(cond[0], "if") {
			cond = cond[1:]
			word = "elseif"
		}
		if word == "elseif" {
			if len(cond) < 2 || !isKw(cond[len(cond)-1], "then") {
				c.fail(head, "sb_elseif_syntax")
				return
			}
			if b.cfold {
				if truth, ok := c.foldCond(cond[:len(cond)-1]); ok {
					b.live, b.taken = truth, truth
					if !truth {
						c.dead, c.deadIfs = b, 0
					}
					return
				}
				b.cfold = false
			}
			b.next = c.newLabel()
			c.condJump(cond[:len(cond)-1], b.next, head, true)
			return
		}
		if len(toks) > 1 {
			c.fail(toks[1], "sb_else_alone")
		}
		b.hasElse = true
		b.next = ""
		b.live, b.taken = true, true
	case "end for":
		c.popBlock()
		next := []tok{mk(kKw, "next", head)}
		if b.loopVar != nil {
			next = append(next, *b.loopVar)
		}
		c.emit(next, head, false)
		c.place(b.end)
	case "end sub":
		c.popBlock()
		if !c.fallsOut() {
			c.emit([]tok{mk(kKw, "return", head)}, head, true)
		}
		c.place(b.end)
		c.scope = nil
	default: // end if, endif
		c.popBlock()
		if b.next != "" {
			c.place(b.next)
		}
		c.place(b.end)
	}
}

func (c *compiler) loopEnd(toks []tok, word string) {
	head := toks[0]
	b := c.top()
	if b == nil || b.kind != bLoop {
		c.fail(head, "sb_without_loop", strings.ToUpper(word))
		return
	}
	c.popBlock()
	if (word == "wend") != b.wend {
		c.fail(head, "sb_loop_mismatch")
	}
	before := len(c.items)
	if len(toks) > 1 {
		c.loopCond(toks[1:], b.top, head, false)
	} else {
		c.emit([]tok{mk(kKw, "goto", head), c.ref(b.top, head)}, head, true)
	}
	kw := "DO"
	if b.wend {
		kw = "WHILE"
	}
	c.noteBack(before, b.top, kw, head)
	c.place(b.end)
}

// fallsOut reports whether the branch so far ends with a GOTO / RETURN /
// END … that always runs (not under an IF, no label in between), so a jump
// past the rest of the block is not needed.
func (c *compiler) fallsOut() bool {
	return len(c.pending) == 0 && c.endsInJump()
}

// jumpOver emits the GOTO that jumps over the body of a SUB, PROC or
// FUNCTION to its end label. No line is emitted when nothing can fall into
// the body: the code before ends with a GOTO, RETURN, END... and the labels
// waiting here (the end of the previous routine, say) become other names of
// the end label, so they jump straight to it and no GOTO to a GOTO is left.
func (c *compiler) jumpOver(end string, head tok) {
	// STOP is for CONT, which continues after it: the line stays. A label
	// that RESTORE points to stays on the line too: RESTORE reads the line
	// itself, so an alias would move it past the routine.
	stay := c.endsInStop()
	for _, l := range c.pending {
		stay = stay || c.restoreTo[l]
	}
	if len(c.pending) == 0 {
		if stay || !c.endsInJump() {
			c.emit([]tok{mk(kKw, "goto", head), c.ref(end, head)}, head, true)
		}
		return
	}
	if stay || !c.endsInJump() {
		c.emit([]tok{mk(kKw, "goto", head), c.ref(end, head)}, head, true)
		return
	}
	if c.alias == nil {
		c.alias = map[string]string{}
	}
	for _, l := range c.pending {
		c.alias[l] = end
	}
	c.pending = nil
}

// resolve follows the aliases of a label to the label it stands for.
func (c *compiler) resolve(label string) string {
	for n := 0; n < 1000; n++ {
		next, ok := c.alias[label]
		if !ok {
			break
		}
		label = next
	}
	return label
}

// endsInStop reports whether the last emitted statement is STOP.
func (c *compiler) endsInStop() bool {
	if len(c.items) == 0 {
		return false
	}
	toks := c.items[len(c.items)-1].toks
	last := -1
	for i, t := range toks {
		if isKw(t, "if") {
			return false
		}
		if t.kind == kColon {
			last = i
		}
	}
	return last+1 < len(toks) && isKw(toks[last+1], "stop")
}

// endsInJump reports whether the last emitted statement is one that never
// continues to the next line.
func (c *compiler) endsInJump() bool {
	if len(c.items) == 0 {
		return false
	}
	toks := c.items[len(c.items)-1].toks
	last := -1
	for i, t := range toks {
		if isKw(t, "if") {
			return false
		}
		if t.kind == kColon {
			last = i
		}
	}
	if last+1 >= len(toks) {
		return false
	}
	f := toks[last+1]
	if f.kind != kKw {
		return false
	}
	switch f.text {
	case "goto", "return", "end", "run", "stop":
		return true
	}
	return false
}

// condJump emits IF (cond)=0 THEN label (negate) or IF cond THEN label.
func (c *compiler) condJump(cond []tok, label string, at tok, negate bool) {
	if len(cond) == 0 {
		c.fail(at, "sb_no_condition")
		return
	}
	if c.hasCalls(cond) {
		c.hoistRoot(cond)
		cond = c.hoist(cond)
	}
	body := c.expression(cond)
	toks := []tok{mk(kKw, "if", at)}
	if negate {
		toks = append(toks, negated(body, at)...)
	} else {
		toks = append(toks, body...)
	}
	toks = append(toks, mk(kKw, "then", at), c.ref(label, at))
	c.emit(toks, at, true)
}

var negRel = map[string]string{"<": ">=", ">": "<=", "=": "<>", "<>": "=", "><": "=", "<=": ">", "=<": ">", ">=": "<", "=>": "<"}

// negated returns tokens for "cond is false", ready after IF. A single
// relational comparison at the top level is flipped; an expression with no
// comparison, AND, OR or NOT at the top level is compared with 0 without
// parentheses (arithmetic binds tighter than =). Everything else keeps
// (cond)=0: AND, OR and NOT are bitwise on -1/0 in BASIC V2.
func negated(body []tok, at tok) []tok {
	depth, rel := 0, -1
	simple := len(body) > 0
	for i, t := range body {
		switch {
		case isOp(t, "("):
			depth++
		case isOp(t, ")"):
			depth--
		case depth == 0 && t.kind == kKw && (t.text == "and" || t.text == "or" || t.text == "not"):
			simple = false
		case depth == 0 && t.kind == kOp && negRel[t.text] != "":
			if rel >= 0 {
				simple = false
			}
			rel = i
		}
	}
	if simple && rel > 0 && rel < len(body)-1 {
		out := append([]tok{}, body...)
		out[rel] = mk(kOp, negRel[body[rel].text], body[rel])
		return out
	}
	if simple && rel < 0 {
		return append(append([]tok{}, body...), mk(kOp, "=", at), mk(kNum, "0", at))
	}
	out := []tok{mk(kOp, "(", at)}
	out = append(out, body...)
	return append(out, mk(kOp, ")", at), mk(kOp, "=", at), mk(kNum, "0", at))
}

func (c *compiler) loopCond(cond []tok, label string, at tok, atTop bool) {
	k := ""
	if cond[0].kind == kWord {
		k = cond[0].text
	}
	if k != "while" && k != "until" {
		c.fail(cond[0], "sb_cond_syntax")
		return
	}
	// at the top: leave when WHILE is false / UNTIL is true; at the bottom:
	// loop back when WHILE is true / UNTIL is false
	c.condJump(cond[1:], label, cond[0], (k == "while") == atTop)
}

// expression puts constants in.
func (c *compiler) expression(toks []tok) []tok {
	out := make([]tok, 0, len(toks))
	for _, t := range toks {
		if t.kind == kName {
			if v, ok := c.consts[t.text]; ok {
				k := kNum
				if v[0] == '"' {
					k = kStr
				}
				out = append(out, mk(k, v, t))
				continue
			}
			if d := c.subs[t.text]; d != nil && d.kind == dProc {
				c.problem(t, Error, CodeSub, "sb_proc_value", t.text)
			} else if _, ok := c.labelTok[t.text]; ok {
				c.fail(t, "sb_label_value", t.text)
			}
		}
		out = append(out, t)
	}
	return foldRuns(out)
}

var terminal = map[string]bool{"goto": true, "return": true, "end": true, "run": true, "stop": true, "rem": true, "go": true}

// statements compiles a line of plain BASIC statements.
func (c *compiler) statements(toks []tok) {
	var out []tok
	n := len(toks)
	i := 0
	stmtStart := true
	lastHead := ""
	hasIf := false
	for i < n {
		t := toks[i]
		if t.kind == kColon {
			out = append(out, t)
			stmtStart = true
			i++
			continue
		}
		startBefore := stmtStart
		if stmtStart {
			lastHead = ""
			if t.kind == kKw {
				lastHead = t.text
			}
			if c.opts.StripRem && isKw(t, "rem") {
				for len(out) > 0 && out[len(out)-1].kind == kColon {
					out = out[:len(out)-1]
				}
				break
			}
		}
		stmtStart = isKw(t, "then")
		if isKw(t, "if") {
			hasIf = true
		}
		switch {
		case t.kind == kKw && (t.text == "goto" || t.text == "gosub" || t.text == "run" ||
			t.text == "go" && i+1 < n && isKw(toks[i+1], "to")):
			out = append(out, t)
			i++
			if t.text == "go" {
				out = append(out, toks[i])
				i++
			}
			i = c.targets(toks, i, &out, t.text != "run", t.text == "run")
		case isKw(t, "then"):
			out = append(out, t)
			i++
			if i < n && toks[i].kind == kNum {
				c.fail(toks[i], "sb_no_numbers")
			} else if i < n && toks[i].kind == kName && c.isLabel(toks[i].text) && (i+1 >= n || !isOp(toks[i+1], "=") && !isOp(toks[i+1], "(")) {
				out = append(out, c.userRef(toks[i].text, toks[i]))
				i++
				stmtStart = false
			}
		case isKw(t, "restore") && i+1 < n && (toks[i+1].kind == kName || toks[i+1].kind == kNum):
			a := toks[i+1]
			i += 2
			switch {
			case a.kind == kNum:
				c.fail(a, "sb_no_numbers_r")
			case !c.isLabel(a.text):
				c.problem(a, Error, CodeLabel, "sb_no_label", a.text)
			default:
				c.refs = append(c.refs, Ref{Label: a.text, Pos: Pos{File: c.files[a.file], Line: a.line + 1, Col: a.col + 1}, EndCol: a.end + 1})
				out = append(out,
					mk(kKw, "poke", t), mk(kNum, "65", t), mk(kOp, ",", t), c.addr(a.text, a, false), mk(kColon, ":", t),
					mk(kKw, "poke", t), mk(kNum, "66", t), mk(kOp, ",", t), c.addr(a.text, a, true))
			}
		case isWord(t, "exit") && startBefore:
			repl, next, last := c.exitStmt(toks, i)
			out = append(out, repl...)
			if last != "" {
				lastHead = last
			}
			i = next
		case isWord(t, "call") && startBefore:
			repl, next := c.callStmt(toks, i)
			out = append(out, repl...)
			i = next
		case isKw(t, "return") && startBefore && c.scope != nil && c.scope.kind != dSub:
			j := i + 1
			for j < n && toks[j].kind != kColon {
				j++
			}
			switch {
			case c.scope.kind == dFunc && j == i+1:
				c.fail(t, "sb_func_return")
			case c.scope.kind == dProc && j > i+1:
				c.fail(toks[i+1], "sb_proc_return")
			case c.scope.kind == dFunc:
				out = append(out, mk(kName, resultName(c.scope), t), mk(kOp, "=", t))
				out = append(out, toks[i+1:j]...)
				out = append(out, mk(kColon, ":", t))
			}
			out = append(out, t)
			lastHead = "return"
			i = j
		default:
			if t.kind == kWord {
				c.fail(t, "sb_inside_stmt", strings.ToUpper(t.text))
			}
			out = append(out, t)
			i++
		}
	}
	out = c.expression(out)
	if len(out) == 0 {
		return
	}
	ends := hasIf || terminal[lastHead] || hasKw(out, "rem")
	c.emit(out, toks[0], ends)
}

func (c *compiler) isLabel(name string) bool {
	_, ok := c.labelTok[name]
	return ok
}

// targets reads label operands of GOTO, GOSUB, RUN and ON … GOTO.
func (c *compiler) targets(toks []tok, i int, out *[]tok, many, optional bool) int {
	n := len(toks)
	for {
		if i >= n || toks[i].kind != kName && toks[i].kind != kNum {
			if !optional {
				at := toks[n-1]
				if i < n {
					at = toks[i]
				}
				c.problem(at, Error, CodeLabel, "sb_label_missing")
			}
			return i
		}
		t := toks[i]
		switch {
		case t.kind == kNum:
			c.fail(t, "sb_no_numbers")
			*out = append(*out, t)
		case !c.isLabel(t.text):
			c.problem(t, Error, CodeLabel, "sb_no_label", t.text)
			t.kind = kRaw // not a variable: no mapping, no warnings
			*out = append(*out, t)
		default:
			*out = append(*out, c.userRef(t.text, t))
		}
		i++
		if many && i < n && isOp(toks[i], ",") {
			*out = append(*out, toks[i])
			i++
			continue
		}
		return i
	}
}

// exitStmt compiles EXIT [DO|WHILE|FOR|SUB] at toks[i]. It returns the
// replacement tokens, the next index and the head keyword of the result.
func (c *compiler) exitStmt(toks []tok, i int) ([]tok, int, string) {
	t := toks[i]
	next := i + 1
	what := ""
	if next < len(toks) && (toks[next].kind == kWord || toks[next].kind == kKw) {
		switch toks[next].text {
		case "do", "while", "for", "sub", "repeat", "proc", "function":
			what = toks[next].text
			next++
		}
	}
	var found *block
	for k := len(c.blocks) - 1; k >= 0; k-- {
		b := c.blocks[k]
		if what == "sub" && b.kind == bSub ||
			(what == "do" || what == "while") && b.kind == bLoop ||
			what == "for" && b.kind == bFor ||
			what == "repeat" && b.kind == bRepeat ||
			(what == "proc" || what == "function") && b.kind == bProc && b.head.text == what ||
			what == "" && (b.kind == bLoop || b.kind == bFor || b.kind == bRepeat) {
			found = b
			break
		}
	}
	if found == nil {
		c.problem(t, Error, CodeBlock, "sb_exit_outside")
		return nil, next, ""
	}
	switch what {
	case "sub", "proc":
		return []tok{mk(kKw, "return", t)}, next, "return"
	case "function":
		if found.def == nil {
			return []tok{mk(kKw, "return", t)}, next, "return"
		}
		return []tok{mk(kName, resultName(found.def), t), mk(kOp, "=", t), zeroOf(found.def.name.text, t),
			mk(kColon, ":", t), mk(kKw, "return", t)}, next, "return"
	}
	return []tok{mk(kKw, "goto", t), c.ref(found.end, t)}, next, "goto"
}

// callStmt compiles CALL name(args): assignments to the parameters and a
// GOSUB.
func (c *compiler) callStmt(toks []tok, i int) ([]tok, int) {
	head := toks[i]
	i++
	if i >= len(toks) || toks[i].kind != kName {
		c.problem(head, Error, CodeSub, "sb_call_syntax")
		return nil, i
	}
	name := toks[i]
	i++
	var args [][]tok
	if i < len(toks) && isOp(toks[i], "(") {
		depth := 0
		start := i + 1
		k := i
		for ; k < len(toks); k++ {
			switch {
			case isOp(toks[k], "("):
				depth++
			case isOp(toks[k], ")"):
				depth--
			case isOp(toks[k], ",") && depth == 1:
				args = append(args, toks[start:k])
				start = k + 1
			}
			if depth == 0 {
				break
			}
		}
		if k >= len(toks) {
			c.problem(name, Error, CodeSub, "sb_args_close")
			return nil, len(toks)
		}
		if start < k || len(args) > 0 {
			args = append(args, toks[start:k])
		}
		i = k + 1
	}
	def, ok := c.subs[name.text]
	if !ok {
		c.problem(name, Error, CodeLabel, "sb_no_sub", name.text)
		return nil, i
	}
	if len(args) != len(def.params) {
		c.problem(name, Error, CodeSub, "sb_arg_count", name.text, itoa(len(def.params)), itoa(len(args)))
		return nil, i
	}
	for _, a := range args {
		if len(a) == 0 {
			c.problem(name, Error, CodeSub, "sb_arg_missing")
			return nil, i
		}
	}
	// An argument that uses a parameter assigned before it would see the new
	// value, so such calls go through temporaries.
	hazard := false
	for k := 1; k < len(args) && !hazard; k++ {
		for _, t := range args[k] {
			for j := 0; j < k; j++ {
				if t.kind == kName && t.text == def.params[j].text {
					hazard = true
				}
			}
		}
	}
	var out []tok
	sep := func() {
		out = append(out, mk(kColon, ":", head))
	}
	temps := make([]tok, len(args))
	if hazard {
		for k, a := range args {
			c.tempN++
			suffix := ""
			if p := def.params[k].text; stem(p) != p {
				suffix = p[len(p)-1:]
			}
			temps[k] = mk(kName, "call.t"+itoa(c.tempN)+suffix, head)
			out = append(out, temps[k], mk(kOp, "=", head))
			out = append(out, c.expression(a)...)
			sep()
		}
	}
	for k, a := range args {
		p := def.params[k]
		out = append(out, mk(kName, p.text, head), mk(kOp, "=", head))
		if hazard {
			out = append(out, temps[k])
		} else {
			out = append(out, c.expression(a)...)
		}
		sep()
	}
	out = append(out, mk(kKw, "gosub", head), c.userRef(name.text, name))
	return out, i
}

// noNameKw are keywords that are also variables the C64 knows.
var noNameKw = map[string]bool{"ti": true, "ti$": true, "st": true}

// nameStarters are statements followed by a variable name.
var nameStarters = map[string]bool{"for": true, "next": true, "dim": true, "read": true, "get": true, "input": true}

// keywordNames reports the places where a keyword stands where a variable
// name must be: log$, step = 1, for to = 1 to 3. The names are the long
// names of structured BASIC, so only a name that is a whole keyword fails.
func (c *compiler) keywordNames(toks []tok) {
	for i, t := range toks {
		if t.kind != kKw || noNameKw[t.text] {
			continue
		}
		bad := false
		var next, prev tok
		last := i+1 >= len(toks)
		if !last {
			next = toks[i+1]
		}
		if i > 0 {
			prev = toks[i-1]
		}
		switch {
		case !last && next.kind == kErr && (next.text == "$" || next.text == "%") && next.col == t.end && next.line == t.line:
			toks[i+1].text = "" // one message, at the name
			bad = true
		case c.dw != nil:
		case !last && isOp(next, "=") && (i == 0 || prev.kind == kColon):
			bad = true
		case i > 0 && prev.kind == kKw && nameStarters[prev.text] && (last || next.kind == kColon || isOp(next, "=") || isOp(next, "(") || isOp(next, ",")):
			bad = true
		}
		if bad {
			c.problem(t, Error, CodeName, "sb_keyword_name", strings.ToUpper(t.text))
		}
	}
}

// forBounds tells, as information, about every FOR whose end value is not a
// constant: in BASIC V2 the body of a FOR runs once even when the end value
// is below the start, so a bound that can be 0 needs a test before the loop.
func (c *compiler) forBounds(toks []tok) {
	if len(c.following) > 0 && isKw(c.following[0], "next") && isKw(toks[0], "for") {
		return // an empty body: a delay loop, which a zero count only shortens
	}
	for i, t := range toks {
		if !isKw(t, "for") {
			continue
		}
		to := -1
		for j := i + 1; j < len(toks) && toks[j].kind != kColon; j++ {
			if isKw(toks[j], "to") {
				to = j
				break
			}
		}
		if to < 0 {
			continue
		}
		end := to + 1
		for end < len(toks) && toks[end].kind != kColon && !isKw(toks[end], "step") {
			end++
		}
		if end == to+1 {
			continue
		}
		if v, ok := c.foldValueOf(toks[to+1 : end]); ok && !v.str {
			continue
		}
		c.problem(toks[to+1], Info, CodeFor, "sb_for_once")
	}
}

// varConst is a `var const NAME = value`: a variable set once at the start.
type varConst struct {
	name tok
	val  tok
}

// isVarConst reports whether a line is a `var const` declaration.
func isVarConst(toks []tok) bool {
	return len(toks) >= 2 && isWord(toks[0], "var") && isWord(toks[1], "const")
}

// collectVarConst reads `var const NAME = value`. The value is a constant
// expression as for const; the name stays a variable, so every use reads
// the variable instead of parsing the number in the listing again.
func (c *compiler) collectVarConst(toks []tok) {
	if len(toks) < 5 || toks[2].kind != kName || !isOp(toks[3], "=") {
		c.problem(toks[0], Error, CodeConst, "sb_const_syntax")
		return
	}
	name := toks[2]
	if _, dup := c.consts[name.text]; dup {
		c.problem(name, Error, CodeName, "sb_const_again", name.text)
		return
	}
	for _, v := range c.varConsts {
		if v.name.text == name.text {
			c.problem(name, Error, CodeName, "sb_const_again", name.text)
			return
		}
	}
	val := toks[4:]
	var out tok
	switch {
	case len(val) == 1 && (val[0].kind == kNum || val[0].kind == kStr):
		out = mk(val[0].kind, val[0].text, name)
	case len(val) == 2 && isOp(val[0], "-") && val[1].kind == kNum:
		out = mk(kNum, "-"+val[1].text, name)
	default:
		v, bad, why := c.foldConst(val)
		if bad != nil {
			key := "sb_const_expr"
			if why != "" {
				key += "_" + why
			}
			c.problem(*bad, Error, CodeConst, key, name.text)
			return
		}
		if v.str {
			out = mk(kStr, `"`+v.s+`"`, name)
		} else {
			out = mk(kNum, strconv.FormatFloat(v.n, 'f', -1, 64), name)
		}
	}
	if (out.kind == kStr) != strings.HasSuffix(name.text, "$") {
		c.problem(name, Error, CodeConst, "sb_varconst_type", name.text)
		return
	}
	c.varConsts = append(c.varConsts, varConst{name: name, val: out})
}

// emitVarConsts writes the assignments of the var const declarations at the
// start of the program, in the order they were declared.
func (c *compiler) emitVarConsts() {
	for _, v := range c.varConsts {
		c.emit([]tok{v.name, mk(kOp, "=", v.name), v.val}, v.name, false)
	}
}
