package zpasm

import (
	"fmt"
	"pagezero/internal/m6502"
	"pagezero/internal/plural"
)

var acmeDirs map[string]*dirDef

func init() {
	byteDir := func(a *asm, c *dctx) int32 {
		vals, parts, ok := a.evalList(c.st)
		if ok {
			a.emitValues(c.st, vals, parts, 1, -128, 255, "a byte")
		}
		return c.i + 1
	}
	wordDir := func(a *asm, c *dctx) int32 {
		vals, parts, ok := a.evalList(c.st)
		if ok {
			a.emitValues(c.st, vals, parts, 2, -32768, 65535, "a word")
		}
		return c.i + 1
	}
	d24 := func(a *asm, c *dctx) int32 {
		vals, parts, ok := a.evalList(c.st)
		if ok {
			a.emitValues(c.st, vals, parts, 3, -(1 << 23), 1<<24-1, "24 bits")
		}
		return c.i + 1
	}
	d32 := func(a *asm, c *dctx) int32 {
		vals, parts, ok := a.evalList(c.st)
		if ok {
			a.emitValues(c.st, vals, parts, 4, -(1 << 31), 1<<32-1, "32 bits")
		}
		return c.i + 1
	}
	be := func(w int) func(a *asm, c *dctx) int32 {
		return func(a *asm, c *dctx) int32 {
			vals, parts, ok := a.evalList(c.st)
			if ok {
				a.emitBE(c.st, vals, parts, w)
			}
			return c.i + 1
		}
	}
	text := func(mode int) func(a *asm, c *dctx) int32 {
		return func(a *asm, c *dctx) int32 {
			vals, parts, ok := a.evalList(c.st)
			if ok {
				a.textItems(c.st, vals, parts, mode, false, false, false)
			}
			return c.i + 1
		}
	}
	noop := func(a *asm, c *dctx) int32 { return c.i + 1 }
	no := func(why string) *dirDef { return &dirDef{unsupported: why} }

	acmeDirs = map[string]*dirDef{
		"!byte": {fn: byteDir}, "!by": {fn: byteDir}, "!8": {fn: byteDir},
		"!word": {fn: wordDir}, "!wo": {fn: wordDir}, "!16": {fn: wordDir},
		"!24": {fn: d24}, "!32": {fn: d32},
		"!be16": {fn: be(2)}, "!be24": {fn: be(3)}, "!be32": {fn: be(4)},
		"!le16": {fn: wordDir}, "!le24": {fn: d24}, "!le32": {fn: d32},
		"!text": {fn: text(encRaw)}, "!tx": {fn: text(encRaw)}, "!raw": {fn: text(encRaw)},
		"!pet": {fn: text(encPet)}, "!scr": {fn: text(encScr)},
		"!fill": {fn: acmeFill}, "!fi": {fn: acmeFill},
		"!align":  {fn: acmeAlign},
		"!binary": {fn: acmeBinary}, "!bin": {fn: acmeBinary},
		"!source": {fn: acmeSource}, "!src": {fn: acmeSource},
		"!to": {fn: noop}, "!sl": {fn: noop}, "!symbollist": {fn: noop},
		"!cpu":  {fn: acmeCPU},
		"!zone": {fn: acmeZone, ownsLabel: true}, "!zn": {fn: acmeZone, ownsLabel: true},
		"!if":     {fn: acmeIf},
		"!ifdef":  {fn: acmeIfdef},
		"!ifndef": {fn: acmeIfdef},
		"!for":    {fn: acmeFor},
		"!do":     {fn: acmeDo},
		"!set":    {fn: acmeSet, ownsLabel: true},
		"!addr":   {fn: acmeSet, ownsLabel: true}, "!address": {fn: acmeSet, ownsLabel: true},
		"!macro":    {fn: acmeMacro, ownsLabel: true},
		"!pseudopc": {fn: acmePseudoPC},
		"!realpc":   {fn: noop},
		"!initmem":  {fn: acmeInitmem},
		"!warn":     {fn: acmeMessage}, "!error": {fn: acmeMessage}, "!serious": {fn: acmeMessage},
		"!eof":     {fn: func(a *asm, c *dctx) int32 { return int32(len(c.stmts)) }},
		"!hex":     {fn: acmeHex},
		"!convtab": no("character conversion tables are not available; use !pet, !scr or !raw"),
		"!ct":      no("character conversion tables are not available; use !pet, !scr or !raw"),
		"!scrxor":  no("use !scr and calculate the xor yourself"),
		"!al":      no("65816 registers are not supported"), "!as": no("65816 registers are not supported"),
		"!rl": no("65816 registers are not supported"), "!rs": no("65816 registers are not supported"),
		"!ignore":    no("use !if 0 { ... }"),
		"!endoffile": no("use !eof"),
		"!svl":       {fn: noop}, "!sal": {fn: noop},
		"!trace": no("tracing is not available"),
		"!cbm":   no("character conversion tables are not available"),
	}
}

func acmeFill(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if len(parts) == 0 || len(parts[0]) == 0 || len(parts) > 2 {
		a.errTok(st.OpTok, "usage: !fill amount [, value]")
		return c.i + 1
	}
	nv, ok := a.evalInt(parts[0], st.OpTok)
	if !ok {
		return c.i + 1
	}
	fill := a.fillByteOf(0)
	if len(parts) == 2 {
		v, ok := a.evalInt(parts[1], st.OpTok)
		if !ok {
			return c.i + 1
		}
		fill = byte(v.i)
	}
	if nv.i < 0 || nv.i > 0x10000 {
		if !nv.unk {
			a.errTok(&parts[0][0], "the amount is out of range")
		}
		return c.i + 1
	}
	if nv.unk {
		return c.i + 1
	}
	buf := make([]byte, nv.i)
	for i := range buf {
		buf[i] = fill
	}
	a.emit(st, ItemData, buf, nil)
	return c.i + 1
}

func (a *asm) fillByteOf(def byte) byte { return def }

func acmeAlign(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if len(parts) < 2 || len(parts) > 3 {
		a.errTok(st.OpTok, "usage: !align andvalue, equalvalue [, fillvalue]")
		return c.i + 1
	}
	and, ok1 := a.evalInt(parts[0], st.OpTok)
	eq, ok2 := a.evalInt(parts[1], st.OpTok)
	if !ok1 || !ok2 {
		return c.i + 1
	}
	fill := byte(0xea)
	if len(parts) == 3 {
		v, ok := a.evalInt(parts[2], st.OpTok)
		if !ok {
			return c.i + 1
		}
		fill = byte(v.i)
	}
	if !a.pcSet {
		a.errTok(st.OpTok, "no program counter defined: use *= first")
		return c.i + 1
	}
	n := 0
	for n <= 0x10000 && int64(a.pc+n)&and.i != eq.i {
		n++
	}
	if n > 0x10000 {
		if !and.unk && !eq.unk {
			a.errTok(st.OpTok, "the alignment can never be reached")
		}
		return c.i + 1
	}
	if n > 0 {
		buf := make([]byte, n)
		for i := range buf {
			buf[i] = fill
		}
		a.emit(st, ItemData, buf, nil)
	}
	return c.i + 1
}

func acmeBinary(a *asm, c *dctx) int32 {
	st := c.st
	parts := splitArgs(st.Args)
	if len(parts) == 0 || len(parts[0]) != 1 || len(parts) > 3 {
		a.errTok(st.OpTok, "usage: !binary \"file\" [, size [, skip]]")
		return c.i + 1
	}
	var size, skip []Token
	if len(parts) > 1 {
		size = parts[1]
	}
	if len(parts) > 2 {
		skip = parts[2]
	}
	a.binaryFile(st, &parts[0][0], size, skip)
	return c.i + 1
}

func acmeSource(a *asm, c *dctx) int32 {
	st := c.st
	if len(st.Args) != 1 {
		a.errTok(st.OpTok, "usage: !source \"file\"")
		return c.i + 1
	}
	a.includeFile(st, &st.Args[0])
	return c.i + 1
}

func acmeCPU(a *asm, c *dctx) int32 {
	st := c.st
	// "65c02" lexes as a number and a word: join tokens that touch.
	name := ""
	for i := range st.Args {
		t := &st.Args[i]
		if t.Kind != tIdent && t.Kind != tNum || i > 0 && t.Flags&fSpace != 0 {
			name = ""
			break
		}
		name += t.Text
	}
	if name == "" {
		a.errTok(st.OpTok, "usage: !cpu 6502 (or 6510, 65c02, w65c02, m65)")
		return c.i + 1
	}
	if v, ok := m6502.ParseCPU(name); ok {
		a.cpu = v
	} else {
		a.errTok(&st.Args[0], "zpasm supports the NMOS 6502/6510 (illegal opcodes included), the 65C02, the WDC 65C02 (w65c02) and the MEGA65's 45GS02 (m65)")
	}
	return c.i + 1
}

func acmeInitmem(a *asm, c *dctx) int32 {
	v, ok := a.evalInt(c.st.Args, c.st.OpTok)
	if ok {
		a.fillByte = byte(v.i)
		a.initmem = true
	}
	return c.i + 1
}

func acmeHex(a *asm, c *dctx) int32 {
	st := c.st
	var digits []byte
	for i := range st.Args {
		t := &st.Args[i]
		switch t.Kind {
		case tNum, tIdent:
			txt := t.Text
			if len(txt) > 1 && txt[0] == '$' {
				txt = txt[1:]
			}
			for j := 0; j < len(txt); j++ {
				if !isHex(txt[j]) {
					a.errTok(t, "!hex takes hexadecimal digits only")
					return c.i + 1
				}
				digits = append(digits, txt[j])
			}
		default:
			a.errTok(t, "!hex takes hexadecimal digits only")
			return c.i + 1
		}
	}
	if len(digits)%2 != 0 {
		a.errTok(st.OpTok, "!hex needs an even number of digits")
		return c.i + 1
	}
	buf := make([]byte, len(digits)/2)
	for i := range buf {
		buf[i] = byte(hexVal(digits[2*i])<<4 | hexVal(digits[2*i+1]))
	}
	a.emit(st, ItemData, buf, nil)
	return c.i + 1
}

func acmeMessage(a *asm, c *dctx) int32 {
	st := c.st
	var msg string
	for i, p := range splitArgs(st.Args) {
		if len(p) == 0 {
			continue
		}
		v, ok := a.evalSlice(p, st.OpTok)
		if !ok {
			return c.i + 1
		}
		if i > 0 {
			msg += " "
		}
		if v.k == vStr {
			msg += v.s
		} else {
			msg += v.String()
		}
	}
	switch st.Op {
	case "!warn":
		a.warn(st, msg)
	case "!error":
		a.errStmt(st, msg)
	default:
		a.errStmt(st, msg)
		a.halt = true
	}
	return c.i + 1
}

// acmeZone: "!zone title" until the next zone, or "!zone title { ... }".
func acmeZone(a *asm, c *dctx) int32 {
	st := c.st
	if st.Open && st.End >= 0 {
		saved, savedCheap := a.scope, a.cheap
		a.scope = a.newZone()
		a.cheap = ""
		a.execStmts(c.stmts, c.i+1, st.Next)
		a.scope, a.cheap = saved, savedCheap
		return st.End + 1
	}
	a.scope = a.newZone()
	a.cheap = ""
	return c.i + 1
}

func acmeIf(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	v, ok := a.evalSlice(st.Args, st.OpTok)
	return a.ifChain(c, ok && v.truth(), true)
}

func acmeIfdef(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	if len(st.Args) != 1 || st.Args[0].Kind != tIdent {
		a.errTok(st.OpTok, "usage: "+st.Op+" symbol { ... }")
		return st.End + 1
	}
	s := a.findSymbol(st.Args[0].Text)
	_, isParam := a.frameLookup(st.Args[0].Text)
	def := isParam || s != nil && s.has
	if !isParam && (s == nil || !s.has || s.defPass != a.pass && s.defPass != 0) {
		a.fwdRefs++ // the answer can change in the next pass
	}
	if st.Op == "!ifndef" {
		def = !def
	}
	return a.ifChain(c, def, true)
}

// ifChain runs the matching branch of an if/else chain whose first branch
// has the given condition.
func (a *asm) ifChain(c *dctx, cond bool, hasElse bool) int32 {
	st := c.st
	if cond {
		a.execStmts(c.stmts, c.i+1, st.Next)
		return st.End + 1
	}
	next := &c.stmts[st.Next]
	if next.Kind == kClose && next.Else {
		a.execStmts(c.stmts, st.Next+1, next.Next)
	}
	return st.End + 1
}

func acmeSet(a *asm, c *dctx) int32 {
	st := c.st
	args := st.Args
	if len(args) < 3 || args[0].Kind != tIdent || !args[1].is("=") {
		a.errTok(st.OpTok, "usage: "+st.Op+" name = value")
		return c.i + 1
	}
	v, ok := a.evalSlice(args[2:], st.OpTok)
	if !ok {
		return c.i + 1
	}
	if a.frameSet(args[0].Text, v) {
		return c.i + 1
	}
	a.defineSymbol(&args[0], v, st.Op != "!set", st.Op == "!set")
	return c.i + 1
}

func acmeFor(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	parts := splitArgs(st.Args)
	if len(parts) < 2 || len(parts) > 3 || len(parts[0]) != 1 || parts[0][0].Kind != tIdent {
		a.errTok(st.OpTok, "usage: !for variable, start, end { ... }")
		return st.End + 1
	}
	var start, end Value
	var ok bool
	if len(parts) == 2 {
		start = intVal(1)
		end, ok = a.evalInt(parts[1], st.OpTok)
		a.warn(st, "old !for syntax: use !for i, 1, count")
	} else {
		start, ok = a.evalInt(parts[1], st.OpTok)
		if ok {
			end, ok = a.evalInt(parts[2], st.OpTok)
		}
	}
	if !ok || start.unk || end.unk {
		return st.End + 1
	}
	count := end.i - start.i
	step := int64(1)
	if count < 0 {
		count, step = -count, -1
	}
	if count > 1<<20 {
		a.errTok(st.OpTok, "the loop runs too often")
		return st.End + 1
	}
	if len(parts) == 2 && end.i == 0 {
		// old syntax with a count of 0 runs no iteration
		return st.End + 1
	}
	savedFrame, savedExp := a.frame, a.exp
	fr := a.pushFrame(savedFrame)
	name := parts[0][0].Text
	for it := int64(0); it <= count && !a.halt; it++ {
		fr.set(name, intVal(start.i+it*step))
		a.exp = a.newExpansion("for", name, st, int(it))
		a.execStmts(c.stmts, c.i+1, st.Next)
	}
	a.frame, a.exp = savedFrame, savedExp
	return st.End + 1
}

func acmeDo(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	if len(st.Args) < 2 || st.Args[0].Kind != tIdent {
		a.errTok(st.OpTok, "zpasm supports only !do while condition { ... } and !do until condition { ... }")
		return st.End + 1
	}
	kind := lowerASCII(st.Args[0].Text)
	if kind != "while" && kind != "until" {
		a.errTok(&st.Args[0], "zpasm supports only !do while condition { ... } and !do until condition { ... }")
		return st.End + 1
	}
	savedExp := a.exp
	for it := 0; !a.halt; it++ {
		v, ok := a.evalSlice(st.Args[1:], st.OpTok)
		if !ok || v.unk {
			break
		}
		if v.truth() != (kind == "while") {
			break
		}
		if it > 1<<20 {
			a.errTok(st.OpTok, "the loop runs too often")
			break
		}
		a.exp = a.newExpansion("while", "", st, it)
		a.execStmts(c.stmts, c.i+1, st.Next)
	}
	a.exp = savedExp
	return st.End + 1
}

func acmePseudoPC(a *asm, c *dctx) int32 {
	st := c.st
	if len(st.Args) == 0 {
		a.errTok(st.OpTok, "usage: !pseudopc address { ... }")
		return c.i + 1
	}
	parts := splitArgs(st.Args)
	v, ok := a.evalInt(parts[0], st.OpTok)
	if !ok || !st.Open || st.End < 0 {
		if ok {
			a.errTok(st.OpTok, "zpasm needs a block: !pseudopc address { ... }")
		}
		return skipBlock(c.stmts, c.i)
	}
	if !a.pcSet {
		a.errTok(st.OpTok, "no program counter defined: use *= first")
		return st.End + 1
	}
	savedPC, startPhys := a.pc, a.phys
	if v.i < 0 || v.i > 0xffff {
		a.errTok(st.OpTok, "the address must be between 0 and $ffff")
		return st.End + 1
	}
	a.pc = int(v.i)
	a.pseudo++
	a.execStmts(c.stmts, c.i+1, st.Next)
	a.pseudo--
	a.pc = savedPC + (a.phys - startPhys)
	return st.End + 1
}

func acmeMacro(a *asm, c *dctx) int32 {
	st := c.st
	if !a.needBlock(c) {
		return c.i + 1
	}
	if len(st.Args) == 0 || st.Args[0].Kind != tIdent {
		a.errTok(st.OpTok, "usage: !macro name [parameters] { ... }")
		return st.End + 1
	}
	var parts [][]Token
	parts = append(parts, st.Args[:1])
	if len(st.Args) > 1 {
		parts = append(parts, splitArgs(st.Args[1:])...)
	}
	def := &macroDef{name: parts[0][0].Text, file: st.File, stmts: c.stmts, from: c.i + 1, to: st.Next, line: int(st.Line), col: int(st.Col)}
	for _, p := range parts[1:] {
		if len(p) == 1 && p[0].Kind == tIdent {
			def.params = append(def.params, macroParam{name: p[0].Text})
		} else if len(p) == 2 && p[0].is("~") && p[1].Kind == tIdent {
			a.errTok(&p[0], "zpasm does not support call-by-reference macro parameters (~name)")
			def.params = append(def.params, macroParam{name: p[1].Text})
		} else {
			a.errTok(st.OpTok, "bad macro parameter list")
			return st.End + 1
		}
	}
	if _, dup := a.macros[def.name]; dup {
		a.errTok(&parts[0][0], "macro "+def.name+" is already defined")
		return st.End + 1
	}
	a.macros[def.name] = def
	return st.End + 1
}

// callMacro runs a macro call (ACME "+name args", 64tass "#name args").
func (a *asm) callMacro(stmts []Stmt, i int32, st *Stmt) int32 {
	def := a.macros[st.Op]
	if def == nil {
		a.errTok(st.OpTok, "macro "+st.Op+" is not defined (yet)")
		return i + 1
	}
	if a.depth >= maxExpansionDepth {
		a.errTok(st.OpTok, "macros are nested too deep")
		return i + 1
	}
	a.defineHere(st)
	if a.dialect == Tass64 {
		a.callTassMacro(def, st)
		return i + 1
	}
	var argParts [][]Token
	if len(st.Args) > 0 {
		argParts = splitArgs(st.Args)
	}
	if len(argParts) != len(def.params) {
		a.errTok(st.OpTok, fmt.Sprintf("macro %s takes %s, %d given", def.name, plural.Count(len(def.params), "argument", "arguments"), len(argParts)))
		return i + 1
	}
	vals := make([]Value, len(argParts))
	for k, p := range argParts {
		if len(p) == 0 {
			a.errTok(st.OpTok, "empty macro argument")
			return i + 1
		}
		v, ok := a.evalSlice(p, &p[0])
		if !ok {
			return i + 1
		}
		vals[k] = v
	}
	savedFrame, savedExp, savedScope, savedCheap := a.frame, a.exp, a.scope, a.cheap
	fr := &frame{}
	a.frame = fr
	for k, p := range def.params {
		fr.set(p.name, vals[k])
	}
	a.exp = a.newExpansion("macro", def.name, st, 0)
	a.scope = a.newZone()
	a.cheap = ""
	a.depth++
	saved := a.cur
	a.execStmts(def.stmts, def.from, def.to)
	a.cur = saved
	a.depth--
	a.frame, a.exp, a.scope, a.cheap = savedFrame, savedExp, savedScope, savedCheap
	return i + 1
}
