package addrref

import (
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// Scan reads a whole document for the names it defines: constants, labels,
// #defines, mapped variables and the assignments of BASIC variables. d is the
// dialect of a BASIC document (nil is BASIC V2). A document over MaxChars
// is not read.
func Scan(lang string, d *basic.Dialect, t Text) *Doc {
	return ScanFor(lang, d, nil, t)
}

// ScanFor is Scan for a document of a project for the machine m. A BASIC
// dialect that is the BASIC of another machine (3.5, 7.0) brings its own;
// for any other BASIC (V2 and its extensions) m says where the program and
// its variables are, which matters on the VIC-20. A nil m is the C64.
func ScanFor(lang string, d *basic.Dialect, m *machine.Profile, t Text) *Doc {
	cpu := m6502.NMOS6502
	if m != nil {
		cpu, _ = m6502.ParseCPU(m.CPU) // the 65C02 of an X16 project
	}
	doc := scan(lang, d, t, cpu)
	if m != nil && !d.IsMachine() {
		mm := *m
		doc.mach = &mm
	}
	return doc
}

func scan(lang string, d *basic.Dialect, t Text, cpu m6502.Variant) *Doc {
	m := d.Machine()
	doc := &Doc{lang: lang, cpu: cpu, mach: &m, r: rulesFor(lang), version: t.Version(),
		defs: map[string][]*def{}, labels: map[string]bool{}, vars: map[string]*bvar{}, numIdx: map[int]int{}}
	if t.Len() > MaxChars {
		doc.tooBig = true
		return doc
	}
	// Structured BASIC folds the case of every name; the assemblers, C and
	// Prog8 compare names exactly (ca65 may change that, see scanAsm).
	doc.fold = lang == LangSBasic
	var buf []byte
	for i := 0; i < t.Lines(); i++ {
		buf = t.Line(i, buf[:0])
		line := buf
		if n := len(line); n > 0 && line[n-1] == '\r' {
			line = line[:n-1]
		}
		if len(line) > MaxLine {
			continue
		}
		switch lang {
		case LangAsm:
			doc.scanAsm(i, line)
		case LangC:
			doc.scanC(i, line)
		case LangProg8:
			doc.scanProg8(i, line)
		case LangSBasic:
			doc.scanSBasic(i, line)
		case LangBasic:
			doc.scanBasic(i, line, d)
		}
	}
	return doc
}

// ---- assembly ----

// commentStart returns the offset where the comment of an assembly line
// starts (; or //), or len(line).
func commentStart(line []byte) int {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"':
			quote = c
		case c == '\'' && i+2 < len(line) && line[i+2] == '\'':
			i += 2
		case c == ';':
			return i
		case c == '/' && i+1 < len(line) && line[i+1] == '/':
			return i
		}
	}
	return len(line)
}

// asmLine is the structure of one assembly line.
type asmLine struct {
	toks   []token
	label  int // index of the label token, or -1
	op     int // index of the mnemonic or directive token, or -1
	instr  bool
	origin bool // "* = address"
	// assign: "name = value", "name .equ value", ".const name = value" ...
	assign  bool
	nameTok int // the defined name
	rhs     int // first token of the value
}

var defDirectives = map[string]bool{
	".const": true, ".label": true, ".var": true, ".define": true, ".equ": true, ".set": true, ".eq": true,
	"!set": true, "!addr": true, "define": true, ".def": true,
}

var equWords = map[string]bool{"equ": true, ".equ": true, ".set": true, ".var": true, "=": true, ".eq": true, "set": true}

// parseAsmLine finds the parts of an assembly line.
func parseAsmLine(cpu m6502.Variant, line []byte) asmLine {
	end := commentStart(line)
	l := asmLine{toks: lex(line, 0, end, rulesFor(LangAsm)), label: -1, op: -1, nameTok: -1}
	toks := l.toks
	i := 0
	if len(toks) == 0 {
		return l
	}
	// A label starts the line or ends with a colon.
	if toks[0].kind == tIdent && toks[0].s == 0 || toks[0].kind == tIdent && i+1 < len(toks) && toks[1].isOp(":") {
		first := toks[0]
		low := strings.ToLower(first.text)
		_, isInstr := asm.LookupCPU(cpu, strings.ToUpper(first.text))
		next := token{}
		if len(toks) > 1 {
			next = toks[1]
		}
		switch {
		case next.isOp("=") || next.kind == tIdent && equWords[strings.ToLower(next.text)] && first.s == 0:
			l.assign, l.nameTok, l.rhs = true, 0, 2
			return l
		case defDirectives[low] && len(toks) > 1 && toks[1].kind == tIdent:
			l.assign, l.nameTok, l.rhs = true, 1, 2
			if len(toks) > 2 && (toks[2].isOp("=") || toks[2].isOp(",")) {
				l.rhs = 3
			}
			return l
		case first.s == 0 && !isInstr && first.text[0] != '.' && first.text[0] != '!' || next.isOp(":"):
			l.label = 0
			i = 1
			if next.isOp(":") {
				i = 2
			}
		}
	}
	if i >= len(toks) {
		return l
	}
	t := toks[i]
	// "* = $c000"
	if t.isOp("*") && i+1 < len(toks) && toks[i+1].isOp("=") {
		l.op, l.origin = i, true
		return l
	}
	if t.kind != tIdent {
		return l
	}
	low := strings.ToLower(t.text)
	if _, ok := asm.LookupCPU(cpu, strings.ToUpper(t.text)); ok && t.text[0] != '.' {
		l.op, l.instr = i, true
		return l
	}
	l.op = i
	// "name = value" after a label, "name .equ value" and ".const name = value".
	if defDirectives[low] && i+1 < len(toks) && toks[i+1].kind == tIdent {
		l.assign, l.nameTok, l.rhs = true, i+1, i+2
		if i+2 < len(toks) && (toks[i+2].isOp("=") || toks[i+2].isOp(",")) {
			l.rhs = i + 3
		}
	}
	return l
}

var includeWords = map[string]bool{".include": true, "!source": true, "!src": true, ".import": true, "#import": true, "include": true, ".incbin": false}

func (d *Doc) scanAsm(n int, line []byte) {
	l := parseAsmLine(d.cpu, line)
	if len(l.toks) == 0 {
		return
	}
	if l.op >= 0 {
		w := strings.ToLower(l.toks[l.op].text)
		if includeWords[w] {
			d.includes = true
		}
		// ca65: ".case -" and ".feature ignore_case" make names case-insensitive.
		if !d.fold && (w == ".case" && l.op+1 < len(l.toks) && (l.toks[l.op+1].isOp("-") || strings.EqualFold(l.toks[l.op+1].text, "off")) ||
			w == ".feature" && hasWord(l.toks[l.op+1:], "ignore_case")) {
			d.foldAll()
		}
	}
	if l.assign {
		nm := l.toks[l.nameTok]
		if l.rhs < len(l.toks) {
			d.addDef(nm.text, &def{toks: l.toks[l.rhs:], line: n, col: nm.s})
		}
		return
	}
	if l.label >= 0 {
		d.labels[d.key(strings.TrimSuffix(l.toks[l.label].text, ":"))] = true
	}
}

func hasWord(toks []token, w string) bool {
	for _, t := range toks {
		if t.kind == tIdent && strings.EqualFold(t.text, w) {
			return true
		}
	}
	return false
}

// ---- C ----

func (d *Doc) scanC(n int, line []byte) {
	s := 0
	for s < len(line) && (line[s] == ' ' || line[s] == '\t') {
		s++
	}
	if s >= len(line) {
		return
	}
	end := cCommentStart(line)
	if line[s] == '#' {
		toks := lex(line, s, end, rulesFor(LangC))
		// "# define NAME body": the lexer gives '#', 'define', NAME ...
		if len(toks) >= 3 && toks[0].isOp("#") && toks[1].kind == tIdent {
			switch toks[1].text {
			case "define":
				nm := toks[2]
				if nm.kind != tIdent {
					return
				}
				// A function-like macro has the parenthesis right after its name.
				if end > nm.e && line[nm.e] == '(' {
					return
				}
				d.addDef(nm.text, &def{toks: toks[3:], line: n, col: nm.s})
			case "include":
				d.includes = true
			}
		}
		return
	}
	// const type NAME = value;  (one line)
	toks := lex(line, s, end, rulesFor(LangC))
	if len(toks) < 4 {
		return
	}
	hasConst := false
	for _, t := range toks {
		if t.kind == tIdent && t.text == "const" {
			hasConst = true
		}
		if t.isOp("(") || t.isOp("{") {
			return
		}
		if t.isOp("=") {
			break
		}
	}
	if !hasConst {
		return
	}
	for i, t := range toks {
		if t.isOp("=") && i > 0 && toks[i-1].kind == tIdent {
			rhs := toks[i+1:]
			for j, r := range rhs {
				if r.isOp(";") {
					rhs = rhs[:j]
					break
				}
			}
			d.addDef(toks[i-1].text, &def{toks: rhs, line: n, col: toks[i-1].s})
			return
		}
	}
}

// cCommentStart is the offset of a // comment of a C line, or len(line).
func cCommentStart(line []byte) int {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '/' && i+1 < len(line) && line[i+1] == '/':
			return i
		case c == '/' && i+1 < len(line) && line[i+1] == '*':
			// A comment inside the line: keep the code on both sides out of it
			// by cutting here (the rest of such a line is rarely a definition).
			return i
		}
	}
	return len(line)
}

// ---- Prog8 ----

func (d *Doc) scanProg8(n int, line []byte) {
	end := len(line)
	var quote byte
	for i := 0; i < len(line); i++ {
		if quote != 0 {
			if line[i] == quote {
				quote = 0
			}
		} else if line[i] == '"' || line[i] == '\'' {
			quote = line[i]
		} else if line[i] == ';' {
			end = i
			break
		}
	}
	toks := lex(line, 0, end, rulesFor(LangProg8))
	if len(toks) < 4 {
		return
	}
	cell := false
	i := 0
	switch {
	case toks[0].kind == tIdent && toks[0].text == "const":
	case toks[0].isOp("&"):
		cell = true
	default:
		return
	}
	for i = 1; i < len(toks); i++ {
		if toks[i].isOp("=") && toks[i-1].kind == tIdent && i >= 2 {
			d.addDef(toks[i-1].text, &def{toks: toks[i+1:], line: n, col: toks[i-1].s, cell: cell})
			return
		}
	}
}

// ---- structured BASIC ----

func (d *Doc) scanSBasic(n int, line []byte) {
	toks := lex(line, 0, sbCommentStart(line), rulesFor(LangSBasic))
	if len(toks) >= 4 && toks[0].kind == tIdent && strings.EqualFold(toks[0].text, "const") && toks[1].kind == tIdent && toks[2].isOp("=") {
		d.addDef(toks[1].text, &def{toks: toks[3:], line: n, col: toks[1].s})
	}
	// A label: "name:" at the start of a line.
	if len(toks) >= 2 && toks[0].kind == tIdent && toks[1].isOp(":") && toks[0].s == 0 {
		d.labels[d.key(toks[0].text)] = true
	}
	// Only a const has a value known statically in structured BASIC: its
	// IF, WHILE, SUB and labels make the order of running too free to follow.
	_ = markSBasic(toks)
}

// sbCommentStart finds the ' or rem comment of a structured BASIC line.
func sbCommentStart(line []byte) int {
	var quote bool
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '"':
			quote = !quote
		case !quote && line[i] == '\'':
			return i
		}
	}
	return len(line)
}

// markSBasic marks the words of structured BASIC that are functions.
func markSBasic(toks []token) []token {
	for i := range toks {
		if toks[i].kind == tIdent && strings.EqualFold(toks[i].text, "peek") {
			toks[i].kw = true
		}
	}
	return toks
}

// ---- BASIC V2 and its dialects ----

// basicTokens turns the pieces of a BASIC line into tokens. A keyword has
// its text in upper case and kw set.
func basicTokens(line []byte, d *basic.Dialect) (toks []token, number int) {
	l := basic.CrunchDialect(line, d)
	if l.HasNumber {
		number = l.Number
	}
	r := rulesFor(LangBasic)
	for _, p := range l.Pieces {
		if p.End > len(line) || p.Start >= p.End {
			continue
		}
		switch p.Kind {
		case basic.PieceKeyword:
			text := ""
			if d.IsMachine() {
				text, _ = d.TokenText(uint16(p.Value))
			} else if p.Value > 0xFF {
				text, _ = d.WordFor(byte(p.Value))
			} else if i := p.Value - 0x80; i >= 0 && i < len(basic.Keywords) {
				text = basic.Keywords[i].Text
			}
			toks = append(toks, token{kind: tIdent, s: p.Start, e: p.End, text: strings.ToUpper(text), kw: true})
		case basic.PieceVariable:
			toks = append(toks, token{kind: tIdent, s: p.Start, e: p.End, text: string(line[p.Start:p.End])})
		case basic.PieceNumber:
			sub := lex(line, p.Start, p.End, r)
			if len(sub) == 1 {
				toks = append(toks, sub[0])
			} else {
				toks = append(toks, token{kind: tBad, s: p.Start, e: p.End})
			}
		case basic.PieceOp:
			toks = append(toks, token{kind: tOp, s: p.Start, e: p.End, text: string(line[p.Start:p.End])})
		}
	}
	// "$" and "%" prefixes: the BASIC lexer calls $D020 an operator and a
	// variable; join them into one number.
	return joinPrefixed(line, toks), number
}

// joinPrefixed turns "$" or "%" followed by digits, which the BASIC lexer
// splits, into one number token; both are written in structured BASIC and
// in the dialects of some compilers.
func joinPrefixed(line []byte, toks []token) []token {
	out := toks[:0:0]
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind == tOp && (t.text == "$" || t.text == "%" || t.text == "&") && i+1 < len(toks) && toks[i+1].s == t.e {
			j := i + 1
			end := toks[j].e
			for j+1 < len(toks) && toks[j+1].s == end && (toks[j+1].kind == tNum || toks[j+1].kind == tIdent) {
				j++
				end = toks[j].e
			}
			if sub := lex(line, t.s, end, rulesFor(LangBasic)); len(sub) == 1 && sub[0].kind == tNum {
				out = append(out, sub[0])
				i = j
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func (d *Doc) scanBasic(n int, line []byte, dia *basic.Dialect) {
	toks, number := basicTokens(line, dia)
	d.scanBasicTokens(n, number, toks)
	d.scanJumps(n, number, toks)
	d.scanEvents(n, number, toks)
	if number > 0 {
		if _, dup := d.numIdx[number]; !dup {
			d.numIdx[number] = n
		}
	}
}

// jumpWords are the keywords that are followed by line numbers.
var jumpWords = map[string]bool{"GOTO": true, "GOSUB": true, "THEN": true, "RUN": true, "LIST": true}

// scanJumps finds the jumps of a BASIC line (GOTO, GOSUB, THEN, RUN, LIST
// and the lists of ON ... GOTO and GOSUB), for the check that an assignment is
// passed before a use. It reads the tokens the editor shows, so it follows
// what the editor takes for a keyword. A line without a number is a command
// typed in direct mode: it is not part of the run of the program, so its jumps
// come from outside every range of lines (from is -1).
func (d *Doc) scanJumps(n, number int, toks []token) {
	from := n
	if number == 0 {
		from = -1
	}
	for i, t := range toks {
		if !(t.kind == tIdent && t.kw && jumpWords[t.text]) {
			continue
		}
		for j := i + 1; j < len(toks) && toks[j].kind == tNum; j += 2 {
			if len(d.jumps) < maxDefs && toks[j].num >= 0 && toks[j].num < 64000 {
				d.jumps = append(d.jumps, jump{from: from, to: int(toks[j].num)})
			}
			if t.text == "THEN" || t.text == "RUN" || j+1 >= len(toks) || !toks[j+1].isOp(",") {
				break
			}
		}
	}
}

// jump is a jump from a source line to a BASIC line number; from is -1 for a
// jump typed in direct mode.
type jump struct{ from, to int }

// event is a statement that can change a variable without assigning it: a
// LOAD replaces the program, a POKE may write into the memory the variables
// live in. line and col are where the keyword is, end is where the statement
// ends on the line, and toks is the address expression of a POKE.
type event struct {
	line, col, end int
	load           bool
	toks           []token
}

// scanEvents records the LOAD and POKE statements of a numbered BASIC line.
// A line without a number is typed in direct mode: it does not run inside the
// program, so it is not an event of the run.
func (d *Doc) scanEvents(n, number int, toks []token) {
	if number == 0 {
		return
	}
	start := 0
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.isOp(":") || t.kind == tIdent && t.kw && stmtWords[t.text] {
			start = i + 1
			continue
		}
		if i != start || t.kind != tIdent || !t.kw || (t.text != "LOAD" && t.text != "POKE") || len(d.events) >= maxDefs {
			continue
		}
		end := i + 1
		for end < len(toks) && !toks[end].isOp(":") && !(toks[end].kw && stmtWords[toks[end].text]) {
			end++
		}
		ev := event{line: n, col: t.s, end: toks[end-1].e, load: t.text == "LOAD"}
		if !ev.load {
			// The address is the first argument: up to the comma that is not
			// inside brackets.
			depth, a := 0, i+1
			for a < end {
				if toks[a].isOp("(") {
					depth++
				} else if toks[a].isOp(")") {
					depth--
				} else if toks[a].isOp(",") && depth <= 0 {
					break
				}
				a++
			}
			ev.toks = toks[i+1 : a]
			if len(ev.toks) > maxDefTk {
				ev.toks = ev.toks[:maxDefTk]
			}
		}
		d.events = append(d.events, ev)
		i = end - 1
	}
}

// runOrder says why a use on source line use may run without the assignment
// on line asg having run before it, "" when it cannot: no jump from a line
// outside the lines asg..use lands on a line after asg up to the use. A jump
// typed in direct mode (a line without a number) counts as one from outside
// ("direct"); the program is assumed to be started with RUN from its first
// line, and what the user types while it is stopped is not known.
func (d *Doc) runOrder(asg, use int) string {
	why := ""
	for _, j := range d.jumps {
		ti, ok := d.numIdx[j.to]
		if !ok || ti <= asg || ti > use {
			continue
		}
		if j.from < 0 {
			why = "direct"
		} else if j.from < asg || j.from > use {
			return "runorder"
		}
	}
	return why
}

// outsideJump reports whether a jump leaves the lines asg..use: the code it
// reaches may run between the assignment and the use.
func (d *Doc) outsideJump(asg, use int) bool {
	for _, j := range d.jumps {
		if j.from < asg || j.from > use {
			continue
		}
		if ti, ok := d.numIdx[j.to]; ok && (ti < asg || ti > use) {
			return true
		}
	}
	return false
}

// statement starters: after these a new statement begins.
var stmtWords = map[string]bool{"THEN": true, "ELSE": true}

// scanBasicTokens finds the assignments to variables in a line.
func (d *Doc) scanBasicTokens(n, number int, toks []token) {
	start := 0 // the first token of the current statement
	ifSeen := false
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind == tIdent && t.kw && t.text == "IF" {
			ifSeen = true // what follows on the line runs only if the test passes
		}
		if t.isOp(":") || t.kind == tIdent && t.kw && stmtWords[t.text] {
			start = i + 1
			continue
		}
		if i != start && !(i == start+1 && toks[start].kw && toks[start].text == "LET") {
			// Variables read by INPUT, READ and GET, and the variable of FOR,
			// are written there.
			if t.kind == tIdent && !t.kw && start < len(toks) && toks[start].kw {
				switch toks[start].text {
				case "INPUT", "INPUT#", "READ", "GET", "GET#":
					d.bvar(varKey(t.text)).written = true
				case "FOR":
					if i == start+1 {
						d.bvar(varKey(t.text)).written = true
					}
				}
			}
			continue
		}
		// A variable at the start of a statement, or after LET, followed by "=".
		if t.kind == tIdent && !t.kw && i+1 < len(toks) && toks[i+1].isOp("=") {
			end := i + 2
			for end < len(toks) && !toks[end].isOp(":") && !(toks[end].kw && stmtWords[toks[end].text]) {
				end++
			}
			bv := d.bvar(varKey(t.text))
			if i+2 < end && len(d.defs) < maxDefs {
				df := &def{toks: toks[i+2 : end], line: n, col: t.s, num: number, cond: ifSeen}
				if len(df.toks) > maxDefTk {
					df.toks = df.toks[:maxDefTk]
				}
				bv.assigns = append(bv.assigns, df)
			}
			i = end - 1
		}
	}
}

func (d *Doc) bvar(key string) *bvar {
	b := d.vars[key]
	if b == nil && len(d.vars) < maxDefs {
		b = &bvar{}
		d.vars[key] = b
	}
	if b == nil {
		return &bvar{}
	}
	return b
}
