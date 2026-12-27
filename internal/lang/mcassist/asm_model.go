package mcassist

import (
	"sort"
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/m6502"
)

// Dialect is the syntax and the habits of an assembler.
type Dialect uint8

// The assemblers the IDE supports. Generic is zpasm and a source whose
// assembler is not known: the checks that depend on the assembler stay
// silent.
const (
	Generic Dialect = iota
	ACME
	Tass64
	KickAss
	CA65
	DASM
)

func (d Dialect) String() string {
	switch d {
	case ACME:
		return "ACME"
	case Tass64:
		return "64tass"
	case KickAss:
		return "KickAssembler"
	case CA65:
		return "ca65"
	case DASM:
		return "DASM"
	}
	return "assembler"
}

// DialectOf maps the name of an assembler (a toolchain kind or the target's
// assembler key) to a Dialect; zpasm and "auto" are Generic.
func DialectOf(name string) Dialect {
	switch strings.ToLower(name) {
	case "acme", "zpasm-acme":
		return ACME
	case "64tass", "zpasm-64tass", "tass64":
		return Tass64
	case "kickass", "kickassembler":
		return KickAss
	case "ca65":
		return CA65
	case "dasm":
		return DASM
	}
	return Generic
}

// AsmOptions are what the checks of an assembler source need beyond its text.
type AsmOptions struct {
	Dialect Dialect
	// Complete says the text is a whole program: every label it uses is
	// defined in it, so one that is not is undefined. A file that others
	// include is not complete.
	Complete bool
	// External are the names the other files of the target define; nil when
	// they are not known. With them the include directives do not make a file
	// opaque: a name is undefined when neither the file nor External has it.
	External map[string]bool
	// ExternalConsts are the values of the constants the other files define,
	// and ExternalStores the operands of the stores they make (at most
	// MaxScanStores): with them a handler that reads or writes a chip register
	// by a name from a hardware include is understood. Both may be nil.
	ExternalConsts map[string]int
	ExternalStores []string
	// IllegalOK says that another file of the target switches undocumented
	// opcodes on.
	IllegalOK bool
	// ROM says the code is the image of a cartridge: it sits in the ROM
	// areas on purpose, so the segment checks are off.
	ROM bool
	// NotC64 says the program is for another machine (the VIC-20, Plus/4
	// or C128): the checks that know the C64's memory map and chips (writes
	// under its ROMs and to its unused registers, the acknowledge of its
	// interrupt sources, segments over its ROM and I/O areas) are off.
	NotC64 bool
	// CPU is the processor of the program: the 65C02 of an X16 project
	// knows STZ, BRA, PHX and the others, with their sizes. The zero value
	// is the NMOS 6502.
	CPU m6502.Variant
}

// MaxSniffLines bounds the lines Detect reads.
const MaxSniffLines = 2000

// Detect guesses the assembler from the directives in the source. It
// returns Generic when the signs are none or mixed.
func Detect(src []byte) Dialect {
	var score [6]int
	rows := asm.SplitLines(string(src[:min(len(src), MaxBytes)]))
	for i, row := range rows {
		if i >= MaxSniffLines {
			break
		}
		t := strings.TrimSpace(row)
		if t == "" || t[0] == ';' {
			continue
		}
		w := strings.ToLower(firstWordOf(t))
		switch {
		case strings.HasPrefix(w, "!"):
			switch w {
			case "!to", "!cpu", "!source", "!src", "!zone", "!macro", "!byte", "!word", "!pet", "!text", "!fill",
				"!pseudopc", "!if", "!ifdef", "!8", "!16", "!scr", "!binary", "!bin", "!convtab":
				score[ACME] += 2
			}
		case w == "processor" || w == "subroutine" || w == "seg" || w == "seg.u" || w == "mac" || w == "endm" ||
			w == "ds" || w == "ds.b" || w == "dc.b" || w == "dc.w" || w == "rorg" || w == "echo":
			score[DASM] += 2
		case w == "org" || w == "include" || w == "incbin" || w == "equ":
			score[DASM]++
		case strings.HasPrefix(t, ".pc") || strings.HasPrefix(w, "basicupstart") || w == ".namespace" ||
			w == ".pseudocommand" || w == ".filenamespace" || w == ".fillword" || strings.HasPrefix(t, "#import") ||
			strings.HasPrefix(t, "#if") || w == ".import" && strings.Contains(t, "source") ||
			w == ".const" || w == ".label" || w == ".eval":
			score[KickAss] += 2
		case w == ".segment" || w == ".proc" && strings.Contains(t, ".endproc") || w == ".endproc" || w == ".setcpu" ||
			w == ".zeropage" || w == ".scope" || w == ".endscope" || w == ".export" || w == ".exportzp" ||
			w == ".importzp" || w == ".import" || w == ".p02" || w == ".res" || w == ".addr" || w == ".macpack" ||
			w == ".global":
			score[CA65] += 2
		case w == ".cpu" || w == ".pend" || w == ".logical" || w == ".here" || w == ".bend" || w == ".endp" ||
			w == ".rept" || w == ".next" || w == ".sfunction" || w == ".dsection" || w == ".section" || w == ".endm":
			score[Tass64] += 2
		}
	}
	best, bd := 0, Generic
	tie := false
	for d := ACME; d <= DASM; d++ {
		switch {
		case score[d] > best:
			best, bd, tie = score[d], d, false
		case score[d] == best && best > 0:
			tie = true
		}
	}
	if tie {
		return Generic
	}
	return bd
}

// firstWordOf is the first run of non-blank characters of s up to a blank or
// an equals sign.
func firstWordOf(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '=' {
			return s[:i]
		}
	}
	return s
}

// kind says what a line is.
type kind uint8

const (
	kNone    kind = iota // blank or a comment
	kLabel               // a label or a constant alone
	kInstr               // an instruction
	kData                // data (!byte, .word, !fill ...)
	kOrigin              // sets the program counter
	kDir                 // another directive
	kUnknown             // something the reader does not know (a macro call)
)

// sline is a source line with what the checks need.
type sline struct {
	off, end int // byte offsets of the text (without the line break)
	eol      string
	l        *asm.Line
	code     string // the line without its comment
	kind     kind

	mn      string // upper case mnemonic of an instruction, legal or not
	mnCol   int    // column of the mnemonic
	operand string // trimmed operand text of an instruction
	opCol   int    // its column
	illegal bool   // the mnemonic is undocumented

	label string // the label defined on the line, "" none ("name" without a colon)

	macro bool // inside a macro body, or its first line
	nest  int  // depth of braces, scopes and conditionals at the start of the line
	cond  int  // how many of them may not assemble (conditionals, loops)
	plain bool // top level: nest 0 and the line changes none
	lo    int  // the least number of bytes the line emits
}

// unit is a source being checked.
type unit struct {
	src     []byte
	opt     AsmOptions
	rows    []string
	lines   []sline
	prog    *asm.Program
	defs    map[string][]int // label name -> lines
	scopeOf []int            // the line of the global label whose scope a line is in, -1 before any
	signs   map[string][]int // lines of the anonymous labels, by their text
	pre     []int            // pre[i] is the sum of lo of lines before i
	orig    []int            // orig[i] is the number of kOrigin lines before i
	out     []Finding
}

// illegalNames are the undocumented mnemonics (and their other names).
var illegalNames = func() map[string]bool {
	m := map[string]bool{}
	for i := range m6502.Opcodes {
		o := &m6502.Opcodes[i]
		if !o.Illegal && !o.Jam || o.Mnemonic == "" {
			continue
		}
		for _, n := range [...]string{o.Mnemonic, o.Alias} {
			if n == "" {
				continue
			}
			if _, ok := asm.Lookup(n); !ok {
				m[n] = true
			}
		}
	}
	return m
}()

// isBranch reports the mnemonics of the relative branches.
func isBranch(mn string) bool {
	switch mn {
	case "BCC", "BCS", "BEQ", "BMI", "BNE", "BPL", "BVC", "BVS":
		return true
	}
	return false
}

// invertBranch gives the branch with the opposite condition.
func invertBranch(mn string) string {
	switch mn {
	case "BCC":
		return "BCS"
	case "BCS":
		return "BCC"
	case "BEQ":
		return "BNE"
	case "BNE":
		return "BEQ"
	case "BMI":
		return "BPL"
	case "BPL":
		return "BMI"
	case "BVC":
		return "BVS"
	case "BVS":
		return "BVC"
	}
	return ""
}

// newUnit reads a source.
func newUnit(src []byte, opt AsmOptions) *unit {
	u := &unit{src: src, opt: opt, defs: map[string][]int{}}
	text := string(src)
	u.rows = asm.SplitLines(text)
	u.prog = asm.ParseRowsCPU(opt.CPU, u.rows)
	if len(opt.ExternalConsts) > 0 {
		if u.prog.Symbols == nil {
			u.prog.Symbols = map[string]int{}
		}
		for n, v := range opt.ExternalConsts {
			if _, own := u.prog.Symbols[n]; !own {
				u.prog.Symbols[n] = v
			}
		}
	}
	u.lines = make([]sline, len(u.rows))
	off := 0
	for i, row := range u.rows {
		s := &u.lines[i]
		s.off, s.end = off, off+len(row)
		s.eol = "\n"
		next := s.end
		if next < len(src) && src[next] == '\r' {
			s.eol = "\r"
			next++
			if next < len(src) && src[next] == '\n' {
				s.eol = "\r\n"
				next++
			}
		} else if next < len(src) {
			next++
		}
		off = next
		s.l = &u.prog.Lines[i]
	}
	u.classify()
	u.scopeOf = make([]int, len(u.lines))
	u.signs = map[string][]int{}
	scope := -1
	for i := range u.lines {
		if u.globalLabel(i) {
			scope = i
		}
		u.scopeOf[i] = scope
		if l := u.lines[i].l.Label; l != nil && allSign(l.Text) {
			u.signs[l.Text] = append(u.signs[l.Text], i)
		}
	}
	u.pre = make([]int, len(u.lines)+1)
	u.orig = make([]int, len(u.lines)+1)
	for i := range u.lines {
		u.pre[i+1] = u.pre[i] + u.lines[i].lo
		u.orig[i+1] = u.orig[i]
		if u.lines[i].kind == kOrigin {
			u.orig[i+1]++
		}
	}
	return u
}

// directive names (lower case, without the leading . or !) the structure
// follows.
func dirName(w string) string {
	w = strings.ToLower(w)
	if len(w) > 1 && (w[0] == '.' || w[0] == '!') {
		return w[1:]
	}
	return w
}

// condDirs open a block that may or may not assemble (or assemble more than
// once); the other block directives open a scope.
var condDirs = map[string]bool{
	"if": true, "ifdef": true, "ifndef": true, "ifblank": true, "ifnblank": true, "ifconst": true, "ifp02": true,
	"for": true, "while": true, "rept": true, "repeat": true, "ifnconst": true,
}

var scopeDirs = map[string]bool{
	"proc": true, "block": true, "scope": true, "struct": true, "namespace": true, "enum": true, "union": true,
}

var endDirs = map[string]bool{
	"endp": true, "pend": true, "bend": true, "endscope": true, "endstruct": true, "endenum": true, "endunion": true,
	"endrep": true, "endrepeat": true, "next": true, "endfor": true, "endwhile": true, "endif": true, "endproc": true,
	"eif": true, "repend": true,
}

// classify works out the kind, the mnemonic, the nesting and the size of
// every line.
func (u *unit) classify() {
	var stack []bool // the open blocks, true for one that may not assemble
	cond := 0
	pop := func() bool {
		if len(stack) == 0 {
			return false
		}
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if c {
			cond--
		}
		return c
	}
	push := func(c bool) {
		if len(stack) >= 4096 {
			return
		}
		stack = append(stack, c)
		if c {
			cond++
		}
	}
	inMacro, macroKW := false, false
	macroDepth := 0
	for i := range u.lines {
		s := &u.lines[i]
		l := s.l
		s.code = u.rows[i]
		if l.Comment >= 0 && l.Comment <= len(s.code) {
			s.code = s.code[:l.Comment]
		}
		s.nest = len(stack)
		s.cond = cond
		opens, closes := braces(s.code)
		var dir, dirArgs string
		switch {
		case l.Directive != nil:
			dir, dirArgs = dirName(l.Directive.Text), l.Args
		case l.Constant != nil && strings.EqualFold(l.Constant[0], ".pc") && u.opt.Dialect == KickAss:
			dir, dirArgs = "pc", l.Constant[1]
		}
		if l.Mnemonic != nil {
			s.mn, s.mnCol = l.Mnemonic.Text, l.Mnemonic.Start
			if l.Operand != nil {
				s.operand, s.opCol = l.Operand.Text, l.Operand.Start
			}
		} else if dir == "" && l.Constant == nil {
			u.illegalOf(s)
		}
		if l.Label != nil && l.Constant == nil && !l.Unnamed {
			s.label = strings.TrimRight(l.Label.Text, ":")
		} else if l.Constant != nil {
			s.label = l.Constant[0]
		}
		if s.label != "" {
			u.defs[s.label] = append(u.defs[s.label], i)
		}
		word := dir
		if word == "" && (u.opt.Dialect == DASM || u.opt.Dialect == Generic) && s.mn == "" {
			word = strings.ToLower(firstWordAfterLabel(s))
			switch word {
			case "mac":
				word = "macro"
			case "endm":
				word = "endmacro"
			case "ifconst", "ifnconst":
				word = "if"
			}
		}
		keywordOpen, keywordClose := false, false
		switch {
		case word == "macro" || word == "pseudocommand":
			if u.opt.Dialect == ACME || u.opt.Dialect == KickAss || opens > 0 {
				inMacro, macroKW, macroDepth = true, false, len(stack)
			} else {
				inMacro, macroKW = true, true
			}
		case word == "endmacro" || word == "endm" || word == "endpseudocommand":
			if macroKW {
				s.macro = true
				inMacro, macroKW = false, false
			}
		case condDirs[word]:
			keywordOpen = opens == 0
		case scopeDirs[word]:
			keywordOpen = opens == 0
		case endDirs[word]:
			keywordClose = true
		}
		s.macro = s.macro || inMacro
		wasCond := false
		for k := 0; k < closes; k++ {
			wasCond = pop()
		}
		if keywordClose {
			pop()
		}
		for k := 0; k < opens; k++ {
			push(condDirs[word] || closes > 0 && wasCond)
		}
		if keywordOpen {
			push(condDirs[word])
		}
		s.plain = s.nest == 0 && len(stack) == 0 && opens == 0 && closes == 0 && !keywordOpen && !keywordClose
		if inMacro && !macroKW && closes > 0 && len(stack) <= macroDepth {
			inMacro = false // the closing brace of the body: this line still belongs to it
		}
		u.kindAndSize(s, dir, dirArgs)
		if s.macro || s.cond > 0 || condDirs[word] {
			s.lo = 0 // may not assemble at all: only the least size counts
		}
	}
}

// braces counts the { and } of a line outside strings.
func braces(code string) (opens, closes int) {
	if !strings.ContainsAny(code, "{}") {
		return 0, 0
	}
	var q byte
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case q != 0:
			if c == '\\' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'' && i+2 < len(code) && code[i+2] == '\'':
			q = c
		case c == '{':
			opens++
		case c == '}':
			closes++
		}
	}
	return
}

// firstWordAfterLabel is the first word of a line after its label, as the
// DASM style (no dot) writes directives.
func firstWordAfterLabel(s *sline) string {
	code := s.code
	i := 0
	if s.l.Label != nil && s.l.Constant == nil {
		i = s.l.Label.End
		if i < len(code) && code[i] == ':' {
			i++
		}
	}
	for i < len(code) && (code[i] == ' ' || code[i] == '\t') {
		i++
	}
	j := i
	for j < len(code) && code[j] != ' ' && code[j] != '\t' {
		j++
	}
	return code[i:j]
}

// illegalOf notes an undocumented mnemonic at the start of a line the
// reader did not understand.
func (u *unit) illegalOf(s *sline) {
	code := s.code
	i := 0
	if s.l.Label != nil && s.l.Constant == nil {
		i = s.l.Label.End
		if i < len(code) && code[i] == ':' {
			i++
		}
	}
	for i < len(code) && (code[i] == ' ' || code[i] == '\t') {
		i++
	}
	j := i
	for j < len(code) && (code[j] >= 'a' && code[j] <= 'z' || code[j] >= 'A' && code[j] <= 'Z') {
		j++
	}
	if j == i || j < len(code) && code[j] != ' ' && code[j] != '\t' {
		return
	}
	name := strings.ToUpper(code[i:j])
	if !illegalNames[name] {
		return
	}
	s.mn, s.mnCol, s.illegal = name, i, true
	s.operand = strings.TrimSpace(code[j:])
	s.opCol = j + (len(code[j:]) - len(strings.TrimLeft(code[j:], " \t")))
}

// kindAndSize decides what a line is and the least bytes it emits.
func (u *unit) kindAndSize(s *sline, dir, dirArgs string) {
	l := s.l
	switch {
	case s.mn != "":
		s.kind = kInstr
		s.lo = instrMin(u.opt.CPU, s, u.prog.Symbols)
	case dir == "pc" || dir == "org" || dir == "rorg" || l.Directive != nil && l.Directive.Text == "*=" ||
		dir == "pseudopc" || dir == "logical" || dir == "here" || dir == "realpc" || dir == "reloc":
		s.kind = kOrigin
	case dir != "":
		if lo, ok := dataSize(dir, dirArgs, u.prog.Symbols); ok {
			s.kind, s.lo = kData, lo
		} else {
			s.kind = kDir
		}
	case l.Constant != nil:
		s.kind = kLabel
	case l.Label != nil || l.Unnamed:
		s.kind = kLabel
	case strings.TrimSpace(s.code) == "":
		s.kind = kNone
	default:
		if w := strings.ToLower(firstWordAfterLabel(s)); w == "org" || w == "rorg" {
			s.kind = kOrigin
		} else if w == "dc.b" || w == "ds" || w == "ds.b" || w == "dc.w" || w == "hex" || w == "byte" {
			s.kind = kDir
		} else {
			s.kind = kUnknown
		}
	}
}

// instrMin is the least size of an instruction line: an operand whose value
// is not known may still end up on the zero page.
func instrMin(cpu m6502.Variant, s *sline, syms map[string]int) int {
	in, ok := asm.LookupCPU(cpu, s.mn)
	if !ok {
		if o, found := opcodeSize(s.mn); found {
			return o
		}
		return 0
	}
	if in.Branch {
		return 2
	}
	switch s.l.Mode {
	case m6502.Implied, m6502.Accumulator:
		return 1
	case m6502.Immediate, m6502.ZeroPage, m6502.ZeroPageX, m6502.ZeroPageY, m6502.IndirectX, m6502.IndirectY, m6502.Relative, m6502.IndirectZP:
		if !s.l.HasMode {
			return 0
		}
		return 2
	case m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY:
		if !s.l.HasMode {
			return 0
		}
		zp := m6502.ZeroPage
		switch s.l.Mode {
		case m6502.AbsoluteX:
			zp = m6502.ZeroPageX
		case m6502.AbsoluteY:
			zp = m6502.ZeroPageY
		}
		if _, has := in.ModeOf(zp); has {
			if v, ok := operandBase(s.operand, syms); !ok || v < 0x100 {
				return 2
			}
		}
		return 3
	case m6502.Indirect, m6502.IndirectAbsX, m6502.ZeroPageRelative:
		return 3
	}
	return 0
}

// opcodeSize is the size of an undocumented instruction: the smallest of its
// opcodes.
func opcodeSize(mn string) (int, bool) {
	best := 0
	for i := range m6502.Opcodes {
		o := &m6502.Opcodes[i]
		if o.Mnemonic == mn || o.Alias == mn {
			if best == 0 || int(o.Size) < best {
				best = int(o.Size)
			}
		}
	}
	return best, best > 0
}

// operandBase evaluates the address of an operand without the index
// ",x" or ",y"; ok is false when it is not known.
func operandBase(operand string, syms map[string]int) (int, bool) {
	o := strings.TrimSpace(operand)
	if strings.HasPrefix(o, "#") {
		return 0, false
	}
	if n := len(o); n > 2 && o[n-2] == ',' && (o[n-1] == 'x' || o[n-1] == 'X' || o[n-1] == 'y' || o[n-1] == 'Y') {
		o = strings.TrimSpace(o[:n-2])
	}
	if o == "" || o[0] == '(' {
		return 0, false
	}
	if len(o) > 2 && o[1] == ':' && (o[0] == 'a' || o[0] == 'A' || o[0] == 'z' || o[0] == 'Z') {
		o = o[2:]
	}
	return asm.Value(o, syms)
}

// dataSize is the least size of a data directive; ok is false for other
// directives and for data it cannot count.
func dataSize(dir, args string, syms map[string]int) (int, bool) {
	args = strings.TrimSpace(args)
	switch dir {
	case "byte", "by", "db", "8", "08", "byt", "dc.b", "text", "tx", "pet", "raw", "scr", "ascii", "ptext", "null":
		return itemBytes(args, 1), args != ""
	case "word", "wo", "dw", "16", "dc.w", "addr", "address", "rta", "le16", "be16":
		return itemBytes(args, 2), args != ""
	case "fill", "fi", "res", "ds", "skip":
		first := args
		if k := strings.IndexByte(args, ','); k >= 0 {
			first = args[:k]
		}
		if v, ok := asm.Value(first, syms); ok && v >= 0 && v < 1<<16 {
			return v, true
		}
	}
	return 0, false
}

// itemBytes counts the bytes of a comma separated list: a string counts its
// characters, any other item `width` bytes.
func itemBytes(args string, width int) int {
	n := 0
	i := 0
	for i < len(args) {
		for i < len(args) && (args[i] == ' ' || args[i] == '\t' || args[i] == ',') {
			i++
		}
		if i >= len(args) {
			break
		}
		if args[i] == '"' {
			j := i + 1
			for j < len(args) && args[j] != '"' {
				if args[j] == '\\' {
					j++
				}
				j++
			}
			n += max(j-i-1, 0)
			i = j + 1
			continue
		}
		depth := 0
		for i < len(args) && (depth > 0 || args[i] != ',') {
			switch args[i] {
			case '(':
				depth++
			case ')':
				depth--
			case '"':
				i++
				for i < len(args) && args[i] != '"' {
					i++
				}
			}
			i++
		}
		n += width
	}
	return n
}

// find returns the only line that defines a label seen at line at: a local
// name (@x, .x, _x) is looked up between the global labels around it, the
// anonymous labels + and - (and ca65's :+ and :-) by direction. ok is false
// for a name that is not defined once.
func (u *unit) find(name string, at int) (int, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, false
	}
	if strings.HasPrefix(name, ":") && !allSign(name[1:]) {
		return 0, false
	}
	if allSign(name) {
		ls := u.signs[name]
		if name[0] == '-' {
			k := sort.SearchInts(ls, at) // the last one before at, or on at itself
			if k < len(ls) && ls[k] == at {
				return at, true
			}
			if k > 0 {
				return ls[k-1], true
			}
			return 0, false
		}
		k := sort.SearchInts(ls, at+1)
		if k < len(ls) {
			return ls[k], true
		}
		return 0, false
	}
	if strings.HasPrefix(name, ":") {
		return asm.LabelLine(u.prog, name, at)
	}
	d := u.defs[name]
	if name[0] == '@' || name[0] == '.' || name[0] == '_' {
		found := -1
		for _, j := range d {
			if u.scopeOf[j] == u.scopeOf[min(at, len(u.lines)-1)] {
				if found >= 0 {
					return 0, false
				}
				found = j
			}
		}
		return found, found >= 0
	}
	if len(d) != 1 {
		return 0, false
	}
	return d[0], true
}

// globalLabel reports a label that ends the scope of the local ones.
func (u *unit) globalLabel(i int) bool {
	s := &u.lines[i]
	if s.label == "" || s.l.Constant != nil {
		return false
	}
	c := s.label[0]
	return c != '@' && c != '.' && c != '_' && !allSign(s.label)
}

func allSign(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	if c != '+' && c != '-' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != c {
			return false
		}
	}
	return true
}

// col converts a column of a line to the byte offset in the source.
func (u *unit) at(line, col int) int { return u.lines[line].off + col }

// add keeps a finding.
func (u *unit) add(f Finding) { u.out = append(u.out, f) }

// lowerStyle reports whether the mnemonic of a line is written in lower
// case, so an inserted instruction can follow the style.
func (u *unit) lowerStyle(line int) bool {
	s := &u.lines[line]
	if s.mn == "" || s.mnCol+len(s.mn) > len(s.code) {
		return true
	}
	w := s.code[s.mnCol : s.mnCol+len(s.mn)]
	return w == strings.ToLower(w)
}

// styled writes a mnemonic in the case of the line's own.
func (u *unit) styled(line int, mn string) string {
	if u.lowerStyle(line) {
		return strings.ToLower(mn)
	}
	return strings.ToUpper(mn)
}

// indentOf is the leading blank run of a line, or four spaces when a label
// is there.
func (u *unit) indentOf(line int) string {
	row := u.rows[line]
	n := 0
	for n < len(row) && (row[n] == ' ' || row[n] == '\t') {
		n++
	}
	if n == 0 {
		return "    "
	}
	return row[:n]
}
