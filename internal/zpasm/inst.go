package zpasm

import (
	"strconv"
	"strings"

	"pagezero/internal/m6502"
)

// mnInfo is what an assembler knows about one mnemonic: the opcode for
// every addressing mode (-1 when the mode does not exist).
type mnInfo struct {
	name string
	// modes holds the opcode, and for a 45GS02 prefixed instruction the
	// prefix (m6502.PrefixFlat, ...) shifted left by 8.
	modes [m6502.NumModes]int16
}

// mnTable holds the NMOS 6502's mnemonics, mnTable65C02 the 65C02's (the
// WDC bit instructions included; instr checks them against the CPU),
// mnTable45 the 45GS02's (ACME's names for its "m65" CPU).
var (
	mnTable      = map[string]*mnInfo{}
	mnTable65C02 = map[string]*mnInfo{}
	mnTable45    = map[string]*mnInfo{}
)

func init() {
	add := func(o *m6502.Opcode) {
		n := strings.ToLower(o.Mnemonic)
		m := mnTable45[n]
		if m == nil {
			m = &mnInfo{name: o.Mnemonic}
			for i := range m.modes {
				m.modes[i] = -1
			}
			mnTable45[n] = m
		}
		if m.modes[o.Mode] < 0 {
			m.modes[o.Mode] = int16(o.Code) | int16(o.Prefix)<<8
		}
	}
	for code := range m6502.Opcodes45GS02 {
		add(&m6502.Opcodes45GS02[code])
	}
	for i := range m6502.Prefixed45GS02 {
		add(&m6502.Prefixed45GS02[i])
	}
}

func init() {
	for code := 0; code < 256; code++ {
		o := &m6502.Opcodes65C02[code]
		if o.Illegal {
			continue
		}
		n := strings.ToLower(o.Mnemonic)
		m := mnTable65C02[n]
		if m == nil {
			m = &mnInfo{name: o.Mnemonic}
			for i := range m.modes {
				m.modes[i] = -1
			}
			mnTable65C02[n] = m
		}
		if m.modes[o.Mode] < 0 {
			m.modes[o.Mode] = int16(code)
		}
	}
}

// mentions65C02 reports whether text names the 65C02 anywhere ("65c02",
// any case): a !cpu or .cpu line for it, or a comment. One linear pass.
// It also says yes for the 45GS02 ("m65", "45gs02"): the lexer then reads
// the newer mnemonics of both.
func mentions65C02(text string) bool {
	for i := 0; i+3 <= len(text); i++ {
		if i+5 <= len(text) && text[i] == '6' && text[i+1] == '5' && (text[i+2]|0x20) == 'c' && text[i+3] == '0' && text[i+4] == '2' {
			return true
		}
		if (text[i]|0x20) == 'm' && text[i+1] == '6' && text[i+2] == '5' && (i+3 == len(text) || text[i+3] < '0' || text[i+3] > '9') {
			return true
		}
		if i+6 <= len(text) && text[i] == '4' && text[i+1] == '5' && (text[i+2]|0x20) == 'g' && (text[i+3]|0x20) == 's' {
			return true
		}
	}
	return false
}

// isMnemonicCPU is isMnemonic, and with cmos the 65C02's and the 45GS02's
// mnemonics too.
func isMnemonicCPU(s string, cmos bool) bool {
	return isMnemonic(s) || cmos && (m6502.IsCMOSMnemonicFold([]byte(s)) || m6502.Is45GS02MnemonicFold([]byte(s)))
}

func init() {
	get := func(name string) *mnInfo {
		m := mnTable[name]
		if m == nil {
			m = &mnInfo{name: strings.ToUpper(name)}
			for i := range m.modes {
				m.modes[i] = -1
			}
			mnTable[name] = m
		}
		return m
	}
	// documented opcodes first, so that they win over undocumented ones
	// with the same mnemonic and mode (NOP, SBC)
	for pass := 0; pass < 2; pass++ {
		for code := 0; code < 256; code++ {
			o := &m6502.Opcodes[code]
			if o.Illegal != (pass == 1) {
				continue
			}
			names := []string{strings.ToLower(o.Mnemonic)}
			if o.Alias != "" {
				names = append(names, strings.ToLower(o.Alias))
			}
			for _, n := range names {
				m := get(n)
				if m.modes[o.Mode] < 0 {
					m.modes[o.Mode] = int16(code)
				}
			}
		}
	}
	// names that m6502 lists as mnemonics without an alias entry
	same := map[string]string{
		"ins": "isc", "axa": "sha", "hlt": "jam", "anc2": "anc", "sbc2": "usbc",
	}
	for n, to := range same {
		if m := mnTable[to]; m != nil {
			mnTable[n] = m
		}
	}
	// dop, skb: two-byte NOPs; top, skw: three-byte NOPs
	nop := mnTable["nop"]
	two := &mnInfo{name: "DOP", modes: nop.modes}
	three := &mnInfo{name: "TOP", modes: nop.modes}
	for i := range two.modes {
		two.modes[i], three.modes[i] = -1, -1
	}
	two.modes[m6502.Immediate], two.modes[m6502.ZeroPage], two.modes[m6502.ZeroPageX] =
		nop.modes[m6502.Immediate], nop.modes[m6502.ZeroPage], nop.modes[m6502.ZeroPageX]
	three.modes[m6502.Absolute], three.modes[m6502.AbsoluteX] = nop.modes[m6502.Absolute], nop.modes[m6502.AbsoluteX]
	mnTable["dop"], mnTable["skb"] = two, two
	mnTable["top"], mnTable["skw"] = three, three
}

// isMnemonic reports whether s, in any case, is a mnemonic zpasm knows.
func isMnemonic(s string) bool {
	if len(s) < 3 || len(s) > 4 {
		return false
	}
	var buf [4]byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	_, ok := mnTable[string(buf[:len(s)])]
	return ok
}

type opForm uint8

const (
	formNone opForm = iota
	formAcc
	formImm
	formMem
	formMemX
	formMemY
	formInd
	formIzx
	formIzy
	formZpRel // zp,label of the 65C02's BBR and BBS
	formIzz   // (zp),z of the 45GS02
	formIsy   // (zp,sp),y of the 45GS02
	formFlatZ // [zp],z of the 45GS02
	formFlat  // [zp] of a 45GS02 quad
)

// operand is a parsed operand: its form and the expression tokens.
type operand struct {
	form  opForm
	expr  []Token
	expr2 []Token // the branch target of BBR and BBS (formZpRel)
	force int     // 0, 1 (zero page / 8 bit) or 2 (absolute / 16 bit)
}

// matchParen returns the index of the ')' closing the '(' at toks[0], or -1.
func matchParen(toks []Token) int {
	depth := 0
	for i := range toks {
		if toks[i].Kind != tOp {
			continue
		}
		switch toks[i].Text {
		case "(", "[":
			depth++
		case ")", "]":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isReg(t *Token, r string) bool {
	return t.Kind == tIdent && len(t.Text) == 1 && lowerASCII(t.Text) == r
}

// parseOperand classifies the operand tokens of an instruction.
func (a *asm) parseOperand(st *Stmt, mn *mnInfo) (operand, bool) {
	args := st.Args
	var op operand
	// size forcing: ACME "lda+2 $10", 64tass "lda @w $10"
	if len(args) >= 2 && a.dialect == ACME && args[0].is("+") && args[0].Flags&fSpace == 0 && args[1].Kind == tNum && args[1].Flags&fSpace == 0 {
		switch args[1].Num {
		case 1:
			op.force = 1
		case 2:
			op.force = 2
		default:
			a.errTok(&args[1], "only +1 and +2 can be used to force the size of an operand")
			return op, false
		}
		args = args[2:]
	} else if len(args) >= 2 && a.dialect == Tass64 && args[0].is("@") && args[1].Kind == tIdent {
		switch lowerASCII(args[1].Text) {
		case "b":
			op.force = 1
		case "w":
			op.force = 2
		default:
			a.errTok(&args[1], "unknown size prefix @"+args[1].Text)
			return op, false
		}
		args = args[2:]
	}
	if len(args) == 0 {
		if op.force != 0 {
			a.errTok(st.OpTok, "missing operand")
			return op, false
		}
		if mn.modes[m6502.Implied] < 0 && mn.modes[m6502.Accumulator] >= 0 {
			op.form = formAcc
		} else {
			op.form = formNone
		}
		return op, true
	}
	if len(args) == 1 && isReg(&args[0], "a") && mn.modes[m6502.Accumulator] >= 0 {
		op.form = formAcc
		return op, true
	}
	if args[0].is("#") {
		op.form = formImm
		op.expr = args[1:]
		return op, true
	}
	if args[0].is("[") && mn.modes[m6502.FlatIndirectZ] >= 0 || args[0].is("[") && mn.modes[m6502.FlatIndirect] >= 0 {
		if m := matchParen(args); m >= 0 && args[m].is("]") {
			inner, tail := args[1:m], args[m+1:]
			switch {
			case len(tail) == 2 && tail[0].is(",") && isReg(&tail[1], "z"):
				op.form, op.expr = formFlatZ, inner
				return op, true
			case len(tail) == 0:
				op.form, op.expr = formFlat, inner
				return op, true
			}
		}
	}
	if args[0].is("(") {
		if m := matchParen(args); m >= 0 {
			inner := args[1:m]
			tail := args[m+1:]
			parts := splitArgs(inner)
			switch {
			case len(tail) == 2 && tail[0].is(",") && isReg(&tail[1], "z") && len(parts) == 1:
				op.form, op.expr = formIzz, inner
				return op, true
			case len(tail) == 2 && tail[0].is(",") && isReg(&tail[1], "y") && len(parts) == 2 && len(parts[1]) == 1 && parts[1][0].Kind == tIdent && lowerASCII(parts[1][0].Text) == "sp":
				op.form, op.expr = formIsy, parts[0]
				return op, true
			case len(tail) == 0 && len(parts) == 2 && len(parts[1]) == 1 && isReg(&parts[1][0], "x"):
				op.form, op.expr = formIzx, parts[0]
				return op, true
			case len(tail) == 2 && tail[0].is(",") && isReg(&tail[1], "y") && len(parts) == 1:
				op.form, op.expr = formIzy, inner
				return op, true
			case len(tail) == 0 && len(parts) == 1:
				op.form, op.expr = formInd, inner
				return op, true
			}
		}
	}
	parts := splitArgs(args)
	switch {
	case len(parts) == 1:
		op.form, op.expr = formMem, parts[0]
	case len(parts) == 2 && len(parts[1]) == 1 && isReg(&parts[1][0], "x"):
		op.form, op.expr = formMemX, parts[0]
	case len(parts) == 2 && len(parts[1]) == 1 && isReg(&parts[1][0], "y"):
		op.form, op.expr = formMemY, parts[0]
	case len(parts) == 2 && mn.modes[m6502.ZeroPageRelative] >= 0:
		op.form, op.expr, op.expr2 = formZpRel, parts[0], parts[1]
	default:
		a.errTok(&args[0], "syntax error in the operand")
		return op, false
	}
	return op, true
}

func (a *asm) instr(st *Stmt) {
	table := mnTable
	switch a.cpu {
	case m6502.NMOS6502:
	case m6502.M45GS02:
		table = mnTable45
	default:
		table = mnTable65C02
	}
	mn := table[st.Op]
	if mn == nil {
		if a.cpu != m6502.M45GS02 && m6502.Is45GS02MnemonicFold([]byte(st.Op)) {
			a.errTok(st.OpTok, strings.ToUpper(st.Op)+" is a 45GS02 instruction: the CPU is the "+a.cpu.String()+" here (!cpu m65 or .cpu \"45gs02\" selects the MEGA65's 45GS02)")
			return
		}
		if a.cpu == m6502.M45GS02 && lowerASCII(st.Op) == "nop" {
			a.errTok(st.OpTok, "NOP ($EA) is a prefix on the 45GS02: write EOM")
			return
		}
		if a.cpu == m6502.M45GS02 && mnTable[st.Op] != nil {
			a.errTok(st.OpTok, strings.ToUpper(st.Op)+" is an undocumented NMOS 6502 opcode: the 45GS02 does not have it")
			return
		}
		if a.cpu == m6502.NMOS6502 && m6502.IsCMOSMnemonicFold([]byte(st.Op)) {
			a.errTok(st.OpTok, strings.ToUpper(st.Op)+" is a 65C02 instruction: the CPU is the 6502 here (!cpu 65c02 or .cpu \"65c02\" selects the 65C02)")
			return
		}
		if a.cpu != m6502.NMOS6502 && mnTable[st.Op] != nil {
			a.errTok(st.OpTok, strings.ToUpper(st.Op)+" is an undocumented NMOS 6502 opcode: the 65C02 does not have it")
			return
		}
		a.errTok(st.OpTok, "unknown mnemonic "+st.Op)
		return
	}
	op, ok := a.parseOperand(st, mn)
	if !ok {
		return
	}
	// evaluate the operand
	var v Value
	if len(op.expr) > 0 {
		v, ok = a.evalSlice(op.expr, st.OpTok)
		if !ok {
			return
		}
		if v.k == vStr {
			if len(v.s) == 1 {
				v = intVal(int64(v.s[0]))
			} else {
				a.errTok(&op.expr[0], "a string cannot be used as an operand")
				return
			}
		}
		n, okInt := v.toInt()
		if !okInt {
			a.errTok(&op.expr[0], "value out of range")
			return
		}
		fl := v
		v = intVal(n)
		v.wide, v.fwd, v.unk = fl.wide, fl.fwd, fl.unk
	}
	if !a.pcSet {
		a.noPC(st.OpTok)
		return
	}
	var mode m6502.Mode
	switch op.form {
	case formNone:
		mode = m6502.Implied
	case formAcc:
		mode = m6502.Accumulator
	case formImm:
		mode = m6502.Immediate
		if mn.modes[mode] < 0 && mn.modes[m6502.ImmediateWord] >= 0 {
			mode = m6502.ImmediateWord // PHW #nnnn
		}
	case formIzz:
		mode = m6502.IndirectZPZ
	case formIsy:
		mode = m6502.StackIndirectY
	case formFlatZ:
		mode = m6502.FlatIndirectZ
	case formFlat:
		mode = m6502.FlatIndirect
	case formInd:
		mode = m6502.Indirect
		if mn.modes[mode] < 0 {
			mode = m6502.IndirectZP // the 65C02's LDA (zp)
		}
	case formIzx:
		mode = m6502.IndirectX
		if mn.modes[mode] < 0 {
			mode = m6502.IndirectAbsX // the 65C02's JMP (abs,X)
		}
	case formZpRel:
		mode = m6502.ZeroPageRelative
	case formIzy:
		mode = m6502.IndirectY
	case formMem, formMemX, formMemY:
		mode = a.pickMemMode(mn, op, v)
	}
	enc := mn.modes[mode]
	if enc < 0 {
		a.errTok(st.OpTok, "illegal addressing mode for "+mn.name)
		return
	}
	code, prefix := byte(enc), uint8(enc>>8)
	info := &m6502.TableFor(a.cpu)[code]
	if prefix != m6502.PrefixNone {
		pb := append(m6502.PrefixBytes(prefix), code)
		o, _ := m6502.DecodeCPU(m6502.M45GS02, pb)
		info = &o
	}
	if !a.cpu.Available(info) {
		a.errTok(st.OpTok, info.Mnemonic+" needs the WDC 65C02 (!cpu w65c02 or .cpu \"w65c02\")")
		return
	}
	var all [6]byte
	p := copy(all[:], m6502.PrefixBytes(prefix))
	buf := all[p:]
	buf[0] = code
	n := 1
	switch mode {
	case m6502.Implied, m6502.Accumulator:
	case m6502.ImmediateWord:
		if (v.i < -0x8000 || v.i > 0xffff) && !v.unk {
			a.errTok(&op.expr[0], "value does not fit in 16 bits: "+v.String())
			return
		}
		buf[1], buf[2] = byte(v.i), byte(v.i>>8)
		n = 3
	case m6502.RelativeWord:
		off := v.i - int64(a.pc+2)
		if (v.i < 0 || v.i > 0xffff) && !v.unk {
			a.errTok(&op.expr[0], "branch target out of range")
		}
		buf[1], buf[2] = byte(off), byte(off>>8)
		n = 3
	case m6502.Immediate:
		if !a.fitsByte(v) {
			a.errTok(&op.expr[0], "value does not fit in a byte: "+v.String())
			return
		}
		buf[1] = byte(v.i)
		n = 2
	case m6502.Relative:
		off := v.i - int64(a.pc+2)
		if (off < -128 || off > 127) && !v.unk {
			a.errTok(&op.expr[0], "branch target out of range")
		} else if v.i < 0 || v.i > 0xffff {
			if !v.unk {
				a.errTok(&op.expr[0], "branch target out of range")
			}
		}
		buf[1] = byte(off)
		n = 2
	case m6502.ZeroPageRelative:
		if v.i < 0 || v.i > 255 {
			if !v.unk {
				a.errTok(&op.expr[0], "value does not fit in a zero page address: "+v.String())
				return
			}
		}
		t, ok := a.evalSlice(op.expr2, st.OpTok)
		if !ok {
			return
		}
		tn, okInt := t.toInt()
		if !okInt {
			a.errTok(&op.expr2[0], "value out of range")
			return
		}
		off := tn - int64(a.pc+3)
		if (off < -128 || off > 127 || tn < 0 || tn > 0xffff) && !t.unk {
			a.errTok(&op.expr2[0], "branch target out of range")
		}
		buf[1], buf[2] = byte(v.i), byte(off)
		n = 3
	case m6502.ZeroPage, m6502.ZeroPageX, m6502.ZeroPageY, m6502.IndirectX, m6502.IndirectY, m6502.IndirectZP,
		m6502.IndirectZPZ, m6502.StackIndirectY, m6502.FlatIndirectZ, m6502.FlatIndirect:
		if v.i < 0 || v.i > 255 {
			if !v.unk {
				a.errTok(&op.expr[0], "value does not fit in a zero page address: "+v.String())
				return
			}
		}
		buf[1] = byte(v.i)
		n = 2
	default: // absolute modes and indirect
		if v.i < 0 || v.i > 0xffff {
			if !v.unk {
				a.errTok(&op.expr[0], "value does not fit in 16 bits: "+v.String())
				return
			}
		}
		if mode == m6502.Indirect && a.cpu == m6502.NMOS6502 && !v.unk && v.i&0xff == 0xff {
			a.warnTok(&op.expr[0], "jmp ($"+strconv.FormatInt(v.i&0xffff, 16)+") on the NMOS 6502 reads the high byte of the vector from the start of the same page, not the next one")
		}
		buf[1], buf[2] = byte(v.i), byte(v.i>>8)
		n = 3
	}
	a.emit(st, ItemInstr, all[:p+n], info)
}

// fitsByte reports whether v may be an 8-bit value.
func (a *asm) fitsByte(v Value) bool {
	if v.unk {
		return true
	}
	return v.i >= -128 && v.i <= 255
}

// pickMemMode chooses between the zero page and the absolute form.
func (a *asm) pickMemMode(mn *mnInfo, op operand, v Value) m6502.Mode {
	var zp, abs m6502.Mode
	switch op.form {
	case formMem:
		if mn.modes[m6502.Relative] >= 0 {
			return m6502.Relative
		}
		if mn.modes[m6502.RelativeWord] >= 0 {
			return m6502.RelativeWord // the 45GS02's LBNE, BSR
		}
		zp, abs = m6502.ZeroPage, m6502.Absolute
	case formMemX:
		zp, abs = m6502.ZeroPageX, m6502.AbsoluteX
	default:
		zp, abs = m6502.ZeroPageY, m6502.AbsoluteY
	}
	hasZP, hasAbs := mn.modes[zp] >= 0, mn.modes[abs] >= 0
	switch {
	case !hasZP:
		return abs
	case !hasAbs:
		return zp
	case op.force == 1:
		return zp
	case op.force == 2:
		return abs
	}
	if v.unk || v.i < 0 || v.i > 255 || v.wide {
		return abs
	}
	if v.fwd && a.dialect == ACME {
		return abs
	}
	return zp
}
