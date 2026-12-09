package m6502

// This file holds the opcode matrix of the NMOS 6502/6510: all 256 opcodes,
// the documented ones and the undocumented ("illegal") ones that the C64
// scene uses, under the names ACME, 64tass, KickAssembler and ca65 agree on.
//
// The documented part (modes, sizes, cycles, flags) follows the MOS MCS6500
// programming manual and, like the table of the C64 Studio plugin it
// generalizes (see THIRD_PARTY_NOTICES.md), is the same for the 6510 of the
// C64. The undocumented opcodes follow the usual community tables.

// Mode is an addressing mode.
type Mode uint8

// Addressing modes.
const (
	Implied Mode = iota
	Accumulator
	Immediate
	ZeroPage
	ZeroPageX
	ZeroPageY
	Absolute
	AbsoluteX
	AbsoluteY
	Indirect // JMP ($nnnn)
	IndirectX
	IndirectY
	Relative // branches
	// The 65C02's modes.
	IndirectZP       // (zp)
	IndirectAbsX     // JMP (nnnn,X)
	ZeroPageRelative // BBR0 zp,label
)

var modeSize = [...]uint8{
	Implied: 1, Accumulator: 1, Immediate: 2, ZeroPage: 2, ZeroPageX: 2,
	ZeroPageY: 2, Absolute: 3, AbsoluteX: 3, AbsoluteY: 3, Indirect: 3,
	IndirectX: 2, IndirectY: 2, Relative: 2,
	IndirectZP: 2, IndirectAbsX: 3, ZeroPageRelative: 3,
	IndirectZPZ: 2, StackIndirectY: 2, RelativeWord: 3, ImmediateWord: 3, FlatIndirectZ: 2, FlatIndirect: 2,
}

var modeSyntax = [...]string{
	Implied: "", Accumulator: "A", Immediate: "#nn", ZeroPage: "nn",
	ZeroPageX: "nn,X", ZeroPageY: "nn,Y", Absolute: "nnnn", AbsoluteX: "nnnn,X",
	AbsoluteY: "nnnn,Y", Indirect: "(nnnn)", IndirectX: "(nn,X)",
	IndirectY: "(nn),Y", Relative: "label",
	IndirectZP: "(nn)", IndirectAbsX: "(nnnn,X)", ZeroPageRelative: "nn,label",
	IndirectZPZ: "(nn),Z", StackIndirectY: "(nn,SP),Y", RelativeWord: "label", ImmediateWord: "#nnnn",
	FlatIndirectZ: "[nn],Z", FlatIndirect: "[nn]",
}

// Size is the instruction length in bytes (1 to 3), opcode included.
func (m Mode) Size() int { return int(modeSize[m]) }

// Syntax is the operand pattern, for example "(nn),Y".
func (m Mode) Syntax() string { return modeSyntax[m] }

// Extra says when an instruction takes more cycles than its base count.
type Extra uint8

const (
	// ExtraNone: the cycle count is fixed.
	ExtraNone Extra = iota
	// ExtraPage: one more cycle when an indexed address crosses a page
	// (the "4+" of the gutter).
	ExtraPage
	// ExtraBranch: one more cycle when the branch is taken, and one more
	// again when the target is on another page (the "2+" of the gutter).
	ExtraBranch
)

// Flags is a set of processor status flags, in the bit positions of the P
// register.
type Flags uint8

// Status flags.
const (
	FlagC Flags = 1 << iota
	FlagZ
	FlagI
	FlagD
	FlagB
	_
	FlagV
	FlagN
)

// String lists the flags in the order of the spec's NV-BDIZC, for example
// "NVZC"; no flags give "".
func (f Flags) String() string {
	var b [6]byte
	n := 0
	for _, x := range [...]struct {
		f Flags
		c byte
	}{{FlagN, 'N'}, {FlagV, 'V'}, {FlagB, 'B'}, {FlagD, 'D'}, {FlagI, 'I'}, {FlagZ, 'Z'}, {FlagC, 'C'}} {
		if f&x.f != 0 {
			if n == len(b) {
				break
			}
			b[n] = x.c
			n++
		}
	}
	return string(b[:n])
}

// Opcode describes one of the 256 opcodes.
type Opcode struct {
	Code     byte
	Mnemonic string // upper case, the name most assemblers use
	Alias    string // another common name ("KIL" for "JAM"), or ""
	Mode     Mode
	Size     uint8 // bytes, 1 to 3
	Cycles   uint8 // base cycles
	Extra    Extra
	Flags    Flags // flags the instruction changes
	Illegal  bool  // undocumented
	Jam      bool  // halts the CPU (KIL / JAM)
	// WDC marks the 65C02 instructions of the WDC and Rockwell parts only:
	// RMB, SMB, BBR, BBS, WAI and STP (Opcodes65C02).
	WDC bool
	// Prefix is the prefix of a 45GS02 instruction (PrefixFlat, PrefixQuad,
	// PrefixQuadFlat; see Prefixed45GS02); Size counts its bytes.
	Prefix uint8
}

// CyclesText is the cycles as the gutter shows them: "4", "4+" or "2+".
func (o Opcode) CyclesText() string {
	s := CyclesString(int(o.Cycles))
	if o.Extra != ExtraNone {
		s += "+"
	}
	return s
}

// CyclesString writes a cycle count of 0 to 99 (the 45GS02's quad
// instructions take up to 14) without allocating for one digit.
func CyclesString(n int) string {
	if n >= 0 && n < 10 {
		return digits[n : n+1]
	}
	if n >= 10 && n < 100 {
		return string([]byte{byte('0' + n/10), byte('0' + n%10)})
	}
	return "?"
}

const digits = "0123456789"

// Opcodes is the matrix, indexed by opcode byte.
var Opcodes [256]Opcode

// Lookup returns the description of an opcode byte.
func Lookup(code byte) Opcode { return Opcodes[code] }

// flagsOf maps a mnemonic to the flags it changes.
var flagsOf = map[string]Flags{
	"ADC": FlagN | FlagV | FlagZ | FlagC, "AND": FlagN | FlagZ, "ASL": FlagN | FlagZ | FlagC,
	"BIT": FlagN | FlagV | FlagZ, "BRK": FlagB | FlagI,
	"CLC": FlagC, "CLD": FlagD, "CLI": FlagI, "CLV": FlagV,
	"CMP": FlagN | FlagZ | FlagC, "CPX": FlagN | FlagZ | FlagC, "CPY": FlagN | FlagZ | FlagC,
	"DEC": FlagN | FlagZ, "DEX": FlagN | FlagZ, "DEY": FlagN | FlagZ, "EOR": FlagN | FlagZ,
	"INC": FlagN | FlagZ, "INX": FlagN | FlagZ, "INY": FlagN | FlagZ,
	"LDA": FlagN | FlagZ, "LDX": FlagN | FlagZ, "LDY": FlagN | FlagZ, "LSR": FlagN | FlagZ | FlagC,
	"ORA": FlagN | FlagZ, "PLA": FlagN | FlagZ,
	"PLP": FlagN | FlagV | FlagD | FlagI | FlagZ | FlagC,
	"ROL": FlagN | FlagZ | FlagC, "ROR": FlagN | FlagZ | FlagC,
	"RTI": FlagN | FlagV | FlagD | FlagI | FlagZ | FlagC,
	"SBC": FlagN | FlagV | FlagZ | FlagC, "SEC": FlagC, "SED": FlagD, "SEI": FlagI,
	"TAX": FlagN | FlagZ, "TAY": FlagN | FlagZ, "TSX": FlagN | FlagZ,
	"TXA": FlagN | FlagZ, "TYA": FlagN | FlagZ,
	// undocumented
	"SLO": FlagN | FlagZ | FlagC, "RLA": FlagN | FlagZ | FlagC, "SRE": FlagN | FlagZ | FlagC,
	"RRA": FlagN | FlagV | FlagZ | FlagC, "LAX": FlagN | FlagZ, "DCP": FlagN | FlagZ | FlagC,
	"ISC": FlagN | FlagV | FlagZ | FlagC, "ANC": FlagN | FlagZ | FlagC, "ALR": FlagN | FlagZ | FlagC,
	"ARR": FlagN | FlagV | FlagZ | FlagC, "ANE": FlagN | FlagZ, "LXA": FlagN | FlagZ,
	"SBX": FlagN | FlagZ | FlagC, "LAS": FlagN | FlagZ,
}

var aliasOf = map[string]string{
	"JAM": "KIL", "ALR": "ASR", "ANE": "XAA", "SBX": "AXS", "TAS": "SHS",
	"SHA": "AHX", "SHX": "SXA", "SHY": "SYA", "LAS": "LAE", "ISC": "ISB",
	"DCP": "DCM", "SLO": "ASO", "SRE": "LSE", "LXA": "OAL",
}

// matrix lists the opcodes row by row ($00-$0F, $10-$1F, ...). Each entry is
// "MNE mode cycles", where cycles ends in "+" for a page-cross or branch
// extra, and the mnemonic ends in "*" for an undocumented opcode. Modes:
// imp acc imm zp zpx zpy abs abx aby ind izx izy rel.
var matrix = [256]string{
	// $00
	"BRK imp 7", "ORA izx 6", "JAM imp 2*", "SLO izx 8*", "NOP zp 3*", "ORA zp 3", "ASL zp 5", "SLO zp 5*",
	"PHP imp 3", "ORA imm 2", "ASL acc 2", "ANC imm 2*", "NOP abs 4*", "ORA abs 4", "ASL abs 6", "SLO abs 6*",
	// $10
	"BPL rel 2+", "ORA izy 5+", "JAM imp 2*", "SLO izy 8*", "NOP zpx 4*", "ORA zpx 4", "ASL zpx 6", "SLO zpx 6*",
	"CLC imp 2", "ORA aby 4+", "NOP imp 2*", "SLO aby 7*", "NOP abx 4+*", "ORA abx 4+", "ASL abx 7", "SLO abx 7*",
	// $20
	"JSR abs 6", "AND izx 6", "JAM imp 2*", "RLA izx 8*", "BIT zp 3", "AND zp 3", "ROL zp 5", "RLA zp 5*",
	"PLP imp 4", "AND imm 2", "ROL acc 2", "ANC imm 2*", "BIT abs 4", "AND abs 4", "ROL abs 6", "RLA abs 6*",
	// $30
	"BMI rel 2+", "AND izy 5+", "JAM imp 2*", "RLA izy 8*", "NOP zpx 4*", "AND zpx 4", "ROL zpx 6", "RLA zpx 6*",
	"SEC imp 2", "AND aby 4+", "NOP imp 2*", "RLA aby 7*", "NOP abx 4+*", "AND abx 4+", "ROL abx 7", "RLA abx 7*",
	// $40
	"RTI imp 6", "EOR izx 6", "JAM imp 2*", "SRE izx 8*", "NOP zp 3*", "EOR zp 3", "LSR zp 5", "SRE zp 5*",
	"PHA imp 3", "EOR imm 2", "LSR acc 2", "ALR imm 2*", "JMP abs 3", "EOR abs 4", "LSR abs 6", "SRE abs 6*",
	// $50
	"BVC rel 2+", "EOR izy 5+", "JAM imp 2*", "SRE izy 8*", "NOP zpx 4*", "EOR zpx 4", "LSR zpx 6", "SRE zpx 6*",
	"CLI imp 2", "EOR aby 4+", "NOP imp 2*", "SRE aby 7*", "NOP abx 4+*", "EOR abx 4+", "LSR abx 7", "SRE abx 7*",
	// $60
	"RTS imp 6", "ADC izx 6", "JAM imp 2*", "RRA izx 8*", "NOP zp 3*", "ADC zp 3", "ROR zp 5", "RRA zp 5*",
	"PLA imp 4", "ADC imm 2", "ROR acc 2", "ARR imm 2*", "JMP ind 5", "ADC abs 4", "ROR abs 6", "RRA abs 6*",
	// $70
	"BVS rel 2+", "ADC izy 5+", "JAM imp 2*", "RRA izy 8*", "NOP zpx 4*", "ADC zpx 4", "ROR zpx 6", "RRA zpx 6*",
	"SEI imp 2", "ADC aby 4+", "NOP imp 2*", "RRA aby 7*", "NOP abx 4+*", "ADC abx 4+", "ROR abx 7", "RRA abx 7*",
	// $80
	"NOP imm 2*", "STA izx 6", "NOP imm 2*", "SAX izx 6*", "STY zp 3", "STA zp 3", "STX zp 3", "SAX zp 3*",
	"DEY imp 2", "NOP imm 2*", "TXA imp 2", "ANE imm 2*", "STY abs 4", "STA abs 4", "STX abs 4", "SAX abs 4*",
	// $90
	"BCC rel 2+", "STA izy 6", "JAM imp 2*", "SHA izy 6*", "STY zpx 4", "STA zpx 4", "STX zpy 4", "SAX zpy 4*",
	"TYA imp 2", "STA aby 5", "TXS imp 2", "TAS aby 5*", "SHY abx 5*", "STA abx 5", "SHX aby 5*", "SHA aby 5*",
	// $A0
	"LDY imm 2", "LDA izx 6", "LDX imm 2", "LAX izx 6*", "LDY zp 3", "LDA zp 3", "LDX zp 3", "LAX zp 3*",
	"TAY imp 2", "LDA imm 2", "TAX imp 2", "LXA imm 2*", "LDY abs 4", "LDA abs 4", "LDX abs 4", "LAX abs 4*",
	// $B0
	"BCS rel 2+", "LDA izy 5+", "JAM imp 2*", "LAX izy 5+*", "LDY zpx 4", "LDA zpx 4", "LDX zpy 4", "LAX zpy 4*",
	"CLV imp 2", "LDA aby 4+", "TSX imp 2", "LAS aby 4+*", "LDY abx 4+", "LDA abx 4+", "LDX aby 4+", "LAX aby 4+*",
	// $C0
	"CPY imm 2", "CMP izx 6", "NOP imm 2*", "DCP izx 8*", "CPY zp 3", "CMP zp 3", "DEC zp 5", "DCP zp 5*",
	"INY imp 2", "CMP imm 2", "DEX imp 2", "SBX imm 2*", "CPY abs 4", "CMP abs 4", "DEC abs 6", "DCP abs 6*",
	// $D0
	"BNE rel 2+", "CMP izy 5+", "JAM imp 2*", "DCP izy 8*", "NOP zpx 4*", "CMP zpx 4", "DEC zpx 6", "DCP zpx 6*",
	"CLD imp 2", "CMP aby 4+", "NOP imp 2*", "DCP aby 7*", "NOP abx 4+*", "CMP abx 4+", "DEC abx 7", "DCP abx 7*",
	// $E0
	"CPX imm 2", "SBC izx 6", "NOP imm 2*", "ISC izx 8*", "CPX zp 3", "SBC zp 3", "INC zp 5", "ISC zp 5*",
	"INX imp 2", "SBC imm 2", "NOP imp 2", "SBC imm 2*", "CPX abs 4", "SBC abs 4", "INC abs 6", "ISC abs 6*",
	// $F0
	"BEQ rel 2+", "SBC izy 5+", "JAM imp 2*", "ISC izy 8*", "NOP zpx 4*", "SBC zpx 4", "INC zpx 6", "ISC zpx 6*",
	"SED imp 2", "SBC aby 4+", "NOP imp 2*", "ISC aby 7*", "NOP abx 4+*", "SBC abx 4+", "INC abx 7", "ISC abx 7*",
}

var modeByName = map[string]Mode{
	"imp": Implied, "acc": Accumulator, "imm": Immediate, "zp": ZeroPage,
	"zpx": ZeroPageX, "zpy": ZeroPageY, "abs": Absolute, "abx": AbsoluteX,
	"aby": AbsoluteY, "ind": Indirect, "izx": IndirectX, "izy": IndirectY,
	"rel": Relative,
}

func init() {
	for code, spec := range matrix {
		f := splitSpec(spec)
		if len(f) != 3 {
			panic("m6502: bad matrix entry " + spec)
		}
		o := Opcode{Code: byte(code), Mnemonic: f[0], Mode: modeByName[f[1]]}
		cyc := f[2]
		if cyc != "" && cyc[len(cyc)-1] == '*' {
			o.Illegal = true
			cyc = cyc[:len(cyc)-1]
		}
		if cyc != "" && cyc[len(cyc)-1] == '+' {
			o.Extra = ExtraPage
			if o.Mode == Relative {
				o.Extra = ExtraBranch
			}
			cyc = cyc[:len(cyc)-1]
		}
		if len(cyc) != 1 || cyc[0] < '1' || cyc[0] > '9' {
			panic("m6502: bad cycles in " + spec)
		}
		o.Cycles = cyc[0] - '0'
		o.Size = uint8(o.Mode.Size())
		o.Jam = o.Mnemonic == "JAM"
		o.Flags = flagsOf[o.Mnemonic]
		if o.Illegal {
			o.Alias = aliasOf[o.Mnemonic]
		}
		if o.Mnemonic == "SBC" && o.Illegal {
			o.Alias = "USBC"
		}
		Opcodes[code] = o
	}
	buildDecodeTable()
	buildCMOS()
	build45()
}

// splitSpec splits a matrix entry on single spaces.
func splitSpec(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}
