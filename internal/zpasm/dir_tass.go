package zpasm

import (
	"fmt"
	"pagezero/internal/m6502"
	"pagezero/internal/plural"
	"strings"
)

var tassDirs map[string]*dirDef

// tassDirectives lists every directive name zpasm recognises for 64tass,
// supported or not, so that an unsupported one gets a clear error.
var tassDirectives = map[string]struct{}{}

func init() {
	byteDir := func(width int, lo, hi int64, what string) func(a *asm, c *dctx) int32 {
		return func(a *asm, c *dctx) int32 {
			vals, parts, ok := a.evalList(c.st)
			if !ok {
				return c.i + 1
			}
			if width == 1 {
				// strings are expanded to bytes
				var buf []byte
				for i, v := range vals {
					switch v.k {
					case vStr:
						buf = append(buf, a.encodeString(v.s, a.encMode())...)
					default:
						n, okInt := v.toInt()
						if !okInt || !v.unk && (n < lo || n > hi) {
							a.errTok(&parts[i][0], fmt.Sprintf("value %v does not fit in %s", v, what))
						}
						buf = append(buf, byte(n))
					}
				}
				a.emit(c.st, ItemData, buf, nil)
				return c.i + 1
			}
			a.emitValues(c.st, vals, parts, width, lo, hi, what)
			return c.i + 1
		}
	}
	text := func(nul, ptext, shift bool) func(a *asm, c *dctx) int32 {
		return func(a *asm, c *dctx) int32 {
			vals, parts, ok := a.evalList(c.st)
			if ok {
				a.textItems(c.st, vals, parts, a.encMode(), nul, ptext, shift)
			}
			return c.i + 1
		}
	}
	no := func(why string) *dirDef { return &dirDef{unsupported: why} }
	tassDirs = map[string]*dirDef{
		".byte":  {fn: byteDir(1, 0, 255, "a byte")},
		".char":  {fn: byteDir(1, -128, 127, "a signed byte")},
		".word":  {fn: byteDir(2, 0, 65535, "a word")},
		".sint":  {fn: byteDir(2, -32768, 32767, "a signed word")},
		".long":  {fn: byteDir(3, 0, 1<<24-1, "24 bits")},
		".lint":  {fn: byteDir(3, -(1 << 23), 1<<23-1, "signed 24 bits")},
		".dword": {fn: byteDir(4, 0, 1<<32-1, "32 bits")},
		".dint":  {fn: byteDir(4, -(1 << 31), 1<<31-1, "signed 32 bits")},
		".text":  {fn: text(false, false, false)}, ".string": {fn: text(false, false, false)},
		".null":    {fn: text(true, false, false)},
		".ptext":   {fn: text(false, true, false)},
		".shift":   {fn: text(false, false, true)},
		".fill":    {fn: tassFill},
		".align":   {fn: tassAlign},
		".binary":  {fn: tassBinary},
		".include": {fn: tassInclude},
		".org": {fn: func(a *asm, c *dctx) int32 {
			s := *c.st
			s.Op = "*="
			a.setPC(&s)
			return c.i + 1
		}},
		".cpu":  {fn: tassCPU},
		".enc":  {fn: tassEnc},
		".end":  {fn: func(a *asm, c *dctx) int32 { return int32(len(c.stmts)) }},
		".warn": {fn: tassMessage}, ".error": {fn: tassMessage},
		".cwarn": {fn: tassMessage}, ".cerror": {fn: tassMessage},
		".if": {fn: tassIf}, ".ifne": {fn: tassIf}, ".ifeq": {fn: tassIf}, ".ifpl": {fn: tassIf}, ".ifmi": {fn: tassIf},
		".else": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }}, ".elsif": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".endif": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }}, ".fi": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".for": {fn: tassFor, ownsLabel: false}, ".rept": {fn: tassRept},
		".next": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }}, ".endfor": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".endrept": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".macro":   {fn: tassMacro, ownsLabel: true},
		".endm":    {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }}, ".endmacro": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".proc": {fn: tassProc, ownsLabel: true}, ".block": {fn: tassProc, ownsLabel: true},
		".pend": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }}, ".bend": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".endp":     {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".logical":  {fn: tassLogical},
		".here":     {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".endblock": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }}, ".endlogical": {fn: func(a *asm, c *dctx) int32 { return c.i + 1 }},
		".while": no("use .for or .rept"), ".endwhile": no("use .for or .rept"), ".wend": no("use .for or .rept"),
		".switch": no("use .if / .elsif"), ".endswitch": no("use .if / .elsif"),
		".section": no("sections are not available; use *= or .logical"), ".send": no("sections are not available"),
		".dsection": no("sections are not available"), ".virtual": no("virtual blocks are not available"),
		".endv": no("virtual blocks are not available"), ".segment": no("segments are not available"),
		".endsegment": no("segments are not available"),
		".cdef":       no("custom text encodings are not available; use .enc \"screen\" or \"none\""),
		".edef":       no("custom text encodings are not available"), ".tdef": no("custom text encodings are not available"),
		".assert": no("assertions are not available"), ".check": no("assertions are not available"),
		".databank": no("65xx banking is not supported"), ".dpage": no("65xx banking is not supported"),
		".as": no("65816 register sizes are not supported"), ".al": no("65816 register sizes are not supported"),
		".xs": no("65816 register sizes are not supported"), ".xl": no("65816 register sizes are not supported"),
		".autsiz": no("65816 register sizes are not supported"), ".mansiz": no("65816 register sizes are not supported"),
		".pron": no("listing control is not available"), ".proff": no("listing control is not available"),
		".option": no("assembler options are not available"), ".eor": no("output xor is not supported"),
		".rta": no("not supported"), ".var": no("use name := value"),
		".page": no("not supported"), ".endpage": no("not supported"),
		".goto": no("not supported"), ".lbl": no("not supported"),
		".hidemem": no("not supported"), ".from": no("not supported"),
		".nullstring": no("not supported"), ".addr": no("not supported"),
		".offs": no("not supported"), ".ifdef": no("use defined symbol checks via .if with a constant"), ".ifndef": no("not supported"),
	}
	for k := range tassDirs {
		tassDirectives[k] = struct{}{}
	}
}

func (a *asm) encMode() int {
	if a.enc == 1 {
		return encTassScreen
	}
	return encRaw
}

func tassFill(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if len(parts) == 0 || len(parts[0]) == 0 || len(parts) > 2 {
		a.errTok(st.OpTok, "usage: .fill count [, value]")
		return c.i + 1
	}
	nv, ok := a.evalInt(parts[0], st.OpTok)
	if !ok || nv.unk {
		return c.i + 1
	}
	if nv.i < 0 || nv.i > 0x10000 {
		if !nv.unk {
			a.errTok(&parts[0][0], "the amount is out of range")
		}
		return c.i + 1
	}
	if len(parts) == 1 {
		a.skipBytes(int(nv.i))
		return c.i + 1
	}
	v, ok := a.evalInt(parts[1], st.OpTok)
	if !ok {
		return c.i + 1
	}
	buf := make([]byte, nv.i)
	for i := range buf {
		buf[i] = byte(v.i)
	}
	a.emit(st, ItemData, buf, nil)
	return c.i + 1
}

func tassAlign(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if len(parts) == 0 || len(parts) > 2 {
		a.errTok(st.OpTok, "usage: .align boundary [, fill]")
		return c.i + 1
	}
	b, ok := a.evalInt(parts[0], st.OpTok)
	if !ok || b.unk {
		return c.i + 1
	}
	if b.i <= 0 || b.i > 0x10000 {
		a.errTok(&parts[0][0], "the alignment must be between 1 and $10000")
		return c.i + 1
	}
	if !a.pcSet {
		a.errTok(st.OpTok, "no program counter defined: use *= first")
		return c.i + 1
	}
	n := int((b.i - int64(a.pc)%b.i) % b.i)
	if n == 0 {
		return c.i + 1
	}
	if len(parts) == 1 {
		a.skipBytes(n)
		return c.i + 1
	}
	v, ok := a.evalInt(parts[1], st.OpTok)
	if !ok {
		return c.i + 1
	}
	buf := make([]byte, n)
	for i := range buf {
		buf[i] = byte(v.i)
	}
	a.emit(st, ItemData, buf, nil)
	return c.i + 1
}

func tassBinary(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if len(parts) == 0 || len(parts[0]) != 1 || len(parts) > 3 {
		a.errTok(st.OpTok, "usage: .binary \"file\" [, skip [, length]]")
		return c.i + 1
	}
	var size, skip []Token
	if len(parts) > 1 {
		skip = parts[1]
	}
	if len(parts) > 2 {
		size = parts[2]
	}
	a.binaryFile(st, &parts[0][0], size, skip)
	return c.i + 1
}

func tassInclude(a *asm, c *dctx) int32 {
	st := c.st
	if len(st.Args) != 1 {
		a.errTok(st.OpTok, "usage: .include \"file\"")
		return c.i + 1
	}
	a.includeFile(st, &st.Args[0])
	return c.i + 1
}

func tassCPU(a *asm, c *dctx) int32 {
	st := c.st
	if len(st.Args) != 1 || st.Args[0].Kind != tStr {
		a.errTok(st.OpTok, "usage: .cpu \"6502\"")
		return c.i + 1
	}
	switch v, ok := m6502.ParseCPU(st.Args[0].Text); {
	case !ok:
		a.errTok(&st.Args[0], "zpasm supports the NMOS 6502/6510 (illegal opcodes included), the 65C02 and the WDC 65C02 (w65c02)")
	case strings.EqualFold(st.Args[0].Text, "default"):
		a.cpu = a.opt.CPU // the CPU of the command line, the machine's
	default:
		a.cpu = v
	}
	return c.i + 1
}

func tassEnc(a *asm, c *dctx) int32 {
	st := c.st
	if len(st.Args) != 1 || st.Args[0].Kind != tStr {
		a.errTok(st.OpTok, "usage: .enc \"none\" or .enc \"screen\"")
		return c.i + 1
	}
	switch strings.ToLower(st.Args[0].Text) {
	case "none":
		a.enc = 0
	case "screen":
		a.enc = 1
	default:
		a.errTok(&st.Args[0], "unsupported text encoding; use \"none\" or \"screen\"")
	}
	return c.i + 1
}

func tassMessage(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if st.Op == ".cwarn" || st.Op == ".cerror" {
		if len(parts) < 1 || len(parts[0]) == 0 {
			a.errTok(st.OpTok, "usage: "+st.Op+" condition, message")
			return c.i + 1
		}
		v, ok := a.evalSlice(parts[0], st.OpTok)
		if !ok || !v.truth() {
			return c.i + 1
		}
		parts = parts[1:]
	}
	var msg []string
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		v, ok := a.evalSlice(p, st.OpTok)
		if !ok {
			return c.i + 1
		}
		if v.k == vStr {
			msg = append(msg, v.s)
		} else {
			msg = append(msg, v.String())
		}
	}
	text := strings.Join(msg, " ")
	if st.Op == ".warn" || st.Op == ".cwarn" {
		a.warn(st, text)
	} else {
		a.errStmt(st, text)
	}
	return c.i + 1
}

func tassIf(a *asm, c *dctx) int32 {
	if !a.needBlock(c) {
		return c.i + 1
	}
	st := c.st
	cond := a.tassCond(st)
	for {
		if cond {
			a.execStmts(c.stmts, c.i+1, st.Next)
			return st.End + 1
		}
		n := &c.stmts[st.Next]
		if n.Kind != kDir || !tassMids[n.Op] {
			return st.End + 1
		}
		switch n.Op {
		case ".else":
			a.cur = n
			a.execStmts(c.stmts, st.Next+1, n.Next)
			return st.End + 1
		default: // .elsif
			a.cur = n
			cond = a.tassCond(n)
		}
		c = &dctx{c.stmts, st.Next, n}
		st = n
	}
}

func (a *asm) tassCond(st *Stmt) bool {
	if len(st.Args) == 0 {
		a.errTok(st.OpTok, st.Op+" needs a condition")
		return false
	}
	v, ok := a.evalSlice(st.Args, st.OpTok)
	if !ok {
		return false
	}
	switch st.Op {
	case ".ifeq":
		return !v.truth()
	case ".ifpl":
		return v.float() >= 0
	case ".ifmi":
		return v.float() < 0
	}
	return v.truth()
}

func tassRept(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	n, ok := a.evalInt(st.Args, st.OpTok)
	if !ok || n.unk {
		return st.End + 1
	}
	if n.i < 0 || n.i > 1<<20 {
		a.errTok(st.OpTok, "the repeat count is out of range")
		return st.End + 1
	}
	savedExp := a.exp
	for it := int64(0); it < n.i && !a.halt; it++ {
		a.exp = a.newExpansion("rept", "", st, int(it))
		a.execStmts(c.stmts, c.i+1, st.Next)
	}
	a.exp = savedExp
	return st.End + 1
}

func tassFor(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	parts := splitArgs(st.Args)
	if len(parts) != 3 || len(parts[0]) < 3 || parts[0][0].Kind != tIdent || !(parts[0][1].is("=") || parts[0][1].is(":=")) ||
		len(parts[2]) < 3 || parts[2][0].Kind != tIdent {
		a.errTok(st.OpTok, "usage: .for i = 0, i < 8, i += 1")
		return st.End + 1
	}
	name := parts[0][0].Text
	init, ok := a.evalSlice(parts[0][2:], st.OpTok)
	if !ok || init.unk {
		return st.End + 1
	}
	savedFrame, savedExp := a.frame, a.exp
	fr := a.pushFrame(savedFrame)
	fr.set(name, init)
	for it := 0; !a.halt; it++ {
		cv, ok := a.evalSlice(parts[1], st.OpTok)
		if !ok || !cv.truth() {
			break
		}
		if it > 1<<20 {
			a.errTok(st.OpTok, "the loop runs too often")
			break
		}
		a.exp = a.newExpansion("for", name, st, it)
		a.execStmts(c.stmts, c.i+1, st.Next)
		a.cur = st
		// update
		u := parts[2]
		if u[0].Text != name && !a.frameHas(u[0].Text) {
			a.errTok(&u[0], "the loop update must change a loop variable")
			break
		}
		uv, ok := a.evalSlice(u[2:], st.OpTok)
		if !ok {
			break
		}
		if u[1].Text != "=" && u[1].Text != ":=" {
			old, _ := a.frameLookup(u[0].Text)
			op := u[1].Text[:len(u[1].Text)-1]
			e := &ev{a: a, toks: u, at: st.OpTok}
			uv = a.binary(e, &u[1], binName(op), old, uv)
			if e.bad {
				break
			}
		}
		a.frameSet(u[0].Text, uv)
	}
	a.frame, a.exp = savedFrame, savedExp
	return st.End + 1
}

func (a *asm) frameHas(name string) bool {
	_, ok := a.frameLookup(name)
	return ok
}

// tassProc runs .proc / .block: a named or anonymous scope.
func tassProc(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	var nameTok *Token
	switch {
	case st.Label != nil && st.Anon == 0:
		nameTok = st.Label
	case len(st.Args) == 1 && st.Args[0].Kind == tIdent:
		nameTok = &st.Args[0]
	case len(st.Args) > 0:
		a.errTok(st.OpTok, "usage: .proc name  or  name .proc")
		return st.End + 1
	}
	var sc *scope
	if nameTok != nil {
		if !a.pcSet {
			a.errTok(nameTok, "no program counter defined: use *= first")
			return st.End + 1
		}
		a.defineSymbol(nameTok, intVal(int64(a.pc)), true, false)
		sc = a.scope.kid(nameTok.Text, nameTok.Text)
	} else {
		if st.Label != nil {
			a.defineHere(st)
		}
		sc = a.anonChild()
	}
	saved, savedCheap := a.scope, a.cheap
	a.scope, a.cheap = sc, ""
	a.execStmts(c.stmts, c.i+1, st.Next)
	a.scope, a.cheap = saved, savedCheap
	return st.End + 1
}

func tassLogical(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	v, ok := a.evalInt(st.Args, st.OpTok)
	if !ok || v.unk {
		return st.End + 1
	}
	if !a.pcSet {
		a.errTok(st.OpTok, "no program counter defined: use *= first")
		return st.End + 1
	}
	if v.i < 0 || v.i > 0xffff {
		a.errTok(st.OpTok, "the address must be between 0 and $ffff")
		return st.End + 1
	}
	savedPC, startPhys := a.pc, a.phys
	a.pc = int(v.i)
	a.pseudo++
	a.execStmts(c.stmts, c.i+1, st.Next)
	a.pseudo--
	a.pc = savedPC + (a.phys - startPhys)
	return st.End + 1
}

// tassMacro defines a macro: "name .macro p1, p2=default" or ".macro name p1".
func tassMacro(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	var name string
	args := st.Args
	switch {
	case st.Label != nil:
		name = st.Label.Text
	case len(args) > 0 && args[0].Kind == tIdent:
		name = args[0].Text
		args = args[1:]
		if len(args) > 0 && args[0].is(",") {
			args = args[1:]
		}
	default:
		a.errTok(st.OpTok, "usage: name .macro parameters")
		return st.End + 1
	}
	def := &macroDef{name: name, file: st.File, stmts: c.stmts, from: c.i + 1, to: st.Next, line: int(st.Line), col: int(st.Col)}
	if len(args) > 0 {
		for _, p := range splitArgs(args) {
			if len(p) == 0 || p[0].Kind != tIdent {
				a.errTok(st.OpTok, "bad macro parameter list")
				return st.End + 1
			}
			mp := macroParam{name: p[0].Text}
			if len(p) > 2 && p[1].is("=") {
				mp.def, mp.has = p[2:], true
			} else if len(p) != 1 {
				a.errTok(&p[1], "bad macro parameter")
				return st.End + 1
			}
			def.params = append(def.params, mp)
		}
	}
	if _, dup := a.macros[name]; dup {
		a.errTok(st.OpTok, "macro "+name+" is already defined")
		return st.End + 1
	}
	a.macros[name] = def
	return st.End + 1
}

// callTassMacro expands a macro textually and runs the result.
func (a *asm) callTassMacro(def *macroDef, st *Stmt) {
	var argParts [][]Token
	if len(st.Args) > 0 {
		argParts = splitArgs(st.Args)
	}
	if len(argParts) > len(def.params) && len(argParts) > 9 {
		a.errTok(st.OpTok, fmt.Sprintf("macro %s takes at most %s, %d given", def.name, plural.Count(len(def.params), "argument", "arguments"), len(argParts)))
		return
	}
	binds := make(map[string][]Token, len(def.params)+len(argParts)+1)
	for k, p := range argParts {
		if len(p) > 0 {
			binds[itoa(k+1)] = p
		}
	}
	for k, p := range def.params {
		switch {
		case k < len(argParts) && len(argParts[k]) > 0:
			binds[p.name] = argParts[k]
		case p.has:
			binds[p.name] = p.def
		default:
			a.errTok(st.OpTok, fmt.Sprintf("macro %s needs a value for parameter %s", def.name, p.name))
			return
		}
		binds[itoa(k+1)] = binds[p.name]
	}
	id := a.unique()
	tmp := &srcFile{path: def.file.path, dir: def.file.dir}
	tmp.stmts = make([]Stmt, 0, int(def.to-def.from)+1)
	for k := def.from; k < def.to; k++ {
		bs := &def.stmts[k]
		if bs.tn == 0 {
			continue
		}
		toks := substitute(bs.tokens(), binds, id)
		tmp.addStmt(toks, true, Tass64)
	}
	matchBlocks(tmp, tmp.stmts, Tass64)
	for _, e := range tmp.errs {
		a.diag(e.Severity, e.File, e.Line, e.Col, e.Message)
	}
	exp := a.newExpansion("macro", def.name, st, 0)
	savedExp, savedScope, savedCheap, savedFrame := a.exp, a.scope, a.cheap, a.frame
	a.exp = exp
	a.scope = a.anonChild()
	a.cheap = ""
	a.depth++
	saved := a.cur
	a.execStmts(tmp.stmts, 0, int32(len(tmp.stmts)))
	a.cur = saved
	a.depth--
	a.exp, a.scope, a.cheap, a.frame = savedExp, savedScope, savedCheap, savedFrame
}

// substitute replaces \1, \name and \@ in a statement's tokens.
func substitute(toks []Token, binds map[string][]Token, id int) []Token {
	out := make([]Token, 0, len(toks)+4)
	glue := false // the previous token came from a substitution
	for i := range toks {
		t := toks[i]
		if t.Kind == tMacroArg {
			var rep []Token
			if t.Text == "@" {
				rep = []Token{{Kind: tNum, Num: int64(id), Text: itoa(id)}}
			} else if b, ok := binds[t.Text]; ok {
				rep = b
			} else {
				rep = []Token{{Kind: tBad, Text: "\\" + t.Text}}
			}
			for k := range rep {
				r := rep[k]
				r.Line, r.Col = t.Line, t.Col
				if k == 0 {
					r.Flags = r.Flags&^(fSpace|fBOL) | t.Flags&(fSpace|fBOL)
					if n := len(out); n > 0 && t.Flags&fSpace == 0 && pasteable(&out[n-1]) && pasteable(&r) {
						out[n-1].Text += r.Text
						out[n-1].Kind = tIdent
						continue
					}
				} else {
					r.Flags &^= fBOL
				}
				out = append(out, r)
			}
			glue = true
			continue
		}
		if glue && t.Flags&fSpace == 0 && len(out) > 0 && pasteable(&out[len(out)-1]) && pasteable(&t) {
			out[len(out)-1].Text += t.Text
			out[len(out)-1].Kind = tIdent
			continue
		}
		glue = false
		out = append(out, t)
	}
	return out
}

func pasteable(t *Token) bool { return t.Kind == tIdent || t.Kind == tNum }
