package sbasic

import (
	"pagezero/internal/lang/basic"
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
}

type blockKind uint8

const (
	bIf blockKind = iota
	bLoop
	bFor
	bSub
)

type block struct {
	kind      blockKind
	head      tok
	next, end string // labels: where a false IF goes, where the block ends
	top       string // loop start
	hasElse   bool
	wend      bool // started with WHILE
	loopVar   *tok // FOR
}

type subDef struct {
	name   tok
	params []tok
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

	lines    [][]tok // parallel to units; nil for asm
	items    []item
	pending  []string
	counter  int
	used     map[string]bool // generated and restore labels something jumps to
	blocks   []*block
	labelTok map[string]tok
	consts   map[string]string
	subs     map[string]*subDef
	refs     []Ref
	names    map[string]string
	asmNext  int
	usesAddr bool
	tempN    int

	res Result
}

func (c *compiler) diag(file, line, col, end int, sev Severity, code, msg string) {
	name := ""
	if file >= 0 && file < len(c.files) {
		name = c.files[file]
	}
	c.diags = append(c.diags, Diagnostic{
		Pos: Pos{File: name, Line: line + 1, Col: col + 1}, EndCol: end + 1,
		Severity: sev, Code: code, Message: msg,
	})
}

func (c *compiler) problem(t tok, sev Severity, code, msg string) {
	end := t.end
	if end <= t.col {
		end = t.col + 1
	}
	c.diag(t.file, t.line, t.col, end, sev, code, msg)
}

func (c *compiler) fail(t tok, msg string) { c.problem(t, Error, CodeSyntax, msg) }

func mk(k kind, text string, at tok) tok {
	return tok{kind: k, text: text, file: at.file, line: at.line, col: at.col, end: at.end}
}

func (c *compiler) newLabel() string {
	c.counter++
	return "\x00" + itoa(c.counter)
}

func (c *compiler) place(label string) { c.pending = append(c.pending, label) }

func (c *compiler) emit(toks []tok, at tok, ends bool) {
	c.items = append(c.items, item{toks: toks, file: at.file, line: at.line, labels: c.pending, endsLine: ends})
	c.pending = nil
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
		if u.asm != nil {
			continue
		}
		var toks []tok
		data := false
		for _, p := range u.parts {
			start := len(toks)
			toks, data = scanLine(toks, p.text, p.file, p.line, data, c.dw)
			for _, t := range toks[start:] {
				if t.kind == kErr {
					c.problem(t, Error, CodeSyntax, "'"+t.text+"' cannot be used here")
				}
				if t.kind == kNum && (p.text[t.col] == '$' || p.text[t.col] == '%') {
					if v, _ := strconv.Atoi(t.text); v > 0xFFFF {
						c.problem(t, Error, CodeNumberRange, p.text[t.col:t.end]+" is over 65535")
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
		c.lines[ui] = out
	}
}

// collect finds labels, constants and subs.
func (c *compiler) collect() {
	for _, toks := range c.lines {
		if len(toks) >= 2 && toks[0].kind == kName && toks[1].kind == kColon {
			name := toks[0].text
			if name[len(name)-1] == '$' || name[len(name)-1] == '%' {
				c.fail(toks[0], "a label cannot end with "+name[len(name)-1:])
			} else {
				c.defineLabel(toks[0])
			}
			toks = toks[2:]
		}
		if len(toks) == 0 {
			continue
		}
		switch {
		case isWord(toks[0], "const"):
			c.collectConst(toks)
		case isWord(toks[0], "sub"):
			c.collectSub(toks)
		}
	}
	for name, v := range c.consts {
		_ = v
		if lt, ok := c.labelTok[name]; ok {
			c.problem(lt, Error, CodeName, name+" is a const and a label")
		}
	}
}

func (c *compiler) defineLabel(t tok) bool {
	if first, ok := c.labelTok[t.text]; ok {
		c.problem(t, Error, CodeDupLabel, "label "+t.text+" again (first on line "+itoa(first.line+1)+")")
		return false
	}
	c.labelTok[t.text] = t
	return true
}

func (c *compiler) collectConst(toks []tok) {
	ok := len(toks) >= 4 && toks[1].kind == kName && isOp(toks[2], "=") &&
		(len(toks) == 4 && (toks[3].kind == kNum || toks[3].kind == kStr) ||
			len(toks) == 5 && isOp(toks[3], "-") && toks[4].kind == kNum)
	if !ok {
		c.problem(toks[0], Error, CodeConst, "const NAME = a number or a string")
		return
	}
	if _, dup := c.consts[toks[1].text]; dup {
		c.problem(toks[1], Error, CodeName, "const "+toks[1].text+" again")
		return
	}
	var sb strings.Builder
	for _, t := range toks[3:] {
		sb.WriteString(t.text)
	}
	c.consts[toks[1].text] = sb.String()
}

func (c *compiler) collectSub(toks []tok) {
	if len(toks) < 2 || toks[1].kind != kName || stem(toks[1].text) != toks[1].text {
		c.problem(toks[0], Error, CodeSub, "sub NAME(parameters)")
		return
	}
	def := &subDef{name: toks[1]}
	rest := toks[2:]
	if len(rest) > 0 {
		if !isOp(rest[0], "(") || !isOp(rest[len(rest)-1], ")") {
			c.problem(rest[0], Error, CodeSub, "sub NAME(parameters): the parameters go in parentheses")
			return
		}
		inner := rest[1 : len(rest)-1]
		for i := 0; i < len(inner); i += 2 {
			if inner[i].kind != kName || i+1 < len(inner) && !isOp(inner[i+1], ",") {
				c.problem(inner[i], Error, CodeSub, "parameters are variable names separated by commas")
				return
			}
			for _, p := range def.params {
				if p.text == inner[i].text {
					c.problem(inner[i], Error, CodeName, "parameter "+p.text+" again")
				}
			}
			def.params = append(def.params, inner[i])
		}
	}
	if !c.defineLabel(toks[1]) {
		return
	}
	c.subs[toks[1].text] = def
}

// compile runs all passes.
func (c *compiler) compile() {
	c.lexUnits()
	c.collect()
	for ui, u := range c.units {
		if u.asm != nil {
			c.asmUnit(u.asm)
		} else {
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
		}
		c.problem(b.head, Error, CodeBlock, strings.ToUpper(b.head.text)+" without its end ("+need+")")
	}
	c.checkAssigned()
	c.mapNames()
	c.number()
}

// line compiles one logical line.
func (c *compiler) line(toks []tok) {
	if len(toks) == 0 {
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
	head := toks[0]
	word := ""
	if head.kind == kWord || head.kind == kKw {
		word = head.text
	}
	switch {
	case word == "const":
		return
	case word == "sub" && head.kind == kWord:
		c.subStart(toks)
		return
	case word == "if" && head.kind == kKw && isKw(toks[len(toks)-1], "then") && len(toks) > 2:
		b := &block{kind: bIf, head: head, next: c.newLabel(), end: c.newLabel()}
		c.blocks = append(c.blocks, b)
		c.condJump(toks[1:len(toks)-1], b.next, head, true)
		return
	case head.kind == kWord && (word == "elseif" || word == "else" || word == "endif"),
		isKw(head, "end") && len(toks) == 2 && (isKw(toks[1], "if") || isKw(toks[1], "for") || isWord(toks[1], "sub")):
		c.endWord(toks, word)
		return
	case head.kind == kWord && (word == "do" || word == "while"):
		b := &block{kind: bLoop, head: head, top: c.newLabel(), end: c.newLabel(), wend: word == "while"}
		c.place(b.top)
		c.blocks = append(c.blocks, b)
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
		c.blocks = append(c.blocks, b)
		c.statements(toks)
		return
	case isKw(head, "next"):
		c.nextStmt(toks)
		return
	case head.kind == kWord && word != "exit" && word != "call":
		c.fail(head, strings.ToUpper(word)+" cannot start a statement here")
		return
	}
	c.statements(toks)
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
				c.fail(toks[0], "NEXT inside an open "+blockName(b)+" block: close it first")
			}
			break
		}
		c.blocks = c.blocks[:len(c.blocks)-1]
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

func (c *compiler) hasOpen(k blockKind) bool {
	for _, b := range c.blocks {
		if b.kind == k {
			return true
		}
	}
	return false
}

func blockName(b *block) string {
	switch b.kind {
	case bIf:
		return "IF"
	case bLoop:
		return "DO / WHILE"
	case bFor:
		return "FOR"
	}
	return "SUB"
}

func (c *compiler) subStart(toks []tok) {
	head := toks[0]
	if len(toks) < 2 || toks[1].kind != kName {
		return // reported by collect
	}
	if c.hasOpen(bSub) {
		c.fail(head, "a SUB cannot be inside another SUB")
	}
	b := &block{kind: bSub, head: head, end: c.newLabel()}
	if !c.fallsOut() {
		c.emit([]tok{mk(kKw, "goto", head), c.ref(b.end, head)}, head, true)
	}
	if _, ok := c.subs[toks[1].text]; ok {
		c.place(toks[1].text)
	}
	c.blocks = append(c.blocks, b)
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
		c.fail(head, what+" without "+map[blockKind]string{bIf: "IF … THEN", bFor: "FOR", bSub: "SUB"}[want])
		return
	}
	switch word {
	case "elseif", "else":
		if b.hasElse {
			c.fail(head, "ELSE already came in this IF")
			return
		}
		if !c.fallsOut() {
			c.emit([]tok{mk(kKw, "goto", head), c.ref(b.end, head)}, head, true)
		}
		c.place(b.next)
		cond := toks[1:]
		if word == "else" && len(cond) > 0 && isKw(cond[0], "if") {
			cond = cond[1:]
			word = "elseif"
		}
		if word == "elseif" {
			if len(cond) < 2 || !isKw(cond[len(cond)-1], "then") {
				c.fail(head, "ELSEIF condition THEN")
				return
			}
			b.next = c.newLabel()
			c.condJump(cond[:len(cond)-1], b.next, head, true)
			return
		}
		if len(toks) > 1 {
			c.fail(toks[1], "ELSE stands alone on its line")
		}
		b.hasElse = true
		b.next = ""
	case "end for":
		c.blocks = c.blocks[:len(c.blocks)-1]
		next := []tok{mk(kKw, "next", head)}
		if b.loopVar != nil {
			next = append(next, *b.loopVar)
		}
		c.emit(next, head, false)
		c.place(b.end)
	case "end sub":
		c.blocks = c.blocks[:len(c.blocks)-1]
		if !c.fallsOut() {
			c.emit([]tok{mk(kKw, "return", head)}, head, true)
		}
		c.place(b.end)
	default: // end if, endif
		c.blocks = c.blocks[:len(c.blocks)-1]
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
		c.fail(head, strings.ToUpper(word)+" without DO / WHILE")
		return
	}
	c.blocks = c.blocks[:len(c.blocks)-1]
	if (word == "wend") != b.wend {
		c.fail(head, "WHILE ends with WEND, DO with LOOP")
	}
	if len(toks) > 1 {
		c.loopCond(toks[1:], b.top, head, false)
	} else {
		c.emit([]tok{mk(kKw, "goto", head), c.ref(b.top, head)}, head, true)
	}
	c.place(b.end)
}

// fallsOut reports whether the branch so far ends with a GOTO / RETURN /
// END … that always runs (not under an IF, no label in between), so a jump
// past the rest of the block is not needed.
func (c *compiler) fallsOut() bool {
	if len(c.items) == 0 || len(c.pending) > 0 {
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
		c.fail(at, "a condition is missing")
		return
	}
	body := c.expression(cond)
	toks := []tok{mk(kKw, "if", at)}
	if negate {
		toks = append(toks, mk(kOp, "(", at))
		toks = append(toks, body...)
		toks = append(toks, mk(kOp, ")", at), mk(kOp, "=", at), mk(kNum, "0", at))
	} else {
		toks = append(toks, body...)
	}
	toks = append(toks, mk(kKw, "then", at), c.ref(label, at))
	c.emit(toks, at, true)
}

func (c *compiler) loopCond(cond []tok, label string, at tok, atTop bool) {
	k := ""
	if cond[0].kind == kWord {
		k = cond[0].text
	}
	if k != "while" && k != "until" {
		c.fail(cond[0], "WHILE or UNTIL and a condition")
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
			if _, ok := c.labelTok[t.text]; ok {
				c.fail(t, t.text+" is a label, not a value")
			}
		}
		out = append(out, t)
	}
	return out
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
				c.fail(toks[i], "no line numbers in structured BASIC: jump to a label")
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
				c.fail(a, "no line numbers in structured BASIC: restore to a label")
			case !c.isLabel(a.text):
				c.problem(a, Error, CodeLabel, "there is no label "+a.text)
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
		default:
			if t.kind == kWord {
				c.fail(t, strings.ToUpper(t.text)+" cannot be used inside a statement")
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
				c.problem(at, Error, CodeLabel, "a label is missing")
			}
			return i
		}
		t := toks[i]
		switch {
		case t.kind == kNum:
			c.fail(t, "no line numbers in structured BASIC: jump to a label")
			*out = append(*out, t)
		case !c.isLabel(t.text):
			c.problem(t, Error, CodeLabel, "there is no label "+t.text)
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
		case "do", "while", "for", "sub":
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
			what == "" && (b.kind == bLoop || b.kind == bFor) {
			found = b
			break
		}
	}
	if found == nil {
		c.problem(t, Error, CodeBlock, "EXIT outside DO … LOOP / WHILE … WEND / FOR / SUB")
		return nil, next, ""
	}
	if what == "sub" {
		return []tok{mk(kKw, "return", t)}, next, "return"
	}
	return []tok{mk(kKw, "goto", t), c.ref(found.end, t)}, next, "goto"
}

// callStmt compiles CALL name(args): assignments to the parameters and a
// GOSUB.
func (c *compiler) callStmt(toks []tok, i int) ([]tok, int) {
	head := toks[i]
	i++
	if i >= len(toks) || toks[i].kind != kName {
		c.problem(head, Error, CodeSub, "call NAME(arguments)")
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
			c.problem(name, Error, CodeSub, "the argument list has no closing parenthesis")
			return nil, len(toks)
		}
		if start < k || len(args) > 0 {
			args = append(args, toks[start:k])
		}
		i = k + 1
	}
	def, ok := c.subs[name.text]
	if !ok {
		c.problem(name, Error, CodeLabel, "there is no sub "+name.text)
		return nil, i
	}
	if len(args) != len(def.params) {
		c.problem(name, Error, CodeSub, name.text+" takes "+itoa(len(def.params))+" arguments, not "+itoa(len(args)))
		return nil, i
	}
	for _, a := range args {
		if len(a) == 0 {
			c.problem(name, Error, CodeSub, "an argument is missing")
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
