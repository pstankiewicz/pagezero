package zpasm

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unsafe"

	"pagezero/internal/m6502"
)

const (
	defaultMaxPasses     = 16
	defaultMaxStatements = 4000000
	defaultMaxFileSize   = 4 << 20
	maxDiagnostics       = 200
	maxIncludeDepth      = 64
	maxExpansionDepth    = 128
	arenaChunk           = 16 << 10 // bytes of items are carved from chunks of this size
)

// Symbol is a named value.
type symbol struct {
	name    string
	val     Value
	has     bool  // the symbol has a value (from this or an earlier pass)
	defPass int32 // pass of the last definition
	isVar   bool
	isAddr  bool // defined as a label
	fwd     bool // the value depends on a forward reference
	file    string
	line    int
}

type scope struct {
	parent *scope
	name   string
	syms   map[string]*symbol
	kids   map[string]*scope
	anonN  int32 // counter of anonymous children in anonPass
	anonP  int32
}

func newScope(parent *scope, name string) *scope {
	return &scope{parent: parent, name: name, syms: map[string]*symbol{}}
}

func (s *scope) kid(key, name string) *scope {
	if k := s.kids[key]; k != nil {
		return k
	}
	if s.kids == nil {
		s.kids = map[string]*scope{}
	}
	k := newScope(s, name)
	s.kids[key] = k
	return k
}

type frame struct {
	parent *frame
	names  []string
	vals   []*Value
}

type expansion = Expansion

type macroDef struct {
	name   string
	params []macroParam
	file   *srcFile
	stmts  []Stmt
	from   int32
	to     int32
	line   int
	col    int
}

type macroParam struct {
	name string
	def  []Token // 64tass default value
	has  bool
}

type asm struct {
	opt     *Options
	dialect Dialect
	src     Source
	files   map[string]*srcFile
	order   []string
	fileErr map[string]string

	pass    int32
	changed bool
	fwdRefs int
	steps   int

	root  *scope
	scope *scope
	zoneN int32

	pc, phys int
	pcSet    bool
	noPCSeen bool            // the missing-address error was reported in this pass
	noAddr   map[string]bool // labels defined with no program counter
	pseudo   int
	mem      []byte
	used     []bool
	lo, hi   int
	arena    []byte // the chunk the bytes of items go to
	chunk0   []byte // the first chunk, reused by every pass
	items    []Item
	itemHint int // statements that can produce an item, over all files
	diags    []Diagnostic
	fillByte byte
	initmem  bool
	cheap    string // last non-local label, scope of local labels
	enc      int    // text encoding of 64tass strings (0 none, 1 screen)
	cpu      m6502.Variant

	frame  *frame
	exp    *expansion
	cur    *Stmt
	macros map[string]*macroDef
	incl   []string
	depth  int
	halt   bool
	uniq   int

	// anonymous labels
	anonLast map[int]int
	anonDefs map[int][]int
	anonPrev map[int][]int
}

func newAsm(opt *Options) *asm {
	a := &asm{opt: opt, dialect: opt.Dialect, src: opt.Files}
	if a.opt.MaxPasses <= 0 {
		a.opt.MaxPasses = defaultMaxPasses
	}
	if a.opt.MaxStatements <= 0 {
		a.opt.MaxStatements = defaultMaxStatements
	}
	if a.opt.MaxFileSize <= 0 {
		a.opt.MaxFileSize = defaultMaxFileSize
	}
	a.files = map[string]*srcFile{}
	a.fileErr = map[string]string{}
	a.root = newScope(nil, "")
	a.mem = make([]byte, 0x10000)
	a.used = make([]bool, 0x10000)
	return a
}

// ---- diagnostics ----

func (a *asm) diag(sev Severity, file string, line, col int, msg string) {
	if len(a.diags) >= maxDiagnostics {
		return
	}
	a.diags = append(a.diags, Diagnostic{File: file, Line: line, Col: col, Severity: sev, Message: msg})
}

func (a *asm) curFile() string {
	if a.cur != nil {
		return a.cur.File.path
	}
	return ""
}

// errTok reports an error at a token of the current statement.
func (a *asm) errTok(t *Token, msg string) {
	if t == nil && a.cur != nil {
		a.diag(SevError, a.curFile(), int(a.cur.Line), int(a.cur.Col), msg)
		return
	}
	if t == nil {
		a.diag(SevError, "", 0, 0, msg)
		return
	}
	a.diag(SevError, a.curFile(), int(t.Line), int(t.Col), msg)
}

// dropNoAddr removes the "Symbol not defined" errors of the labels that are
// defined but have no address, for the program has no start address: that
// one error is the cause. A use of a label before its line is reported
// before the line is read, so this runs when the last pass is done.
func (a *asm) dropNoAddr(ds []Diagnostic) []Diagnostic {
	if len(a.noAddr) == 0 {
		return ds
	}
	out := ds[:0:0]
	for _, d := range ds {
		if name, ok := strings.CutPrefix(d.Message, "Symbol not defined: "); ok && a.noAddr[name] {
			continue
		}
		out = append(out, d)
	}
	return out
}

// noPCMsg is the one error for a program with no start address. The
// follow-on errors are not reported.
const noPCMsg = "No start address: add `*= $c000` (or another address) before the first instruction"

// noPC reports that code or data needs a program counter, once per pass.
func (a *asm) noPC(t *Token) {
	if a.noPCSeen {
		return
	}
	a.noPCSeen = true
	a.errTok(t, noPCMsg)
}

func (a *asm) noPCStmt(st *Stmt) {
	if a.noPCSeen {
		return
	}
	a.noPCSeen = true
	a.errStmt(st, noPCMsg)
}

func (a *asm) warnTok(t *Token, msg string) {
	if t == nil {
		a.diag(SevWarning, a.curFile(), 0, 0, msg)
		return
	}
	a.diag(SevWarning, a.curFile(), int(t.Line), int(t.Col), msg)
}

func (a *asm) errStmt(st *Stmt, msg string) {
	a.diag(SevError, st.File.path, int(st.Line), int(st.Col), msg)
}

// ---- files ----

// load returns the parsed file at path, reading it on first use.
func (a *asm) load(path string) (*srcFile, error) {
	if f, ok := a.files[path]; ok {
		return f, nil
	}
	if msg, ok := a.fileErr[path]; ok {
		return nil, fmt.Errorf("%s", msg)
	}
	var text string
	if ss, ok := a.src.(StringSource); ok {
		s, err := ss.ReadString(path)
		if err != nil {
			a.fileErr[path] = err.Error()
			return nil, err
		}
		text = s
	} else {
		data, err := a.src.ReadFile(path)
		if err != nil {
			a.fileErr[path] = err.Error()
			return nil, err
		}
		if len(data) > a.opt.MaxFileSize {
			msg := fmt.Sprintf("%s is larger than %d MB", path, a.opt.MaxFileSize>>20)
			a.fileErr[path] = msg
			return nil, fmt.Errorf("%s", msg)
		}
		// The bytes are ours (see Source): no second copy of a big file.
		text = unsafe.String(unsafe.SliceData(data), len(data))
	}
	if len(text) > a.opt.MaxFileSize {
		msg := fmt.Sprintf("%s is larger than %d MB", path, a.opt.MaxFileSize>>20)
		a.fileErr[path] = msg
		return nil, fmt.Errorf("%s", msg)
	}
	// a UTF-8 byte order mark
	if len(text) >= 3 && text[:3] == "\xef\xbb\xbf" {
		text = text[3:]
	}
	f := parseFile(path, text, a.dialect, a.opt.CPU != m6502.NMOS6502 || mentions65C02(text))
	a.itemHint += f.emitting
	a.files[path] = f
	a.order = append(a.order, path)
	return f, nil
}

// ---- the passes ----

func (a *asm) assemble() *Result {
	res := &Result{Dialect: a.dialect}
	entry := a.opt.Entry
	if _, err := a.load(entry); err != nil {
		res.Diagnostics = []Diagnostic{{File: entry, Severity: SevError, Message: "cannot read the source: " + err.Error()}}
		return res
	}
	converged := false
	for pass := 1; pass <= a.opt.MaxPasses; pass++ {
		a.beginPass(int32(pass))
		a.runEntry()
		res.Passes = pass
		if a.halt || a.fwdRefs == 0 || !a.changed {
			converged = true
			break
		}
	}
	// With another error the instability is a follow-on of it (an undefined
	// symbol keeps a size from settling), so it is not reported.
	if !converged && !a.hasError() {
		a.diag(SevError, entry, 0, 0, fmt.Sprintf("the assembly did not settle after %d passes: the size of an instruction depends on its own address (zero page or absolute)", a.opt.MaxPasses))
	}
	a.finish(res)
	return res
}

// hasError reports whether an error was found so far, in the files or while
// assembling.
func (a *asm) hasError() bool {
	for _, d := range a.diags {
		if d.Severity == SevError {
			return true
		}
	}
	for _, p := range a.order {
		for _, d := range a.files[p].errs {
			if d.Severity == SevError {
				return true
			}
		}
	}
	return false
}

// tidyDiags drops an error that only repeats another at the same place (the
// syntax error that follows an unterminated string) and sorts the list by
// file (the entry first, then in the order read), line and column.
func (a *asm) tidyDiags(ds []Diagnostic) []Diagnostic {
	type pos struct {
		file      string
		line, col int
	}
	unterminated := map[pos]bool{}
	for _, d := range ds {
		if d.Message == "unterminated string" {
			unterminated[pos{d.File, d.Line, d.Col}] = true
		}
	}
	out := ds[:0:0]
	for _, d := range ds {
		if strings.HasPrefix(d.Message, "syntax error: unexpected ") && unterminated[pos{d.File, d.Line, d.Col}] {
			continue
		}
		out = append(out, d)
	}
	rank := make(map[string]int, len(a.order))
	for i, p := range a.order {
		rank[p] = i + 1
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if rx, ry := rank[x.File], rank[y.File]; rx != ry {
			return rx < ry
		}
		if x.Line != y.Line {
			return x.Line < y.Line
		}
		return x.Col < y.Col
	})
	return out
}

func (a *asm) beginPass(n int32) {
	a.pass = n
	a.changed = false
	a.fwdRefs = 0
	a.steps = 0
	a.zoneN = 0
	a.scope = a.root
	a.cheap = ""
	a.pc, a.phys, a.pcSet, a.pseudo = 0, 0, false, 0
	a.noPCSeen = false
	for i := range a.used {
		a.used[i] = false
	}
	for i := range a.mem {
		a.mem[i] = 0
	}
	a.lo, a.hi = 0x10000, 0
	if a.chunk0 == nil {
		a.chunk0 = make([]byte, 0, arenaChunk)
	}
	a.arena = a.chunk0[:0]
	if a.items == nil {
		// the first pass: size the list from the statements, so that it is
		// not grown (and copied) again and again
		a.items = make([]Item, 0, a.itemHint+a.itemHint/2+16)
	}
	a.items = a.items[:0]
	a.diags = a.diags[:0]
	a.fillByte, a.initmem = 0, false
	a.enc = 0
	a.cpu = a.opt.CPU
	a.frame, a.exp, a.cur = nil, nil, nil
	a.macros = map[string]*macroDef{}
	a.incl = a.incl[:0]
	a.depth = 0
	a.halt = false
	a.uniq = 0
	a.anonPrev = a.anonDefs
	a.anonDefs = map[int][]int{}
	a.anonLast = map[int]int{}
	if n == 1 {
		for name, v := range a.opt.Defines {
			s := &symbol{name: name, val: intVal(v), has: true, defPass: 0}
			a.root.syms[name] = s
		}
	}
}

func (a *asm) runEntry() {
	f := a.files[a.opt.Entry]
	a.incl = append(a.incl, a.opt.Entry)
	a.execStmts(f.stmts, 0, int32(len(f.stmts)))
	a.incl = a.incl[:0]
}

func (a *asm) finish(res *Result) {
	// The assembler is done: the items and the arena go to the result as
	// they are, without a copy.
	res.Items = a.items
	res.Files = append([]string(nil), a.order...)
	// file level diagnostics (lexer, block structure)
	var fd []Diagnostic
	for _, p := range a.order {
		fd = append(fd, a.files[p].errs...)
	}
	res.Diagnostics = a.tidyDiags(append(fd, a.dropNoAddr(a.diags)...))
	if a.hi > a.lo {
		res.Start, res.End = a.lo, a.hi
		res.mem = make([]byte, 0x10000)
		copy(res.mem, a.mem)
		if a.initmem {
			for i := a.lo; i < a.hi; i++ {
				if !a.used[i] {
					res.mem[i] = a.fillByte
				}
			}
		}
	}
	// labels
	nsym := 0
	var count func(s *scope)
	count = func(s *scope) {
		nsym += len(s.syms)
		for _, k := range s.kids {
			count(k)
		}
	}
	count(a.root)
	labels := make([]Label, 0, nsym)
	var walk func(s *scope, prefix string, local bool)
	walk = func(s *scope, prefix string, local bool) {
		for key, sy := range s.syms {
			if !sy.has || sy.isVar || sy.val.k != vInt {
				continue
			}
			name, isLocal := key, local
			if k := indexByte(key, 0); k >= 0 { // local label key: last label NUL name
				name, isLocal = key[:k]+"."+key[k+1:], true
				if k == 0 {
					name = key[1:]
				}
			} else if a.dialect == ACME && key[0] == '.' {
				isLocal = true
			}
			labels = append(labels, Label{Name: prefix + name, Value: sy.val.i, Addr: sy.isAddr, Local: isLocal, File: sy.file, Line: sy.line})
		}
		for _, k := range s.kids {
			np, kl := prefix, local
			if a.dialect == Tass64 && k.name != "" {
				np = prefix + k.name + "."
			} else {
				kl = true
			}
			walk(k, np, kl)
		}
	}
	walk(a.root, "", false)
	sort.Slice(labels, func(i, j int) bool {
		x, y := labels[i], labels[j]
		switch {
		case x.Value != y.Value:
			return x.Value < y.Value
		case x.Name != y.Name:
			return x.Name < y.Name
		case x.File != y.File:
			return x.File < y.File
		}
		return x.Line < y.Line
	})
	res.Labels = labels
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// ---- executing statements ----

func (a *asm) execStmts(stmts []Stmt, from, to int32) {
	for i := from; i < to && !a.halt; {
		i = a.step(stmts, i)
	}
}

func (a *asm) step(stmts []Stmt, i int32) int32 {
	st := &stmts[i]
	a.cur = st
	a.steps++
	if a.steps > a.opt.MaxStatements {
		if a.steps == a.opt.MaxStatements+1 {
			a.errStmt(st, "too many statements executed: is a loop or macro endless?")
		}
		a.halt = true
		return i + 1
	}
	switch st.Kind {
	case kEmpty:
		a.defineHere(st)
	case kAssign:
		a.assign(st)
	case kPC:
		a.setPC(st)
	case kInstr:
		a.defineHere(st)
		a.instr(st)
	case kMacroCall:
		return a.callMacro(stmts, i, st)
	case kDir:
		return a.directive(stmts, i, st)
	case kClose:
		// reached only after an error in the block structure
	}
	return i + 1
}

// defineHere defines the label of a statement as the current address.
func (a *asm) defineHere(st *Stmt) {
	if st.Label == nil {
		return
	}
	if st.Anon != 0 {
		a.defineAnon(int(st.Anon))
		return
	}
	if !a.pcSet {
		a.noPC(st.Label)
		if a.noAddr == nil {
			a.noAddr = map[string]bool{}
		}
		a.noAddr[st.Label.Text] = true
		return
	}
	a.defineSymbol(st.Label, intVal(int64(a.pc)), true, false)
}

func (a *asm) assign(st *Stmt) {
	t := st.Label
	if t == nil {
		return
	}
	v, ok := a.evalSlice(st.Args, st.OpTok)
	if !ok {
		return
	}
	if a.dialect == Tass64 && st.Op != "=" && st.Op != ":=" {
		// x += 1: modify a variable
		old, found := a.frameLookup(t.Text)
		if !found {
			s := a.findSymbol(t.Text)
			if s == nil || !s.has {
				a.errTok(t, "Symbol not defined: "+t.Text)
				return
			}
			old = s.val
		}
		op := st.Op[:len(st.Op)-1]
		e := &ev{a: a, toks: st.Args, at: t}
		r := a.binary(e, st.OpTok, binName(op), old, v)
		if e.bad {
			return
		}
		v = r
	}
	if a.frameSet(t.Text, v) {
		return
	}
	isVar := st.Op != "="
	a.defineSymbol(t, v, false, isVar)
}

func binName(op string) string {
	switch op {
	case "^":
		return "xor"
	case "//":
		return "div"
	}
	return op
}

func (a *asm) setPC(st *Stmt) {
	v, ok := a.evalSlice(st.Args, st.OpTok)
	if !ok {
		return
	}
	n, okInt := v.toInt()
	if !okInt || n < 0 || n > 0xffff {
		if !v.unk && !v.fwd {
			a.errTok(st.OpTok, "the program counter must be between 0 and $ffff")
		}
		n = 0
	}
	if v.unk {
		a.errTok(st.OpTok, "the value of the program counter is not defined yet")
		return
	}
	if a.pseudo > 0 {
		a.errTok(st.OpTok, "the program counter cannot be set inside a pseudopc block")
		return
	}
	a.pc, a.phys, a.pcSet = int(n), int(n), true
}

// ---- symbols ----

func (a *asm) constant(name string) (Value, bool) {
	switch lowerASCII(name) {
	case "pi":
		if a.dialect == Tass64 {
			return floatVal(math.Pi), true
		}
	case "true":
		if a.dialect == Tass64 {
			return intVal(1), true
		}
	case "false":
		if a.dialect == Tass64 {
			return intVal(0), true
		}
	}
	return Value{}, false
}

func (a *asm) frameLookup(name string) (Value, bool) {
	for f := a.frame; f != nil; f = f.parent {
		for i := len(f.names) - 1; i >= 0; i-- {
			if f.names[i] == name {
				return *f.vals[i], true
			}
		}
	}
	return Value{}, false
}

func (a *asm) frameSet(name string, v Value) bool {
	for f := a.frame; f != nil; f = f.parent {
		for i := len(f.names) - 1; i >= 0; i-- {
			if f.names[i] == name {
				*f.vals[i] = v
				return true
			}
		}
	}
	return false
}

func (a *asm) pushFrame(parent *frame) *frame {
	f := &frame{parent: parent}
	a.frame = f
	return f
}

func (f *frame) set(name string, v Value) {
	for i, n := range f.names {
		if n == name {
			*f.vals[i] = v
			return
		}
	}
	vv := v
	f.names = append(f.names, name)
	f.vals = append(f.vals, &vv)
}

func (a *asm) localKey(s *scope, name string) string {
	return a.cheap + "\x00" + name
}

// findSymbol looks a name up without creating it.
func (a *asm) findSymbol(name string) *symbol {
	if a.dialect == ACME {
		switch name[0] {
		case '.':
			return a.scope.syms[name]
		case '@':
			return a.scope.syms[a.localKey(a.scope, name)]
		}
		return a.root.syms[name]
	}
	if name[0] == '_' {
		return a.scope.syms[a.localKey(a.scope, name)]
	}
	if i := indexByte(name, '.'); i > 0 {
		first, rest := name[:i], name[i+1:]
		var sc *scope
		for s := a.scope; s != nil && sc == nil; s = s.parent {
			sc = s.kids[first]
		}
		for sc != nil {
			j := indexByte(rest, '.')
			if j < 0 {
				return sc.syms[rest]
			}
			sc = sc.kids[rest[:j]]
			rest = rest[j+1:]
		}
		return nil
	}
	for s := a.scope; s != nil; s = s.parent {
		if sy := s.syms[name]; sy != nil {
			return sy
		}
	}
	return nil
}

// symbolValue is the value of a symbol used in an expression.
func (a *asm) symbolValue(t *Token) Value {
	name := t.Text
	if v, ok := a.frameLookup(name); ok {
		return v
	}
	s := a.findSymbol(name)
	if s == nil || !s.has || s.isVar && s.defPass != a.pass {
		a.fwdRefs++
		a.errTok(t, "Symbol not defined: "+name)
		return Value{unk: true}
	}
	v := s.val
	if s.defPass != a.pass && !s.isVar {
		a.fwdRefs++
		v.fwd = true
	}
	if s.fwd {
		v.fwd = true
	}
	return v
}

// defineSymbol defines (or redefines, for a variable) a symbol in the
// current scope.
func (a *asm) defineSymbol(t *Token, v Value, isAddr, isVar bool) {
	name := t.Text
	if a.dialect == Tass64 {
		if _, ok := a.constant(name); ok {
			a.errTok(t, "'"+name+"' is a reserved word and cannot be a symbol name")
			return
		}
	}
	var tab *scope
	key := name
	if a.dialect == ACME {
		switch name[0] {
		case '.':
			tab = a.scope
		case '@':
			tab, key = a.scope, a.localKey(a.scope, name)
		default:
			tab = a.root
		}
	} else {
		tab = a.scope
		if name[0] == '_' {
			key = a.localKey(a.scope, name)
		} else if indexByte(name, '.') >= 0 {
			a.errTok(t, "a label name cannot contain '.'")
			return
		}
	}
	s := tab.syms[key]
	if s == nil {
		s = &symbol{name: name}
		tab.syms[key] = s
	}
	if s.has && s.defPass == a.pass && !s.isVar && !isVar {
		a.errTok(t, fmt.Sprintf("Symbol already defined: %s (first defined in %s line %d)", name, s.file, s.line))
		return
	}
	if v.unk {
		// no value yet: remember that the symbol is a forward chain
		a.changed = true
		s.fwd = true
		return
	}
	if !isVar && (!s.has || !equalValues(s.val, v)) {
		a.changed = true
	}
	s.val, s.has, s.defPass = v, true, a.pass
	s.isVar, s.isAddr = isVar, isAddr
	s.fwd = v.fwd
	s.file, s.line = a.curFile(), int(t.Line)
	// a non-local label starts a new scope for local labels
	if isAddr && (a.dialect == ACME && name[0] != '@' || a.dialect == Tass64 && name[0] != '_') {
		a.cheap = name
	}
}

func (a *asm) pcValue(t *Token) Value {
	if !a.pcSet {
		a.noPC(t)
		return Value{unk: true}
	}
	return intVal(int64(a.pc))
}

// ---- anonymous labels ----

func (a *asm) anonRef(t *Token, ch byte, n int) Value {
	key, skip := n, 0 // ACME: "--" is its own label; 64tass: the n-th label back
	if a.dialect == Tass64 {
		key, skip = 1, n-1
	}
	if ch == '-' {
		list := a.anonDefs[-key]
		if k := len(list) - 1 - skip; k >= 0 {
			return intVal(int64(list[k]))
		}
		a.errTok(t, "no backward anonymous label to refer to")
		return Value{unk: true}
	}
	idx := len(a.anonDefs[key]) + skip
	prev := a.anonPrev[key]
	a.fwdRefs++
	if idx < len(prev) {
		v := intVal(int64(prev[idx]))
		v.fwd = true
		return v
	}
	a.errTok(t, "no forward anonymous label to refer to")
	return Value{unk: true}
}

func (a *asm) defineAnon(key int) {
	if !a.pcSet {
		a.noPC(a.cur.Label)
		return
	}
	if a.dialect == Tass64 {
		if key < 0 {
			key = -1
		} else {
			key = 1
		}
	}
	if key > 0 {
		idx := len(a.anonDefs[key])
		prev := a.anonPrev[key]
		if idx >= len(prev) || prev[idx] != a.pc {
			a.changed = true
		}
	}
	a.anonDefs[key] = append(a.anonDefs[key], a.pc)
}

// ---- output ----

// emit writes bytes at the current address and records an item.
func (a *asm) emit(st *Stmt, kind ItemKind, b []byte, op *m6502.Opcode) bool {
	if !a.pcSet {
		a.noPCStmt(st)
		return false
	}
	n := len(b)
	if a.phys+n > 0x10000 || a.pc+n > 0x10000 {
		a.errStmt(st, "the program counter went past $ffff")
		return false
	}
	for i := 0; i < n; i++ {
		if a.used[a.phys+i] {
			a.errStmt(st, fmt.Sprintf("overlapping output at $%04x", a.phys+i))
			break
		}
	}
	copy(a.mem[a.phys:], b)
	for i := 0; i < n; i++ {
		a.used[a.phys+i] = true
	}
	if n > 0 {
		if a.phys < a.lo {
			a.lo = a.phys
		}
		if a.phys+n > a.hi {
			a.hi = a.phys + n
		}
	}
	it := Item{
		File: st.File.path, Line: int(st.Line), Col: int(st.Col),
		Addr: a.pc, PAddr: a.phys, Kind: kind, Exp: a.exp,
	}
	if op != nil {
		it.Cycles, it.Extra, it.Mnemonic, it.Opcode = int(op.Cycles), op.Extra, op.Mnemonic, op.Code
	}
	if cap(a.arena)-len(a.arena) < n {
		// a full chunk stays where it is: the earlier items point into it
		a.arena = make([]byte, 0, max(arenaChunk, n))
	}
	off := len(a.arena)
	a.arena = append(a.arena, b...)
	it.Bytes = a.arena[off : off+n : off+n]
	a.items = append(a.items, it)
	a.pc += n
	a.phys += n
	return true
}

// skipBytes advances the address without writing (reserved space).
func (a *asm) skipBytes(n int) bool {
	if !a.pcSet {
		a.noPC(a.cur.OpTok)
		return false
	}
	if a.pc+n > 0x10000 {
		a.errTok(a.cur.OpTok, "the program counter went past $ffff")
		return false
	}
	a.pc += n
	a.phys += n
	return true
}

func (a *asm) newExpansion(kind, name string, st *Stmt, iter int) *expansion {
	return &expansion{Parent: a.exp, Kind: kind, Name: name, File: st.File.path, Line: int(st.Line), Col: int(st.Col), Iter: iter}
}
