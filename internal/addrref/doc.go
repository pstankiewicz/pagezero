// Package addrref finds the C64 address a place in a source file refers to:
// a number in any notation, an address expression, a code name, a constant,
// label, macro or #define that stands for an address, and the address
// arguments of PEEK, POKE, SYS and WAIT. It serves the memory cell
// documentation (package memdoc): the editor's context menu, F1 and hover.
//
// The resolver never guesses. A value it cannot work out from the text and
// the symbols it is given (a BASIC variable that changes, the address of a
// label before the first build, a function call) comes back as unknown with
// the reason, and the window says so.
//
// Everything is hand-written and linear: a line is lexed once, an expression
// is evaluated by precedence climbing over its tokens, a file is scanned once
// for the names it defines. Sizes are capped: a file over MaxChars gets no
// symbols, a line over MaxLine is not read, names are followed at most
// maxDepth definitions deep.
package addrref

import (
	"strings"

	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// Caps.
const (
	MaxChars = 400_000 // the largest document that is scanned for symbols
	MaxLine  = 4000    // the longest line that is read
	maxDefs  = 20000   // the most definitions kept
	maxDefTk = 80      // the most tokens of one definition
)

// Text is the document the resolver reads. *buffer.Buffer is one.
type Text interface {
	Len() int
	Lines() int
	LineOf(offset int) (line, col int)
	LineStart(line int) int
	Line(line int, dst []byte) []byte
	Version() uint64
}

// def is one definition of a name: a constant, a #define, a mapped variable
// or a BASIC assignment.
type def struct {
	toks      []token
	line, col int  // where it is (0-based line)
	num       int  // the BASIC line number of an assignment, 0 when there is none
	cond      bool // the assignment is after an IF on its line: it may not run
	cell      bool // the name stands for the cell at the value (a mapped variable)
}

// bvar is what the scan found out about one BASIC variable.
type bvar struct {
	assigns []*def
	written bool // INPUT, READ, GET or FOR changes it
}

// Doc is what one scan of a document found: the names it defines. A Doc
// belongs to one version of the text.
type Doc struct {
	lang     string
	cpu      m6502.Variant    // the processor of the project (65C02 on the X16)
	mach     *machine.Profile // the machine of the BASIC dialect (the C64 for the others)
	r        rules
	version  uint64
	defs     map[string][]*def
	labels   map[string]bool
	vars     map[string]*bvar
	jumps    []jump      // BASIC: the jumps of the program
	events   []event     // BASIC: the LOAD and POKE statements of the program, in text order
	numIdx   map[int]int // BASIC: line number -> first source line
	includes bool        // the file includes another source: names may be defined there
	fold     bool        // names are case-insensitive (see key)
	tooBig   bool
}

// Version is the version of the text the Doc was made from.
func (d *Doc) Version() uint64 {
	if d == nil {
		return 0
	}
	return d.version
}

// key is the map key of a name: folded to lower case where the language
// ignores case (structured BASIC, and ca65 after ".case -"), else as written.
func (d *Doc) key(name string) string {
	if d != nil && d.fold {
		return strings.ToLower(name)
	}
	return name
}

// foldAll makes the names of the document case-insensitive after the fact: a
// directive that says so may come after the first names.
func (d *Doc) foldAll() {
	d.fold = true
	defs := make(map[string][]*def, len(d.defs))
	for k, v := range d.defs {
		defs[strings.ToLower(k)] = append(defs[strings.ToLower(k)], v...)
	}
	labels := make(map[string]bool, len(d.labels))
	for k := range d.labels {
		labels[strings.ToLower(k)] = true
	}
	d.defs, d.labels = defs, labels
}

func (d *Doc) addDef(name string, df *def) {
	if len(d.defs) >= maxDefs {
		return
	}
	if len(df.toks) > maxDefTk {
		df.toks = df.toks[:maxDefTk]
	}
	k := d.key(name)
	d.defs[k] = append(d.defs[k], df)
}

// varKey is the name BASIC tells a variable by: the first two characters
// and the type character, in lower case.
func varKey(name string) string {
	name = strings.ToLower(name)
	suffix := ""
	if n := len(name); n > 0 && (name[n-1] == '$' || name[n-1] == '%') {
		suffix, name = name[n-1:], name[:n-1]
	}
	if len(name) > 2 {
		name = name[:2]
	}
	return name + suffix
}

// ---- names ----

// name resolves an identifier of an expression.
func (e *ev) name(t token) value {
	n := t.text
	if e.lang == LangBasic || e.lang == LangSBasic {
		if v, ok := e.basicName(t); ok {
			return v
		}
	}
	if v, ok := e.docDef(n); ok {
		return v
	}
	if e.env != nil && e.env.Symbol != nil {
		if si, ok := e.env.Symbol(n); ok {
			v := known(float64(si.Value))
			v.name, v.via, v.label = n, ViaSymbol, si.Label
			return v
		}
	}
	if e.doc != nil && e.doc.labels[e.doc.key(n)] {
		v := unknown(WhyLabel, n)
		v.name, v.via, v.label = n, ViaSymbol, true
		return v
	}
	if dot := strings.IndexByte(n, '.'); dot > 0 && (e.lang == LangC || e.lang == LangProg8) && e.env != nil {
		base, path := n[:dot], n[dot+1:]
		if e.lang == LangProg8 && base == "c64" {
			return e.codeName(path, n)
		}
		if e.env.Field != nil {
			if a, ok := e.env.Field(base, path); ok {
				v := known(float64(a))
				v.name, v.via = n, ViaField
				return v
			}
		}
	}
	if e.env != nil && e.env.Base != nil && (e.lang == LangC || e.lang == LangProg8) {
		if a, ok := e.env.Base(n); ok {
			v := known(float64(a))
			v.name, v.via = n, ViaField
			return v
		}
	}
	if e.lang == LangAsm {
		if v, ok := e.codeNameOK(n); ok {
			return v
		}
	}
	v := unknown(WhyUndefined, n)
	v.name = n
	return v
}

// codeNameOK resolves a built-in code name written as the table spells it
// (capitals), or in any case when the file's assembler ignores case.
func (e *ev) codeNameOK(n string) (value, bool) {
	if e.env == nil || e.env.CodeName == nil {
		return value{}, false
	}
	if len(e.env.CodeName(n, e.doc != nil && e.doc.fold)) == 0 {
		return value{}, false
	}
	return e.codeName(n, n), true
}

func (e *ev) codeName(n, written string) value {
	if e.env == nil || e.env.CodeName == nil {
		v := unknown(WhyUndefined, written)
		v.name = written
		return v
	}
	addrs := e.env.CodeName(n, e.doc != nil && e.doc.fold)
	switch len(addrs) {
	case 0:
		v := unknown(WhyUndefined, written)
		v.name = written
		return v
	case 1:
		v := known(float64(addrs[0]))
		v.name, v.via = written, ViaCodeName
		return v
	}
	v := unknown(WhyAmbiguous, written)
	v.name, v.via, v.cands = written, ViaCodeName, addrs
	return v
}

// docDef evaluates the definitions of a name made in the document.
func (e *ev) docDef(n string) (value, bool) {
	if e.doc == nil {
		return value{}, false
	}
	ds := e.doc.defs[e.doc.key(n)]
	if len(ds) == 0 {
		return value{}, false
	}
	if m, ok := e.memo["def:"+n]; ok {
		return m, true
	}
	if !e.spend() {
		v := unknown(WhyCycle, n)
		v.name, v.via = n, ViaSymbol
		return v, true
	}
	if e.guard[n] || e.depth >= maxDepth {
		v := unknown(WhyCycle, n)
		v.name, v.via = n, ViaSymbol
		return v, true
	}
	var out value
	for i, df := range ds {
		sub := e.sub()
		sub.guard[n] = true
		v := sub.evalTokens(df.toks)
		if df.cell {
			v.cell = true
		}
		if i == 0 {
			out = v
			continue
		}
		if !v.ok || !out.ok || v.v != out.v {
			w := unknown(WhyMulti, n)
			w.name, w.via = n, ViaSymbol
			return w, true
		}
	}
	if out.name == "" || out.via == ViaNumber || out.via == "" {
		out.name, out.via = n, ViaSymbol
	}
	// A value that failed only for a cycle or the depth cap depends on where
	// it was asked from, so only the others are remembered.
	if out.ok || out.why != WhyCycle {
		if e.memo == nil {
			e.memo = map[string]value{}
		}
		e.memo["def:"+n] = out
	}
	return out, true
}

// sub makes an evaluator for a definition one step deeper.
func (e *ev) sub() *ev {
	g := make(map[string]bool, len(e.guard)+1)
	for k := range e.guard {
		g[k] = true
	}
	if e.memo == nil {
		e.memo = map[string]value{}
	}
	if e.budget == nil {
		n := maxSteps
		e.budget = &n
	}
	return &ev{lang: e.lang, r: e.r, env: e.env, doc: e.doc, depth: e.depth + 1, guard: g, useLine: e.useLine, useCol: e.useCol,
		memo: e.memo, budget: e.budget}
}

// basicName resolves the name of a BASIC variable by the one assignment of
// it that is certain.
func (e *ev) basicName(t token) (value, bool) {
	if e.lang == LangSBasic {
		if ds := e.doc.defs[e.doc.key(t.text)]; len(ds) > 0 {
			return value{}, false // a const: the general code handles it
		}
		if e.doc.labels[e.doc.key(t.text)] {
			return value{}, false
		}
		v := unknown(WhyVariable, "sbasic")
		v.name, v.via = t.text, ViaSymbol
		return v, true
	}
	if e.doc == nil {
		return unknown(WhyVariable, t.text), true
	}
	key := varKey(t.text)
	bv := e.doc.vars[key]
	fail := func(detail string) (value, bool) {
		v := unknown(WhyVariable, detail)
		v.name, v.via = t.text, ViaSymbol
		return v, true
	}
	switch {
	case bv != nil && bv.written:
		return fail("changed")
	case bv == nil || len(bv.assigns) == 0:
		if e.lang == LangSBasic && e.doc.labels[e.doc.key(t.text)] {
			return value{}, false
		}
		return fail("never")
	case len(bv.assigns) != 1:
		return fail("several")
	}
	df := bv.assigns[0]
	if df.line > e.useLine || df.line == e.useLine && df.col >= e.useCol {
		return fail("later")
	}
	if df.cond {
		return fail("conditional")
	}
	if why := e.doc.runOrder(df.line, e.useLine); why != "" {
		return fail(why)
	}
	if why := e.disturbedBy(df); why != "" {
		return fail(why)
	}
	if e.guard["var:"+key] || e.depth >= maxDepth || !e.spend() {
		return fail("cycle")
	}
	sub := e.sub()
	sub.guard["var:"+key] = true
	sub.useLine, sub.useCol = df.line, df.col
	v := sub.evalTokens(df.toks)
	if !v.ok {
		return fail("expression")
	}
	v.name, v.via = t.text, ViaSymbol
	if df.num > 0 {
		v.detail = "line:" + itoa(df.num)
	} else {
		v.detail = "line:" + itoa(df.line+1)
	}
	return v, true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
