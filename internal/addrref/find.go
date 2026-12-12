package addrref

import (
	"math"
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/lang/basic"
)

// Ref is one reference to a memory address found at the caret.
type Ref struct {
	// Start and End are the byte offsets in the document of the whole
	// reference: the number, the name or the expression.
	Start, End int
	// Text is the source text of the reference.
	Text string
	// Known says the address is worked out; Addr is then 0-65535.
	Known bool
	Addr  int
	// Part is lo or hi when only one byte of the address is meant (<label).
	Part Part
	Via  Via
	// Name is the symbol or code name the address came from, if any.
	Name string
	// Strong says the context makes it an address: an operand of a 6502
	// instruction, a POKE argument, a cast to a pointer. A weak reference is
	// a number or name that may be one; hover shows strong ones only.
	Strong bool
	// Label says that a label of the program took part: the address is code
	// or data of the program, not a hardware cell.
	Label bool
	// Cell says the reference is the cell at the address (a deref, a mapped
	// variable), not the address as a number.
	Cell bool
	// Caution says the name came from the built-in table and the file
	// includes others, which might define it differently.
	Caution bool
	// Why and Detail say why the address is not known.
	Why    Why
	Detail string
	// Note says how a known value was found ("line:10": the assignment of a
	// BASIC variable).
	Note string
	// Candidates are the addresses of an ambiguous name.
	Candidates []int
}

// cand is a stretch of a line that may be an address.
type cand struct {
	toks   []token
	strong bool
}

// Resolve finds the references at the caret offset of the document, most
// specific last: the first is the one to show. dia is the dialect of a BASIC
// document. The result is empty when nothing at the caret can be an address.
func (d *Doc) Resolve(t Text, offset int, env Env, dia *basic.Dialect) []Ref {
	if d == nil || d.tooBig || offset < 0 || offset > t.Len() {
		return nil
	}
	lineNo, col := t.LineOf(offset)
	line := t.Line(lineNo, nil)
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	if len(line) > MaxLine {
		return nil
	}
	start := t.LineStart(lineNo)
	var cands []cand
	switch d.lang {
	case LangAsm:
		cands = d.findAsm(line, col)
	case LangBasic:
		cands = d.findBasic(line, col, dia)
	case LangSBasic:
		cands = d.findSBasic(line, col)
	case LangC, LangProg8:
		cands = d.findCLike(line, col)
	}
	var out []Ref
	tokAt := func(c cand) (token, bool) {
		for _, tk := range c.toks {
			if tk.s <= col && col <= tk.e && (tk.kind == tNum || tk.kind == tIdent) {
				return tk, true
			}
		}
		return token{}, false
	}
	add := func(r Ref) {
		for _, o := range out {
			if o.Start == r.Start && o.End == r.End && o.Part == r.Part {
				return
			}
		}
		out = append(out, r)
	}
	for _, c := range cands {
		whole := d.evalCand(c, lineNo, start, env)
		tk, ok := tokAt(c)
		if !ok || len(c.toks) == 1 {
			if keep(whole, d.lang) {
				add(whole)
			}
			continue
		}
		part := d.evalCand(cand{toks: []token{tk}, strong: c.strong}, lineNo, start, env)
		part.Part = PartNone
		// The whole expression first, then the token under the caret. A small
		// plain number inside an expression is an offset, not an address.
		if keep(whole, d.lang) {
			add(whole)
		}
		if part.Via == ViaNumber && part.Known && part.Addr < 256 {
			continue
		}
		if keep(part, d.lang) {
			add(part)
		}
	}
	return out
}

// keep drops the references that would only be noise: an unknown weak one,
// and a small plain number of a language that has numbers everywhere.
func keep(r Ref, lang string) bool {
	if !r.Strong {
		if !r.Known {
			return false
		}
		if r.Via == ViaNumber && r.Addr < 256 && lang != LangAsm {
			return false
		}
	}
	return true
}

// evalCand evaluates a stretch of a line.
func (d *Doc) evalCand(c cand, lineNo, lineStart int, env Env) Ref {
	toks := c.toks
	first, last := toks[0], toks[len(toks)-1]
	r := Ref{Start: lineStart + first.s, End: lineStart + last.e, Strong: c.strong}
	// <expr and >expr, lo(expr) and hi(expr): one byte of an address.
	body := toks
	if len(body) > 1 && d.r.asm && (body[0].isOp("<") || body[0].isOp(">")) {
		r.Part = PartLo
		if body[0].isOp(">") {
			r.Part = PartHi
		}
		body = body[1:]
	} else if len(body) > 3 && body[0].kind == tIdent && body[1].isOp("(") && body[len(body)-1].isOp(")") {
		low := strings.ToLower(body[0].text)
		switch {
		case loFuncs[low]:
			r.Part, body = PartLo, body[2:len(body)-1]
		case hiFuncs[low]:
			r.Part, body = PartHi, body[2:len(body)-1]
		}
	}
	e := &ev{lang: d.lang, r: d.r, env: &env, doc: d, guard: map[string]bool{}, useLine: lineNo, useCol: first.s}
	v := e.evalTokens(body)
	r.Name, r.Via, r.Label, r.Cell, r.Candidates = v.name, v.via, v.label, v.cell, v.cands
	if v.cell && v.ok && (d.lang == LangC || d.lang == LangProg8) {
		r.Strong = true // a deref or a mapped variable is a cell of memory
	}
	if len(toks) > 1 && (r.Via == ViaNumber || r.Via == "") {
		r.Via = ViaExpr
	}
	if r.Via == "" {
		if len(body) == 1 && body[0].kind == tNum {
			r.Via = ViaNumber
		} else {
			r.Via = ViaExpr
		}
	}
	if len(body) > 1 && r.Via != ViaExpr && r.Via != ViaField {
		r.Via = ViaExpr
	}
	if v.via == ViaCodeName && d.includes {
		r.Caution = true
	}
	if !v.ok {
		r.Why, r.Detail = v.why, v.detail
		if r.Why == "" {
			r.Why = WhySyntax
		}
		return r
	}
	if strings.HasPrefix(v.detail, "line:") {
		r.Note = v.detail
	}
	if v.v != math.Trunc(v.v) || v.v < 0 || v.v > 0xFFFF {
		r.Why, r.Detail = WhyRange, formatNum(v.v)
		return r
	}
	r.Known, r.Addr = true, int(v.v)
	return r
}

func formatNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e12 {
		return itoa(int(f))
	}
	return "?"
}

// ---- finding the stretches ----

// tokenAt returns the index of the token that covers the column (its end
// counts), or -1. A number or name wins over an operator at the same spot.
func tokenAt(toks []token, col int) int {
	inside, ending := -1, -1
	for i, t := range toks {
		if t.s <= col && col < t.e && inside < 0 {
			inside = i
		}
		if col == t.e && (t.kind == tNum || t.kind == tIdent) {
			ending = i
		}
	}
	if inside >= 0 && (toks[inside].kind == tNum || toks[inside].kind == tIdent || ending < 0) {
		return inside
	}
	if ending >= 0 {
		return ending
	}
	return inside
}

// matching returns the index of the ')' that closes the '(' at i, or -1.
func matching(toks []token, i int) int {
	depth := 0
	for j := i; j < len(toks); j++ {
		switch {
		case toks[j].isOp("("):
			depth++
		case toks[j].isOp(")"):
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// splitTop splits tokens at the commas that are not inside parentheses and
// returns the half-open index ranges.
func splitTop(toks []token) [][2]int {
	var out [][2]int
	depth, from := 0, 0
	for i, t := range toks {
		switch {
		case t.isOp("("):
			depth++
		case t.isOp(")"):
			depth--
		case t.isOp(",") && depth == 0:
			out = append(out, [2]int{from, i})
			from = i + 1
		}
	}
	return append(out, [2]int{from, len(toks)})
}

func hasPart(item []token) bool {
	if len(item) > 1 && (item[0].isOp("<") || item[0].isOp(">")) {
		return true
	}
	if len(item) > 3 && item[0].kind == tIdent && item[1].isOp("(") {
		low := strings.ToLower(item[0].text)
		return loFuncs[low] || hiFuncs[low]
	}
	return false
}

// ---- assembly ----

var wordDirectives = map[string]bool{"word": true, "addr": true, "dw": true, "rta": true, "org": true, "pc": true,
	"16": true, "le16": true, "be16": true, "pseudopc": true, "wordbe": true, "dc.w": true, "vector": true}
var byteDirectives = map[string]bool{"byte": true, "db": true, "dc.b": true, "by": true, "fcb": true, "8": true, "bytes": true}

func (d *Doc) findAsm(line []byte, col int) []cand {
	if col > commentStart(line) {
		return nil
	}
	l := parseAsmLine(d.cpu, line)
	toks := l.toks
	k := tokenAt(toks, col)
	if k < 0 {
		return nil
	}
	switch {
	case l.assign:
		if k == l.nameTok || k >= l.rhs && l.rhs < len(toks) {
			if l.rhs < len(toks) {
				return []cand{{toks: toks[l.rhs:]}}
			}
		}
		return nil
	case k == l.label:
		return []cand{{toks: toks[k : k+1]}}
	case l.origin:
		if k > l.op+1 {
			return []cand{{toks: toks[l.op+2:], strong: true}}
		}
		return nil
	case l.instr:
		return operandCand(toks, l.op+1, k)
	case l.op >= 0:
		if k <= l.op {
			return nil
		}
		low := strings.ToLower(strings.TrimLeft(toks[l.op].text, ".!"))
		for _, r := range splitTop(toks[l.op+1:]) {
			s, e := l.op+1+r[0], l.op+1+r[1]
			if k < s || k >= e || s >= e {
				continue
			}
			item := toks[s:e]
			switch {
			case wordDirectives[low]:
				return []cand{{toks: item, strong: true}}
			case byteDirectives[low] && hasPart(item):
				return []cand{{toks: item, strong: true}}
			}
			return nil
		}
	}
	return nil
}

// operandCand finds the address expression of an instruction operand: the
// parts that are not the address (#, the parentheses of an indirect operand,
// the index register) are left out.
func operandCand(toks []token, from, k int) []cand {
	i := from
	if i >= len(toks) {
		return nil
	}
	imm := false
	if toks[i].isOp("#") {
		imm = true
		i++
	}
	lo, hi := i, len(toks)
	if lo < hi && toks[lo].isOp("(") {
		if j := matching(toks, lo); j > 0 && (j == hi-1 || toks[j+1].isOp(",")) {
			lo, hi = lo+1, j
		}
	}
	cut := hi
	depth := 0
	for x := lo; x < hi; x++ {
		switch {
		case toks[x].isOp("("):
			depth++
		case toks[x].isOp(")"):
			depth--
		case toks[x].isOp(",") && depth == 0:
			cut = x
		}
		if cut != hi {
			break
		}
	}
	if lo >= cut || k < lo || k >= cut {
		return nil
	}
	item := toks[lo:cut]
	if imm && !hasPart(item) {
		return nil
	}
	return []cand{{toks: item, strong: true}}
}

// ---- C and Prog8 ----

var addrFuncs = map[string]bool{"poke": true, "peek": true, "pokew": true, "peekw": true, "sys": true, "pokel": true,
	"peekl": true, "memset": true, "memcpy": true, "wait": true}

var stopWords = map[string]bool{"return": true, "if": true, "while": true, "for": true, "else": true, "case": true,
	"do": true, "switch": true, "goto": true, "sizeof": true, "in": true, "and": true, "or": true, "not": true,
	"when": true, "repeat": true, "until": true, "step": true, "to": true, "downto": true, "const": false}

func (d *Doc) findCLike(line []byte, col int) []cand {
	end := len(line)
	if d.lang == LangC {
		end = cCommentStart(line)
	} else {
		end = prog8CommentStart(line)
	}
	if col > end {
		return nil
	}
	toks := lex(line, 0, end, d.r)
	k := tokenAt(toks, col)
	if k < 0 || toks[k].kind != tNum && toks[k].kind != tIdent {
		return nil
	}
	if toks[k].kind == tIdent && (stopWords[toks[k].text] || toks[k].text == "const") {
		return nil
	}
	// The first argument of poke(, peek(, POKE( ...
	for i := k - 1; i >= 0; i-- {
		if toks[i].isOp("(") && i > 0 && toks[i-1].kind == tIdent && addrFuncs[strings.ToLower(toks[i-1].text)] {
			if j := matching(toks, i); j < 0 || j >= k {
				a := toks[i+1:]
				if j > 0 {
					a = toks[i+1 : j]
				}
				if r := splitTop(a); len(r) > 0 && k >= i+1+r[0][0] && k < i+1+r[0][1] && r[0][1] > r[0][0] {
					return []cand{{toks: a[r[0][0]:r[0][1]], strong: true}}
				}
			}
			break
		}
		if toks[i].isOp(";") || toks[i].isOp("{") || toks[i].isOp("}") {
			break
		}
	}
	lo, hi := expandRun(toks, k)
	lo, hi = extendCast(toks, lo, hi)
	run := toks[lo:hi]
	if len(run) == 0 {
		return nil
	}
	strong := false
	switch d.lang {
	case LangC:
		strong = hasPointerCast(run) || toks[k].kind == tIdent && strings.Contains(toks[k].text, ".")
	case LangProg8:
		strong = len(toks) > 0 && toks[0].isOp("&") && k > 0 && toks[k].kind == tNum ||
			toks[k].kind == tIdent && strings.HasPrefix(toks[k].text, "c64.") ||
			k >= 2 && toks[k-1].isOp("(") && toks[k-2].isOp("@")
	}
	return []cand{{toks: run, strong: strong}}
}

// extendCast widens a run that sits in parentheses after a pointer cast,
// (char *)(BASE+32), to include the cast and the leading star of a deref.
func extendCast(toks []token, lo, hi int) (int, int) {
	if lo < 2 || hi >= len(toks) || !toks[lo-1].isOp("(") || !toks[hi].isOp(")") || !toks[lo-2].isOp(")") {
		return lo, hi
	}
	i, stars := lo-3, false
	for i >= 0 && (toks[i].kind == tIdent || toks[i].isOp("*")) {
		stars = stars || toks[i].isOp("*")
		i--
	}
	if i < 0 || !toks[i].isOp("(") || !stars {
		return lo, hi
	}
	lo = i
	if lo > 0 && toks[lo-1].isOp("*") {
		lo--
	}
	return lo, hi + 1
}

// prog8CommentStart is the offset of the ; comment of a Prog8 line.
func prog8CommentStart(line []byte) int {
	var quote byte
	for i, c := range line {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ';':
			return i
		}
	}
	return len(line)
}

func hasPointerCast(run []token) bool {
	for i := 0; i < len(run); i++ {
		if !run[i].isOp("(") {
			continue
		}
		stars := false
		for j := i + 1; j < len(run); j++ {
			if run[j].isOp("*") {
				stars = true
				continue
			}
			if run[j].kind == tIdent {
				continue
			}
			if run[j].isOp(")") && stars && j+1 < len(run) {
				return true
			}
			break
		}
	}
	return false
}

func allowedInRun(t token) bool {
	switch t.kind {
	case tNum:
		return true
	case tIdent:
		return !stopWords[t.text]
	case tOp:
		switch t.text {
		case "+", "-", "*", "/", "%", "<<", ">>", "|", "&", "^", "~", "(", ")":
			return true
		}
	}
	return false
}

// expandRun grows from the token at k to the largest run of an arithmetic
// expression with balanced parentheses; the half-open range is returned.
func expandRun(toks []token, k int) (lo, hi int) {
	lo, hi = k, k+1
	depth := 0
	for lo > 0 {
		t := toks[lo-1]
		if !allowedInRun(t) {
			break
		}
		if t.isOp(")") {
			depth++
		}
		if t.isOp("(") {
			if depth == 0 {
				break
			}
			depth--
		}
		lo--
	}
	// Unmatched ')' at the left end cannot be part of the run.
	depth = 0
	for hi < len(toks) {
		t := toks[hi]
		if !allowedInRun(t) {
			break
		}
		if t.isOp("(") {
			depth++
		}
		if t.isOp(")") {
			if depth == 0 {
				break
			}
			depth--
		}
		hi++
	}
	// Trim operators at the ends that cannot start or end an operand.
	for lo < k && toks[lo].kind == tOp && !(toks[lo].text == "(" || toks[lo].text == "-" || toks[lo].text == "+" || toks[lo].text == "~" || toks[lo].text == "*") {
		lo++
	}
	for hi > k+1 && toks[hi-1].kind == tOp && toks[hi-1].text != ")" {
		hi--
	}
	return lo, hi
}

// ---- BASIC ----

var memKeywords = map[string]bool{"POKE": true, "PEEK": true, "SYS": true, "WAIT": true}

// findBasic finds the address arguments of PEEK, POKE, SYS and WAIT, and a
// number or variable elsewhere as a weak reference.
func (d *Doc) findBasic(line []byte, col int, dia *basic.Dialect) []cand {
	toks, _ := basicTokens(line, dia)
	return d.findBasicTokens(toks, col)
}

func (d *Doc) findSBasic(line []byte, col int) []cand {
	end := sbCommentStart(line)
	if col > end {
		return nil
	}
	toks := markSBasic(lex(line, 0, end, rulesFor(LangSBasic)))
	return d.findBasicTokens(toks, col)
}

func isMemWord(t token) bool {
	return (t.kw || t.kind == tIdent) && t.kind == tIdent && memKeywords[strings.ToUpper(t.text)] &&
		(t.kw || strings.EqualFold(t.text, "poke") || strings.EqualFold(t.text, "sys") || strings.EqualFold(t.text, "wait") || strings.EqualFold(t.text, "peek"))
}

func (d *Doc) findBasicTokens(toks []token, col int) []cand {
	k := tokenAt(toks, col)
	if k < 0 || toks[k].kind != tNum && toks[k].kind != tIdent {
		return nil
	}
	if toks[k].kw {
		return nil
	}
	// The innermost memory statement or function whose address argument holds
	// the token.
	var best []token
	bestLen := 1 << 30
	blocked := false
	for i, t := range toks {
		if !isMemWord(t) {
			continue
		}
		word := strings.ToUpper(t.text)
		var a0, a1 int // the argument is toks[a0:a1]
		switch word {
		case "PEEK":
			if i+1 >= len(toks) || !toks[i+1].isOp("(") {
				continue
			}
			j := matching(toks, i+1)
			if j < 0 {
				j = len(toks)
			}
			a0, a1 = i+2, j
		case "SYS":
			a0, a1 = i+1, i+1
			for a1 < len(toks) && !toks[a1].isOp(":") {
				a1++
			}
		default: // POKE, WAIT: up to the first comma
			a0, a1 = i+1, i+1
			depth := 0
			for a1 < len(toks) {
				x := toks[a1]
				if x.isOp("(") {
					depth++
				}
				if x.isOp(")") {
					depth--
				}
				if depth == 0 && (x.isOp(",") || x.isOp(":")) {
					break
				}
				a1++
			}
			// The rest of the statement (the value of POKE) is not an address.
			end := a1
			for end < len(toks) && !toks[end].isOp(":") {
				end++
			}
			if k >= a1 && k < end {
				blocked = true
			}
		}
		if k >= a0 && k < a1 && a1 > a0 && a1-a0 < bestLen {
			best, bestLen = toks[a0:a1], a1-a0
		}
	}
	if best != nil {
		return []cand{{toks: best, strong: true}}
	}
	if blocked {
		return nil
	}
	return []cand{{toks: toks[k : k+1]}}
}

// Mnemonic reports whether a word is a 6502 instruction. It is used by the
// window to tell an operand from an opcode.
func Mnemonic(word string) bool {
	_, ok := asm.Lookup(strings.ToUpper(word))
	return ok
}
