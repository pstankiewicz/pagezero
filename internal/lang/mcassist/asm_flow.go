package mcassist

import (
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/m6502"
)

// region is a routine followed from its first line to what ends it.
type region struct {
	instrs []int  // the instruction lines, in order
	end    int    // the line of the RTS, RTI or JMP that ends it, -1 without
	term   string // that mnemonic
	fell   int    // where it runs on to when nothing ends it: a line, or len(lines)
	what   string // "label" with the name, "data", "eof"
	into   string // the label it runs into
	ok     bool   // false: the routine cannot be followed (a macro, a directive)
}

// jsrTargets marks the lines that a JSR calls.
func (u *unit) jsrTargets() map[int]bool {
	out := map[int]bool{}
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || s.mn != "JSR" || !simpleTarget(strings.TrimSpace(s.operand)) {
			continue
		}
		if j, ok := u.find(strings.TrimSpace(s.operand), i); ok {
			out[j] = true
		}
	}
	return out
}

// walk follows a routine from line start. A branch forward holds the end
// back: the walk stops at the first terminator past every branch target it
// has seen.
func (u *unit) walk(start int, calls map[int]bool) region {
	r := region{end: -1, fell: -1, ok: true}
	maxT := start
	n := len(u.lines)
	for i := start; i < n; i++ {
		if i-start >= maxBodyLines {
			r.ok = false
			return r
		}
		s := &u.lines[i]
		if s.macro || s.cond > 0 && i > start {
			r.ok = false
			return r
		}
		if i > start && s.label != "" && calls[i] && i >= maxT && s.kind != kNone {
			r.fell, r.what, r.into = i, "label", s.label
			return r
		}
		switch s.kind {
		case kNone, kLabel:
			continue
		case kInstr:
			r.instrs = append(r.instrs, i)
			if isBranch(s.mn) {
				if t, ok := u.find(strings.TrimSpace(s.operand), i); ok && simpleTarget(strings.TrimSpace(s.operand)) && t > i {
					maxT = max(maxT, t)
				}
			}
			switch s.mn {
			case "RTS", "RTI", "JMP", "BRA":
				if i >= maxT {
					r.end, r.term = i, s.mn
					return r
				}
			}
		case kData:
			if i >= maxT {
				r.fell, r.what = i, "data"
				return r
			}
		default:
			r.ok = false
			return r
		}
	}
	r.fell, r.what = n, "eof"
	return r
}

// markedFallThrough tells whether the author said the run-on after line last
// is meant: a comment with @fallthrough, "falls through", "fall through" or
// "fallthrough" on that line, or on the comment lines right below it.
func (u *unit) markedFallThrough(last int) bool {
	for i := last; i < len(u.lines); i++ {
		if i > last && u.lines[i].kind != kNone {
			break
		}
		if i > last && u.lines[i].label != "" {
			break
		}
		code := u.lines[i].code
		row := u.rows[i]
		if len(code) > len(row) {
			continue
		}
		c := strings.ToLower(row[len(code):])
		if strings.Contains(c, "@fallthrough") || strings.Contains(c, "falls through") ||
			strings.Contains(c, "fall through") || strings.Contains(c, "fallthrough") {
			return true
		}
	}
	return false
}

// checkSubroutines looks at what a JSR calls: that it ends with RTS, and
// that the stack is level when it does.
func (u *unit) checkSubroutines() {
	calls := u.jsrTargets()
	var order []int
	for j := range calls {
		order = append(order, j)
	}
	sort.Ints(order)
	for _, j := range order {
		if u.lines[j].macro || u.lines[j].cond > 0 {
			continue
		}
		name := u.lines[j].label
		if name == "" {
			name = "line " + strconv.Itoa(j+1)
		}
		r := u.walk(j, calls)
		if !r.ok || len(r.instrs) == 0 {
			continue
		}
		if r.end < 0 {
			last := r.instrs[len(r.instrs)-1]
			ls := &u.lines[last]
			if u.markedFallThrough(last) {
				continue
			}
			into := r.into
			switch r.what {
			case "data":
				into = "data"
			case "eof":
				into = "the end of the file"
			}
			f := mk(last, ls.mnCol, len(ls.code), Warning, CodeNoRTS, "mc_no_rts", "mc_why_rts", "", name, into)
			text := ls.eol + u.indentOf(last) + u.styled(last, "rts")
			if ls.eol == "" {
				text = "\n" + u.indentOf(last) + u.styled(last, "rts")
			}
			f.Fixes = []Fix{newFix("mc_fix_add_rts", []Edit{{Start: ls.end, End: ls.end, Text: text}}, name)}
			u.add(f)
			continue
		}
		if r.term != "RTS" {
			continue
		}
		push, pull := 0, 0
		skip := false
		for _, k := range r.instrs {
			switch u.lines[k].mn {
			case "PHA", "PHP":
				push++
			case "PLA", "PLP":
				pull++
			case "TSX", "TXS", "JMP":
				if k != r.end {
					skip = true
				}
			default:
				if isBranch(u.lines[k].mn) {
					skip = true
				}
			}
		}
		if skip || push <= pull || push-pull == 2 {
			continue // a branch may skip a pull; two more is the RTS trick
		}
		e := &u.lines[r.end]
		u.add(mk(r.end, e.mnCol, e.mnCol+len(e.mn), Warning, CodeStack, "mc_stack", "mc_why_stack", "", name, strconv.Itoa(push-pull)))
	}
}

// checkUnreachable finds an instruction that follows JMP, RTS or RTI with no
// label in between.
func (u *unit) checkUnreachable() {
	reach := u.starTargets()
	prevJmp := false
	dead := false
	after := ""
	reported := false
	for i := range u.lines {
		s := &u.lines[i]
		if s.macro {
			dead, reported = false, false
			continue
		}
		if reach[i] {
			dead, reported = false, false
		}
		if s.label != "" && s.l.Constant == nil || s.l.Unnamed || s.l.Label != nil && allSign(s.l.Label.Text) {
			dead, reported = false, false
		}
		switch s.kind {
		case kInstr:
			if dead && !reported && !(prevJmp && s.mn == "JMP") { // JMP after JMP: a jump table
				reported = true
				u.add(mk(i, s.mnCol, s.mnCol+len(s.mn), Info, CodeUnreachable, "mc_unreachable", "mc_why_dead", "", after))
			}
			if s.nest == 0 && (s.mn == "JMP" || s.mn == "RTS" || s.mn == "RTI") && s.plain {
				dead, after, reported = true, s.mn, false
			}
			prevJmp = s.mn == "JMP"
		case kNone, kData, kLabel:
		default:
			dead, reported = false, false
			prevJmp = false
		}
	}
}

// starOffset reads an operand of the form *+n or *-n (decimal or $hex, blanks
// allowed, no indirection) as a signed byte distance from the instruction.
func starOffset(op string) (int, bool) {
	var b []byte
	for i := 0; i < len(op); i++ {
		if op[i] != ' ' && op[i] != '\t' {
			b = append(b, op[i])
		}
	}
	if len(b) < 3 || b[0] != '*' || b[1] != '+' && b[1] != '-' {
		return 0, false
	}
	v, base, i := 0, 10, 2
	if b[i] == '$' {
		base, i = 16, i+1
	}
	if i >= len(b) || len(b)-i > 5 {
		return 0, false
	}
	for ; i < len(b); i++ {
		d := 0
		switch c := b[i]; {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case base == 16 && c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case base == 16 && c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			return 0, false
		}
		v = v*base + d
	}
	if b[1] == '-' {
		v = -v
	}
	return v, true
}

// starTargets marks the lines a branch or jump of the form *+n or *-n can
// reach. A target that falls inside a line (the sizes are only a lower bound)
// marks every line up to the next one that starts past it, so nothing is
// reported there.
func (u *unit) starTargets() map[int]bool {
	var reach map[int]bool
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || !(isBranch(s.mn) || s.mn == "JMP") {
			continue
		}
		n, ok := starOffset(s.operand)
		if !ok {
			continue
		}
		if reach == nil {
			reach = map[int]bool{}
		}
		t := u.pre[i] + n
		// u.pre never decreases: the first line starting at or past t.
		if j := sort.Search(len(u.lines), func(j int) bool { return u.pre[j] >= t }); j < len(u.lines) {
			reach[j] = true
			if u.pre[j] > t && j > 0 {
				reach[j-1] = true
			}
		}
	}
	return reach
}

// checkLabels finds a label defined twice and a name that is not defined.
func (u *unit) checkLabels() {
	first := map[string]int{}
	for i := range u.lines {
		s := &u.lines[i]
		if s.label == "" || s.l.Constant != nil || s.macro || s.nest > 0 || s.l.Label == nil {
			continue
		}
		c := s.label[0]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			continue
		}
		if j, dup := first[s.label]; dup {
			l := s.l.Label
			u.add(mk(i, l.Start, l.Start+len(s.label), Error, CodeDupLabel, "mc_dup_label", "mc_why_labels", "", s.label, strconv.Itoa(j+1)))
			continue
		}
		first[s.label] = i
	}
	if !u.opt.Complete || u.hasOpaqueNames() {
		return
	}
	names := make([]string, 0, len(u.defs))
	for n := range u.defs {
		names = append(names, n)
	}
	sort.Strings(names)
	reported := 0
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || s.operand == "" || s.illegal {
			continue
		}
		forEachName(s.operand, func(name string, at int) {
			if reported >= 50 || u.known(name) {
				return
			}
			reported++
			c0 := s.opCol + at
			f := mk(i, c0, c0+len(name), Warning, CodeUndefLabel, "mc_undef_label", "mc_why_labels", "", name)
			if near := nearName(name, names); near != "" {
				f.Fixes = []Fix{newFix("mc_fix_label", []Edit{{Start: u.at(i, c0), End: u.at(i, c0+len(name)), Text: near}}, near)}
			}
			u.add(f)
		})
	}
}

// opaque directives define names or bring in other files in ways the reader
// does not follow: a file that has one is not checked for undefined names.
var opaqueDirs = map[string]bool{
	"enum": true, "struct": true, "union": true, "define": true, "import": true, "importzp": true, "global": true,
	"globalzp": true, "extern": true, "set": true, "addr": true, "address": true, "function": true,
	"pseudocommand": true, "eval": true, "include": true, "source": true, "src": true, "binclude": true,
	"incbin": true, "incdir": true, "macpack": true, "var": true, "let": true, "cdef": true, "section": true,
	"dsection": true, "segment": true, "namespace": true, "filenamespace": true, "autoimport": true,
	"feature": true, "dword": true, "forceimport": true, "list": true, "weak": true,
}

// hasOpaqueNames reports a file that cannot be checked for undefined names.
func (u *unit) hasOpaqueNames() bool {
	for i := range u.lines {
		s := &u.lines[i]
		if s.l.Directive != nil && opaqueDirs[dirName(s.l.Directive.Text)] && !u.followed(s) {
			return true
		}
		if s.kind == kUnknown && !u.followed(s) || s.macro {
			return true // macro calls and bodies bring names the reader does not see
		}
		if w := strings.ToLower(firstWordAfterLabel(s)); (w == "include" || w == "incbin") && !u.followed(s) {
			return true
		}
	}
	return false
}

// followed reports an include of a source or a data file the target-wide
// scan covers (the names of the included sources are in opt.External).
func (u *unit) followed(s *sline) bool {
	if u.opt.External == nil {
		return false
	}
	if includeOf(s) != "" {
		return true
	}
	w := dirName(firstWordAfterLabel(s))
	return w == "incbin" || w == "binclude" || w == "incdir"
}

// known reports a name the assembler or the file defines.
func (u *unit) known(name string) bool {
	if _, ok := u.defs[name]; ok {
		return true
	}
	if _, ok := u.prog.Symbols[name]; ok {
		return true
	}
	return u.opt.External[name]
}

// forEachName calls fn for each name in an operand that stands for a label
// or a constant: not a register, a number, a local label, a qualified name,
// or a function.
func forEachName(op string, fn func(name string, col int)) {
	for i := 0; i < len(op); {
		c := op[i]
		switch {
		case c == '"' || c == '\'' && i+2 < len(op) && op[i+2] == '\'':
			q := c
			i++
			for i < len(op) && op[i] != q {
				if op[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case c == '$' || c == '%' && i+1 < len(op) && (op[i+1] == '0' || op[i+1] == '1'):
			i++
			for i < len(op) && isWordByte(op[i]) {
				i++
			}
		case c >= '0' && c <= '9':
			for i < len(op) && (isWordByte(op[i]) || op[i] == '.') {
				i++
			}
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '@' || c == '.' || c == ':':
			j := i
			for j < len(op) && (isWordByte(op[j]) || op[j] == '@' || op[j] == '.' || op[j] == ':') {
				j++
			}
			word := op[i:j]
			prev := byte(0)
			if i > 0 {
				prev = op[i-1]
			}
			k := j
			for k < len(op) && (op[k] == ' ' || op[k] == '\t') {
				k++
			}
			switch {
			case strings.ContainsAny(word, ".@:") || word[0] == '_':
			case len(word) == 1 && strings.ContainsAny(word, "aAxXyYzZ") && (prev == ',' || prev == '(' || prev == 0 || prev == ' ' || prev == ':'):
			case k < len(op) && op[k] == '(':
			case i > 0 && op[i-1] == '.':
			default:
				fn(word, i)
			}
			i = j
		default:
			i++
		}
	}
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// nearName finds a defined name one edit away from name (or equal to it but
// for the case), the smallest in sorted order.
func nearName(name string, names []string) string {
	for _, n := range names {
		if n == name || len(n) == 0 || n[0] == '@' || n[0] == '.' || n[0] == '_' {
			continue
		}
		if d := len(n) - len(name); d < -1 || d > 1 {
			continue
		}
		if strings.EqualFold(n, name) || oneEdit(n, name) {
			return n
		}
	}
	return ""
}

// oneEdit reports whether a and b differ by one insertion, deletion or
// substitution.
func oneEdit(a, b string) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > 1 {
		return false
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	if i == len(b) {
		return len(a)-len(b) == 1
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:]
	}
	return a[i+1:] == b[i:]
}

// ---- interrupt handlers ----

// facts are what a routine does that matters to an interrupt handler.
type facts struct {
	wrote   map[int]bool // addresses stored to
	access  map[int]bool // addresses read or written
	mod     [3]int       // the line of the first change of A, X, Y; -1 none
	saved   [3]bool
	restore [3]bool
	pulls   int
	unknown bool // calls something the file does not define
}

const (
	regA = iota
	regX
	regY
)

var regNames = [3]string{"A", "X", "Y"}

// factsOf gathers the facts of the routine at line start and, to a depth of
// three, of what it calls.
func (u *unit) factsOf(start int, calls map[int]bool, depth int, seen map[int]bool) (facts, region) {
	f := facts{wrote: map[int]bool{}, access: map[int]bool{}, mod: [3]int{-1, -1, -1}}
	r := u.walk(start, calls)
	if !r.ok {
		f.unknown = true
		return f, r
	}
	pushedA := false
	for pos, k := range r.instrs {
		s := &u.lines[k]
		mode := s.l.Mode
		memOperand := s.l.HasMode && s.operand != "" && mode != m6502.Immediate && mode != m6502.Accumulator && mode != m6502.Implied
		if memOperand {
			if a, ok := operandBase(s.operand, u.prog.Symbols); ok && a >= 0 && a <= 0xFFFF && (mode == m6502.Absolute || mode == m6502.ZeroPage || mode == m6502.AbsoluteX || mode == m6502.AbsoluteY || mode == m6502.ZeroPageX || mode == m6502.ZeroPageY) {
				f.access[a] = true
				if storeMnemonics[s.mn] || rmwMnemonics[s.mn] {
					f.wrote[a] = true
				}
			}
		}
		modifies := func(reg int) {
			if f.mod[reg] < 0 {
				f.mod[reg] = pos
			}
		}
		save := func(reg int) {
			if f.mod[reg] < 0 {
				f.saved[reg] = true
			}
		}
		restore := func(reg int) {
			if f.mod[reg] >= 0 {
				f.restore[reg] = true
			}
		}
		memLoad := memOperand && mode != m6502.Immediate
		switch s.mn {
		case "PHA":
			save(regA)
			pushedA = true
		case "STA":
			save(regA)
		case "STX":
			save(regX)
		case "STY":
			save(regY)
		case "PLA":
			f.pulls++
			modifies(regA)
			restore(regA)
			restore(regX)
			restore(regY) // a pull may restore through TAX or TAY
		case "LDA":
			if memLoad && f.mod[regA] >= 0 {
				restore(regA)
			}
			modifies(regA)
		case "LDX":
			if memLoad && f.mod[regX] >= 0 {
				restore(regX)
			}
			modifies(regX)
		case "LDY":
			if memLoad && f.mod[regY] >= 0 {
				restore(regY)
			}
			modifies(regY)
		case "AND", "ORA", "EOR", "ADC", "SBC":
			modifies(regA)
		case "TXA":
			if f.mod[regX] < 0 && pos+1 < len(r.instrs) && u.lines[r.instrs[pos+1]].mn == "PHA" {
				f.saved[regX] = true
			}
			modifies(regA)
		case "TYA":
			if f.mod[regY] < 0 && pos+1 < len(r.instrs) && u.lines[r.instrs[pos+1]].mn == "PHA" {
				f.saved[regY] = true
			}
			modifies(regA)
		case "TAX":
			modifies(regX)
			restore(regX)
		case "TAY":
			modifies(regY)
			restore(regY)
		case "TSX", "INX", "DEX":
			modifies(regX)
		case "INY", "DEY":
			modifies(regY)
		case "ASL", "LSR", "ROL", "ROR":
			if mode == m6502.Accumulator {
				modifies(regA)
			}
		case "JSR":
			t := strings.TrimSpace(s.operand)
			j, ok := u.find(t, k)
			if !ok || !simpleTarget(t) || depth >= 3 || seen[j] {
				f.unknown = true
				break
			}
			seen[j] = true
			sub, _ := u.factsOf(j, calls, depth+1, seen)
			for a := range sub.wrote {
				f.wrote[a] = true
			}
			for a := range sub.access {
				f.access[a] = true
			}
			f.unknown = f.unknown || sub.unknown
			for reg := range f.mod {
				if sub.mod[reg] >= 0 && !sub.saved[reg] {
					modifies(reg) // the call changes it for the handler
				}
			}
		}
	}
	_ = pushedA
	return f, r
}

// handlerVectors finds the routines that are installed as IRQ handlers: a
// store to $0314/$0315 (the KERNAL's hook) or $FFFE/$FFFF (the hardware
// vector) shortly after #< or #> of a label.
func (u *unit) handlerVectors() (kernal, direct map[int]bool) {
	kernal, direct = map[int]bool{}, map[int]bool{}
	nmi := map[int]bool{}
	defer func() { // an NMI handler is not an IRQ handler: the checks do not apply
		for h := range nmi {
			delete(kernal, h)
			delete(direct, h)
		}
	}()
	for i := range u.lines {
		s := &u.lines[i]
		a, ok := operandBaseOfStore(u, s)
		if !ok {
			continue
		}
		var into map[int]bool
		switch a {
		case 0x0314, 0x0315:
			into = kernal
		case 0xFFFE, 0xFFFF:
			into = direct
		case 0x0318, 0x0319, 0xFFFA, 0xFFFB:
			into = nmi
		default:
			continue
		}
		for k, seen := i-1, 0; k >= 0 && seen < 8; k-- {
			t := &u.lines[k]
			if t.kind == kNone || t.kind == kLabel && t.mn == "" {
				continue
			}
			if t.kind != kInstr {
				break
			}
			seen++
			expr, _, ok := t.immediate()
			if !ok || len(expr) < 2 || expr[0] != '<' && expr[0] != '>' {
				continue
			}
			name := strings.TrimSpace(expr[1:])
			if !simpleTarget(name) {
				continue
			}
			if j, ok := u.find(name, k); ok {
				into[j] = true
			}
		}
	}
	return kernal, direct
}

// operandBaseOfStore is the address a store instruction writes (absolute).
func operandBaseOfStore(u *unit, s *sline) (int, bool) {
	if s.kind != kInstr || s.macro || !storeMnemonics[s.mn] || !s.l.HasMode {
		return 0, false
	}
	if s.l.Mode != m6502.Absolute && s.l.Mode != m6502.ZeroPage {
		return 0, false
	}
	return operandBase(s.operand, u.prog.Symbols)
}

// checkHandlers checks the interrupt handlers the file installs.
func (u *unit) checkHandlers() {
	kernal, direct := u.handlerVectors()
	if len(kernal) == 0 && len(direct) == 0 {
		return
	}
	calls := u.jsrTargets()
	vicOn, writesCIA := false, false
	for i := range u.lines {
		if a, ok := u.writeTarget(&u.lines[i]); ok {
			if a == 0xD01A {
				vicOn = true
			}
			if a == 0xDC0D {
				writesCIA = true
			}
		}
	}
	for _, st := range u.opt.ExternalStores { // the other files of the target
		if a, ok := operandBase(st, u.prog.Symbols); ok && a == 0xDC0D {
			writesCIA = true
		}
	}
	handle := func(h int, isKernal bool) {
		s := &u.lines[h]
		if s.macro {
			return
		}
		name := s.label
		fs, r := u.factsOf(h, calls, 0, map[int]bool{h: true})
		if !r.ok || r.end < 0 {
			return
		}
		lc0 := 0
		lc1 := len(name)
		if s.l.Label != nil {
			lc0 = s.l.Label.Start
			lc1 = lc0 + len(name)
		}
		exit := &u.lines[r.end]
		if vicOn && !fs.wrote[0xD019] && !fs.unknown {
			f := mk(h, lc0, lc1, Warning, CodeIRQAckVIC, "mc_irq_ack_vic", "mc_why_irq_ack", "", name)
			f.Addr = 0xD019
			at := u.at(r.end, exit.mnCol)
			f.Fixes = []Fix{newFix("mc_fix_ack_vic", []Edit{{Start: at, End: at,
				Text: u.styled(r.end, "asl") + " $d019" + exit.eol + u.indentOf(r.end)}})}
			u.add(f)
		}
		if !isKernal && !fs.access[0xDC0D] && !fs.wrote[0xD019] && !writesCIA && !fs.unknown && len(r.instrs) > 1 { // a lone RTI has nothing to acknowledge
			f := mk(h, lc0, lc1, Warning, CodeIRQAckCIA, "mc_irq_ack_cia", "mc_why_irq_ack", "", name)
			f.Addr = 0xDC0D
			u.add(f)
		}
		if isKernal && r.term == "RTI" && fs.pulls < 3 {
			f := mk(r.end, exit.mnCol, exit.mnCol+3, Warning, CodeIRQRTI, "mc_irq_rti", "mc_why_irq_rti", "", name)
			f.Fixes = []Fix{newFix("mc_fix_ea81", []Edit{{Start: u.at(r.end, exit.mnCol), End: u.at(r.end, exit.mnCol+3),
				Text: u.styled(r.end, "jmp") + " $ea81"}})}
			u.add(f)
		}
		if !isKernal && r.term == "RTI" && !fs.unknown {
			var bad []string
			for reg := range fs.mod {
				if fs.mod[reg] >= 0 && (!fs.saved[reg] || !fs.restore[reg]) {
					bad = append(bad, regNames[reg])
				}
			}
			if len(bad) > 0 {
				u.add(mk(h, lc0, lc1, Warning, CodeIRQSave, "mc_irq_save", "mc_why_irq_save", "", name, strings.Join(bad, ", ")))
			}
		}
	}
	var hs []int
	for h := range kernal {
		hs = append(hs, h)
	}
	sort.Ints(hs)
	for _, h := range hs {
		handle(h, true)
	}
	hs = hs[:0]
	for h := range direct {
		if !kernal[h] {
			hs = append(hs, h)
		}
	}
	sort.Ints(hs)
	for _, h := range hs {
		handle(h, false)
	}
}

// ---- self-modifying code, segments, undocumented opcodes ----

// checkSMC finds a store at label+k that is not an operand byte of the
// instruction at the label.
func (u *unit) checkSMC() {
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || s.illegal || !storeMnemonics[s.mn] && !rmwMnemonics[s.mn] {
			continue
		}
		o := s.operand
		if n := len(o); n > 2 && o[n-2] == ',' {
			o = o[:n-2]
		}
		p := strings.LastIndexByte(o, '+')
		if p <= 0 {
			continue
		}
		name := strings.TrimSpace(o[:p])
		if !simpleTarget(name) || allSign(name) {
			continue
		}
		k, ok := asm.Value(strings.TrimSpace(o[p+1:]), u.prog.Symbols)
		if !ok || k < 0 {
			continue
		}
		j, ok := u.find(name, i)
		if !ok {
			continue
		}
		// the instruction the label stands at: on its line, or the next one
		t := -1
		for q := j; q < len(u.lines) && q < j+4; q++ {
			switch u.lines[q].kind {
			case kInstr:
				t = q
			case kNone, kLabel:
				continue
			}
			break
		}
		if t < 0 {
			continue
		}
		size := exactSize(u.opt.CPU, &u.lines[t], u.prog.Symbols)
		if size == 0 || k > 0 && k < size {
			continue
		}
		u.add(mk(i, s.opCol, s.opCol+len(s.operand), Info, CodeSMC, "mc_smc", "mc_why_smc", "", s.mn, strconv.Itoa(k), name))
	}
}

// exactSize is the size of an instruction line when it is certain, else 0.
func exactSize(cpu m6502.Variant, s *sline, syms map[string]int) int {
	if s.illegal || !s.l.HasMode {
		return 0
	}
	switch s.l.Mode {
	case m6502.Implied, m6502.Accumulator:
		return 1
	case m6502.Immediate, m6502.IndirectX, m6502.IndirectY, m6502.Relative, m6502.IndirectZP:
		return 2
	case m6502.Indirect, m6502.IndirectAbsX, m6502.ZeroPageRelative:
		return 3
	case m6502.ZeroPage, m6502.ZeroPageX, m6502.ZeroPageY, m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY:
		in, ok := asm.LookupCPU(cpu, s.mn)
		if !ok {
			return 0
		}
		zp := map[m6502.Mode]m6502.Mode{m6502.Absolute: m6502.ZeroPage, m6502.AbsoluteX: m6502.ZeroPageX, m6502.AbsoluteY: m6502.ZeroPageY}[s.l.Mode]
		if zp == 0 && s.l.Mode != m6502.Absolute {
			return 2 // the mode is a zero page one already
		}
		if _, has := in.ModeOf(zp); !has {
			return 3
		}
		if v, ok := operandBase(s.operand, syms); ok {
			if v < 0x100 {
				return 2
			}
			return 3
		}
	}
	return 0
}

// originValue is the address a line that sets the program counter gives.
func (u *unit) originValue(i int) (int, bool) {
	s := &u.lines[i]
	l := s.l
	var raw string
	switch {
	case l.Directive != nil && l.Directive.Text == "*=":
		if k := strings.IndexByte(s.code, '='); k >= 0 {
			raw = s.code[k+1:]
		}
	case l.Directive != nil && dirName(l.Directive.Text) == "org":
		raw = l.Args
	case l.Constant != nil && strings.EqualFold(l.Constant[0], ".pc"):
		raw = l.Constant[1]
	default:
		if w := strings.ToLower(firstWordAfterLabel(s)); w == "org" {
			if k := strings.Index(strings.ToLower(s.code), "org"); k >= 0 {
				raw = s.code[k+3:]
			}
		}
	}
	if k := strings.IndexByte(raw, '"'); k >= 0 {
		raw = raw[:k]
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	return asm.Value(raw, u.prog.Symbols)
}

// checkSegments finds code placed under the BASIC ROM or the I/O area, or
// running into them.
func (u *unit) checkSegments() {
	if u.opt.ROM {
		return
	}
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kOrigin || s.macro || s.cond > 0 {
			continue
		}
		a, ok := u.originValue(i)
		if !ok || a < 0 || a > 0xFFFF {
			continue
		}
		next := len(u.lines)
		for j := i + 1; j < len(u.lines); j++ {
			if u.lines[j].kind == kOrigin {
				next = j
				break
			}
		}
		end := a + u.pre[next] - u.pre[i+1]
		c0, c1 := 0, len(s.code)
		switch {
		case a >= 0xA000 && a < 0xC000:
			u.add(mk(i, c0, c1, Info, CodeSegment, "mc_segment_basic", "mc_why_segment", "", hex4(a)))
		case a >= 0xD000 && a < 0xE000:
			u.add(mk(i, c0, c1, Warning, CodeSegment, "mc_segment_io", "mc_why_segment", "", hex4(a)))
		case a >= 0xE000:
			u.add(mk(i, c0, c1, Info, CodeSegment, "mc_segment_kernal", "mc_why_segment", "", hex4(a)))
		case a < 0xA000 && end > 0xA000:
			u.add(mk(i, c0, c1, Warning, CodeSegment, "mc_segment_cross", "mc_why_segment", "", hex4(a), hex4(end), "BASIC ROM ($A000)"))
		case a >= 0xC000 && end > 0xD000:
			u.add(mk(i, c0, c1, Warning, CodeSegment, "mc_segment_cross", "mc_why_segment", "", hex4(a), hex4(end), "I/O area ($D000)"))
		}
	}
}

// checkIllegal finds undocumented opcodes the assembler does not take in its
// default mode.
func (u *unit) checkIllegal() {
	if !u.opt.Complete || u.opt.IllegalOK {
		return
	}
	directive := ""
	allowed := true
	switch u.opt.Dialect {
	case ACME:
		allowed = u.hasDirective("cpu", "6510")
		directive = "!cpu 6510"
	case Tass64:
		allowed = u.hasDirective("cpu", "6502i")
		directive = `.cpu "6502i"`
	case CA65:
		allowed = u.hasDirective("setcpu", "6502x")
		directive = `.setcpu "6502X"`
	case KickAss:
		allowed = !u.hasDirective("cpu", "noillegals")
	default:
		return
	}
	if allowed {
		return
	}
	n := 0
	for i := range u.lines {
		s := &u.lines[i]
		if !s.illegal || s.macro {
			continue
		}
		if n++; n > 20 {
			return
		}
		f := mk(i, s.mnCol, s.mnCol+len(s.mn), Error, CodeIllegal, "mc_illegal", "mc_why_illegal", "", s.mn, u.opt.Dialect.String())
		if directive != "" {
			eol := "\n"
			if len(u.lines) > 0 && u.lines[0].eol != "" {
				eol = u.lines[0].eol
			}
			f.Fixes = []Fix{newFix("mc_fix_cpu", []Edit{{Start: 0, End: 0, Text: directive + eol}}, directive)}
		}
		u.add(f)
	}
}

// hasDirective reports a directive (without its . or !) whose arguments
// contain a word, in any case.
func (u *unit) hasDirective(name, arg string) bool {
	for i := range u.lines {
		l := u.lines[i].l
		if l.Directive != nil && dirName(l.Directive.Text) == name && strings.Contains(strings.ToLower(l.Args), arg) {
			return true
		}
	}
	return false
}

// originText is the line that sets the start address in the syntax of an
// assembler; "" for the assemblers whose programs need none or where a
// line at the top is not the way (ca65 takes the address from its linker
// configuration, DASM wants PROCESSOR first).
func originText(d Dialect) string {
	switch d {
	case Generic, ACME:
		return "*= $c000"
	case Tass64, KickAss:
		return "* = $c000"
	}
	return ""
}

// checkOrigin finds a program whose first instruction or byte comes before
// any start address, and offers the address line at the top.
func (u *unit) checkOrigin() {
	// a file of a target of several files may be included after the
	// address is set by another one: only a lone file is judged
	if !u.opt.Complete || len(u.opt.External) > 0 || u.opt.IllegalOK {
		return
	}
	text := originText(u.opt.Dialect)
	if text == "" {
		return
	}
	first := -1
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind == kOrigin || s.macro || includeOf(s) != "" {
			return
		}
		if w := strings.ToLower(strings.TrimLeft(firstWordAfterLabel(s), ".!#")); strings.HasPrefix(w, "basicupstart") {
			return
		}
		if first < 0 && s.cond == 0 && (s.kind == kInstr || s.kind == kData ||
			s.kind == kLabel && s.l.Label != nil && s.l.Constant == nil) {
			first = i
		}
	}
	if first < 0 || u.hasOpaqueNames() {
		return
	}
	s := &u.lines[first]
	end := len(s.code)
	c0 := len(s.code) - len(strings.TrimLeft(s.code, " \t"))
	f := mk(first, c0, end, Warning, CodeNoOrigin, "mc_no_origin", "mc_why_origin", "")
	eol := "\n"
	if u.lines[0].eol != "" {
		eol = u.lines[0].eol
	}
	f.Fixes = []Fix{newFix("mc_fix_origin", []Edit{{Start: 0, End: 0, Text: text + eol}}, text)}
	u.add(f)
}
