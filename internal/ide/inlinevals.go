package ide

import (
	"context"
	"sort"
	"strings"

	"pagezero/internal/debugger"
	"pagezero/internal/lang/asm"
	"pagezero/internal/m6502"
)

// Inline values: while the program is stopped, the lines near the stop show
// the values of what they use. This file finds what a source line uses (the
// registers and the addresses of its operand) and reads the values of a set
// of addresses from the stopped program in a few batched monitor calls.

// RegSet is a set of the CPU registers A, X and Y.
type RegSet uint8

// The registers an instruction line can use.
const (
	RegA RegSet = 1 << iota
	RegX
	RegY
)

// InlineKind says how the byte an operand reads is found.
type InlineKind uint8

// The kinds of operand a line can use.
const (
	// InlineByte is the byte at the address.
	InlineByte InlineKind = iota
	// InlineIndexX and InlineIndexY are the byte at the address plus X or Y
	// (zero page indexing wraps inside the zero page, see InlineSpan.ZP).
	InlineIndexX
	InlineIndexY
	// InlinePtrY is "(zp),Y": the pointer at the address, then the byte at
	// the pointer plus Y.
	InlinePtrY
	// InlinePtrX is "(zp,X)": the pointer at the address plus X, then the
	// byte it points to.
	InlinePtrX
	// InlinePtrZ is "(zp)" of the 65C02: the pointer, then the byte.
	InlinePtrZ
	// InlineWord is "JMP (vec)": the word at the address only.
	InlineWord
)

// InlineSpan is one value a request asks for.
type InlineSpan struct {
	Addr uint16
	Kind InlineKind
	// ZP says the address is a zero page one: indexing and the second byte
	// of a pointer wrap inside the page.
	ZP bool
}

// InlineRef is an address a source line uses: the name it is written with
// (a label or constant, "" for a number) and how its value is found.
type InlineRef struct {
	Name string
	InlineSpan
}

// InlineUse is what one source line uses: registers and addresses.
type InlineUse struct {
	Regs RegSet
	Refs []InlineRef
}

// Empty says the line uses nothing worth a value.
func (u InlineUse) Empty() bool { return u.Regs == 0 && len(u.Refs) == 0 }

// registers an instruction names, by mnemonic.
var instrRegs = map[string]RegSet{
	"LDA": RegA, "STA": RegA, "ADC": RegA, "SBC": RegA, "AND": RegA, "ORA": RegA,
	"EOR": RegA, "CMP": RegA, "BIT": RegA, "PHA": RegA, "PLA": RegA,
	"LDX": RegX, "STX": RegX, "CPX": RegX, "INX": RegX, "DEX": RegX, "TXS": RegX,
	"LDY": RegY, "STY": RegY, "CPY": RegY, "INY": RegY, "DEY": RegY,
	"TAX": RegA | RegX, "TXA": RegA | RegX, "TAY": RegA | RegY, "TYA": RegA | RegY,
	// Undocumented ones the assembler knows.
	"LAX": RegA | RegX, "SAX": RegA | RegX,
}

// operandCore cuts the expression out of an operand: "#<x" gives "<x",
// "(ptr),y" gives "ptr", "tab,x" gives "tab". The mode says what to expect.
func operandCore(op string, mode m6502.Mode) string {
	o := strings.Join(strings.Fields(op), "")
	switch mode {
	case m6502.IndirectY:
		o = strings.TrimSuffix(strings.TrimSuffix(o, "),y"), "),Y")
		o = strings.TrimPrefix(o, "(")
	case m6502.IndirectX:
		o = strings.TrimSuffix(strings.TrimSuffix(o, ",x)"), ",X)")
		o = strings.TrimPrefix(o, "(")
	case m6502.Indirect, m6502.IndirectZP:
		o = strings.TrimSuffix(strings.TrimPrefix(o, "("), ")")
	case m6502.ZeroPageX, m6502.AbsoluteX, m6502.ZeroPageY, m6502.AbsoluteY:
		if len(o) > 2 {
			o = o[:len(o)-2]
		}
	}
	if len(o) > 2 && o[1] == ':' && strings.ContainsAny(o[:1], "zZaA") { // ca65 z: and a:
		o = o[2:]
	}
	return o
}

// plainName returns o when it is a single name (a label or a constant) and
// "" for a number or an expression.
func plainName(o string) string {
	if o == "" || !(o[0] == '_' || o[0] >= 'a' && o[0] <= 'z' || o[0] >= 'A' && o[0] <= 'Z' || o[0] == '@' || o[0] == '.') {
		return ""
	}
	for i := 1; i < len(o); i++ {
		c := o[i]
		if !(c == '_' || c == '.' || c == '@' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return ""
		}
	}
	return o
}

// InlineUseOf finds what an assembly line uses: the registers its mnemonic
// and addressing mode name, and the address of its memory operand when the
// text of it can be worked out with the symbols of env. Branches, jumps, calls
// and immediate operands name no value of their own. It reads the line only.
func InlineUseOf(row string, env InlayEnv) InlineUse {
	var u InlineUse
	if row == "" || len(row) > 400 {
		return u
	}
	p := asm.ParseRows([]string{row})
	ln := &p.Lines[0]
	if ln.Mnemonic == nil {
		return u
	}
	mn := ln.Mnemonic.Text
	u.Regs = instrRegs[mn]
	if ln.HasMode && ln.Mode == m6502.Accumulator || ln.Operand != nil && strings.EqualFold(strings.TrimSpace(ln.Operand.Text), "a") {
		u.Regs |= RegA
	}
	if !ln.HasMode || ln.Operand == nil {
		return u
	}
	op := ln.Operand.Text
	var kind InlineKind
	zp := false
	switch ln.Mode {
	case m6502.ZeroPage:
		zp = true
	case m6502.Absolute:
		if mn == "JMP" || mn == "JSR" {
			return u
		}
	case m6502.ZeroPageX:
		kind, zp = InlineIndexX, true
		u.Regs |= RegX
	case m6502.ZeroPageY:
		kind, zp = InlineIndexY, true
		u.Regs |= RegY
	case m6502.AbsoluteX:
		kind = InlineIndexX
		u.Regs |= RegX
	case m6502.AbsoluteY:
		kind = InlineIndexY
		u.Regs |= RegY
	case m6502.IndirectY:
		kind, zp = InlinePtrY, true
		u.Regs |= RegY
	case m6502.IndirectX:
		kind, zp = InlinePtrX, true
		u.Regs |= RegX
	case m6502.IndirectZP:
		kind, zp = InlinePtrZ, true
	case m6502.Indirect:
		kind = InlineWord
	default: // immediate, relative, implied
		return u
	}
	core := operandCore(op, ln.Mode)
	v, ok := evalExpr(core, env)
	if !ok || v < 0 || v > 0xFFFF {
		return u
	}
	zp = zp || v < 0x100 && kind != InlineWord
	u.Refs = append(u.Refs, InlineRef{Name: plainName(core), InlineSpan: InlineSpan{Addr: uint16(v), Kind: kind, ZP: zp}})
	return u
}

// MaxInlineSpans bounds the values one request asks for.
const MaxInlineSpans = 64

// InlineVal is the value read for one span of a request.
type InlineVal struct {
	InlineSpan
	// Eff is the address the byte was read from (the address, plus the index
	// register, or the pointer's target).
	Eff uint16
	// Ptr is the pointer or word read, when HasPtr.
	Ptr    uint16
	HasPtr bool
	// Val is the byte at Eff when HasVal.
	Val    byte
	HasVal bool
}

// fetchInline reads the values of the spans of a request. It reads the
// addresses of the first step (the bytes, the indexed bytes and the pointers)
// together, and then the targets of the pointers: at most two rounds of
// merged reads, however many spans there are.
func (d *Debug) fetchInline(ctx context.Context, spans []InlineSpan, regs debugger.Registers, snap *Snapshot) {
	if len(spans) == 0 {
		return
	}
	if len(spans) > MaxInlineSpans {
		spans = spans[:MaxInlineSpans]
	}
	vals := make([]InlineVal, len(spans))
	first := make([]uint16, 0, len(spans)*2)
	for i, sp := range spans {
		v := &vals[i]
		v.InlineSpan = sp
		switch sp.Kind {
		case InlineByte:
			v.Eff = sp.Addr
			first = append(first, v.Eff)
		case InlineIndexX, InlineIndexY:
			idx := uint16(regs.X)
			if sp.Kind == InlineIndexY {
				idx = uint16(regs.Y)
			}
			v.Eff = sp.Addr + idx
			if sp.ZP && sp.Addr < 0x100 {
				v.Eff = (sp.Addr + idx) & 0xFF
			}
			first = append(first, v.Eff)
		case InlinePtrX:
			a := sp.Addr
			if sp.Addr < 0x100 {
				a = (sp.Addr + uint16(regs.X)) & 0xFF
			}
			v.Eff = a
			first = append(first, a, ptrHi(a, sp))
		case InlinePtrY, InlinePtrZ, InlineWord:
			v.Eff = sp.Addr
			first = append(first, sp.Addr, ptrHi(sp.Addr, sp))
		}
	}
	mem := d.readScattered(ctx, first)
	var second []uint16
	for i := range vals {
		v := &vals[i]
		switch v.Kind {
		case InlineByte, InlineIndexX, InlineIndexY:
			v.Val, v.HasVal = mem[v.Eff]
		default:
			lo, ok1 := mem[v.Eff]
			hi, ok2 := mem[ptrHi(v.Eff, v.InlineSpan)]
			if !ok1 || !ok2 {
				continue
			}
			v.Ptr, v.HasPtr = uint16(lo)|uint16(hi)<<8, true
			switch v.Kind {
			case InlinePtrY:
				v.Eff = v.Ptr + uint16(regs.Y)
			case InlinePtrX, InlinePtrZ:
				v.Eff = v.Ptr
			default:
				continue
			}
			second = append(second, v.Eff)
		}
	}
	if len(second) > 0 {
		more := d.readScattered(ctx, second)
		for i := range vals {
			v := &vals[i]
			if v.HasPtr && v.Kind != InlineWord {
				v.Val, v.HasVal = more[v.Eff]
			}
		}
	}
	snap.Inline = vals
}

// ptrHi is the address of the high byte of a pointer at a: inside the zero
// page for a zero page pointer, inside the page for the word of JMP (vec), as
// the NMOS 6502 does.
func ptrHi(a uint16, sp InlineSpan) uint16 {
	if sp.ZP && a < 0x100 || sp.Kind == InlineWord {
		return a&0xFF00 | (a+1)&0xFF
	}
	return a + 1
}

// readScattered reads single bytes at the given addresses with as few monitor
// calls as it can: close addresses are read as one block (gaps up to 8 bytes,
// blocks up to 256). A block that fails leaves its bytes out of the result.
func (d *Debug) readScattered(ctx context.Context, addrs []uint16) map[uint16]byte {
	out := make(map[uint16]byte, len(addrs))
	if len(addrs) == 0 {
		return out
	}
	s := append([]uint16(nil), addrs...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	for i := 0; i < len(s); {
		start, end := s[i], s[i]
		for i < len(s) && int(s[i])-int(end) <= 8 && int(s[i])-int(start) < 256 {
			end = max(end, s[i])
			i++
		}
		mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, start, int(end-start)+1)
		if err != nil || len(mv.Data) != int(end-start)+1 {
			continue
		}
		for k, b := range mv.Data {
			out[start+uint16(k)] = b
		}
	}
	return out
}
