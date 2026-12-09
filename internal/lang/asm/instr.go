package asm

import "pagezero/internal/m6502"

// Instr is a documented 6502 instruction with every addressing mode it has.
// It is the table of the hover, the completion and the cycle counts of the
// editor; the 256-opcode matrix of internal/m6502 is where it comes from, and
// the undocumented opcodes are left out (the plugin's table is the 56
// documented mnemonics, see THIRD_PARTY_NOTICES.md).
type Instr struct {
	Name   string // upper case
	Title  string // what it does, in a few words
	Flags  m6502.Flags
	Branch bool
	// Modes lists the addressing modes in the order of m6502.Mode.
	Modes []InstrMode
}

// InstrMode is one addressing mode of an instruction.
type InstrMode struct {
	Mode   m6502.Mode
	Opcode byte
	Cycles int
	Size   int
	Page   bool // one more cycle when an indexed address crosses a page
}

// ModeOf returns the entry of an addressing mode.
func (in *Instr) ModeOf(m m6502.Mode) (InstrMode, bool) {
	for _, x := range in.Modes {
		if x.Mode == m {
			return x, true
		}
	}
	return InstrMode{}, false
}

var instrTitles = map[string]string{
	"ADC": "Add with carry", "AND": "AND with accumulator", "ASL": "Arithmetic shift left",
	"BCC": "Branch if carry clear", "BCS": "Branch if carry set", "BEQ": "Branch if equal (Z set)",
	"BIT": "Test bits with the accumulator", "BMI": "Branch if minus (N set)",
	"BNE": "Branch if not equal (Z clear)", "BPL": "Branch if plus (N clear)",
	"BRK": "Break: push PC + 2 and status, jump through $FFFE", "BVC": "Branch if overflow clear",
	"BVS": "Branch if overflow set", "CLC": "Clear carry", "CLD": "Clear decimal mode",
	"CLI": "Clear interrupt disable (allow IRQs)", "CLV": "Clear overflow",
	"CMP": "Compare with accumulator", "CPX": "Compare with X", "CPY": "Compare with Y",
	"DEC": "Decrement memory", "DEX": "Decrement X", "DEY": "Decrement Y",
	"EOR": "Exclusive OR with accumulator", "INC": "Increment memory", "INX": "Increment X",
	"INY": "Increment Y", "JMP": "Jump", "JSR": "Jump to subroutine (pushes the return address - 1)",
	"LDA": "Load accumulator", "LDX": "Load X", "LDY": "Load Y", "LSR": "Logical shift right",
	"NOP": "No operation", "ORA": "OR with accumulator", "PHA": "Push accumulator",
	"PHP": "Push processor status", "PLA": "Pull accumulator", "PLP": "Pull processor status",
	"ROL": "Rotate left through carry", "ROR": "Rotate right through carry",
	"RTI": "Return from interrupt (pulls status and PC)", "RTS": "Return from subroutine",
	"SBC": "Subtract with carry", "SEC": "Set carry", "SED": "Set decimal mode",
	"SEI": "Set interrupt disable (block IRQs)", "STA": "Store accumulator", "STX": "Store X",
	"STY": "Store Y", "TAX": "Transfer A to X", "TAY": "Transfer A to Y",
	"TSX": "Transfer stack pointer to X", "TXA": "Transfer X to A",
	"TXS": "Transfer X to stack pointer", "TYA": "Transfer Y to A",
	// The 65C02's.
	"BRA": "Branch always (65C02)", "PHX": "Push X (65C02)", "PHY": "Push Y (65C02)", "PLX": "Pull X (65C02)", "PLY": "Pull Y (65C02)",
	"STZ": "Store zero (65C02)", "TRB": "Test and reset bits with A (65C02)", "TSB": "Test and set bits with A (65C02)",
	"WAI": "Wait for an interrupt", "STP": "Stop the processor",
}

// instrTab is the instruction table of one CPU variant.
type instrTab struct {
	byName map[string]*Instr
	names  []string // sorted by mnemonic
}

var tabs [3]instrTab // by m6502.Variant

func init() {
	for v := range tabs {
		tabs[v] = buildTab(m6502.Variant(v))
	}
}

// buildTab makes the table of a variant from its opcode matrix, without the
// undocumented opcodes and, for the 65C02, without the WDC-only
// instructions unless the variant is the WDC one.
func buildTab(v m6502.Variant) instrTab {
	t := instrTab{byName: map[string]*Instr{}}
	matrix := m6502.TableFor(v)
	for code := 0; code < 256; code++ {
		o := matrix[code]
		if o.Illegal || o.Jam || o.Mnemonic == "" || !v.Available(&o) {
			continue
		}
		in := t.byName[o.Mnemonic]
		if in == nil {
			in = &Instr{Name: o.Mnemonic, Title: instrTitles[o.Mnemonic], Flags: o.Flags, Branch: o.Mode == m6502.Relative}
			t.byName[o.Mnemonic] = in
		}
		in.Modes = append(in.Modes, InstrMode{Mode: o.Mode, Opcode: o.Code, Cycles: int(o.Cycles), Size: int(o.Size), Page: o.Extra == m6502.ExtraPage})
	}
	for name, in := range t.byName {
		// Insertion sort by mode: at most 8 entries.
		for i := 1; i < len(in.Modes); i++ {
			for j := i; j > 0 && in.Modes[j].Mode < in.Modes[j-1].Mode; j-- {
				in.Modes[j], in.Modes[j-1] = in.Modes[j-1], in.Modes[j]
			}
		}
		t.names = append(t.names, name)
	}
	for i := 1; i < len(t.names); i++ {
		for j := i; j > 0 && t.names[j] < t.names[j-1]; j-- {
			t.names[j], t.names[j-1] = t.names[j-1], t.names[j]
		}
	}
	return t
}

func tabFor(v m6502.Variant) *instrTab {
	if int(v) >= len(tabs) {
		v = m6502.NMOS6502
	}
	return &tabs[v]
}

// Lookup returns the instruction with an upper case mnemonic.
func Lookup(upper string) (*Instr, bool) { return LookupCPU(m6502.NMOS6502, upper) }

// LookupCPU is Lookup for a CPU variant: the 65C02 has STZ, BRA, PHX and
// more, and its own cycle counts.
func LookupCPU(v m6502.Variant, upper string) (*Instr, bool) {
	in, ok := tabFor(v).byName[upper]
	return in, ok
}

// Mnemonics lists the documented mnemonics, upper case, in alphabetical
// order.
func Mnemonics() []string { return MnemonicsCPU(m6502.NMOS6502) }

// MnemonicsCPU is Mnemonics for a CPU variant.
func MnemonicsCPU(v m6502.Variant) []string { return tabFor(v).names }

// ModeName is the short name of an addressing mode ("imm", "zp", "absx").
func ModeName(m m6502.Mode) string {
	if int(m) < len(modeNames) {
		return modeNames[m]
	}
	return "?"
}

var modeNames = [...]string{
	m6502.Implied: "imp", m6502.Accumulator: "acc", m6502.Immediate: "imm", m6502.ZeroPage: "zp",
	m6502.ZeroPageX: "zpx", m6502.ZeroPageY: "zpy", m6502.Absolute: "abs", m6502.AbsoluteX: "absx",
	m6502.AbsoluteY: "absy", m6502.Indirect: "ind", m6502.IndirectX: "indx", m6502.IndirectY: "indy",
	m6502.Relative: "rel", m6502.IndirectZP: "izp", m6502.IndirectAbsX: "iax", m6502.ZeroPageRelative: "zpr",
}
