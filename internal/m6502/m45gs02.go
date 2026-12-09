package m6502

// This file holds the 45GS02, the CPU of the MEGA65: the 65CE02/4510 matrix
// (all 256 opcodes defined: the Z and B registers, 16-bit branches, word
// instructions, the (zp),Z and (d,SP),Y modes, MAP and EOM) and the
// MEGA65's prefixed instructions: NOP (EOM, $EA) before an (zp),Z
// instruction makes it read through a 32-bit pointer ([zp],Z, the "flat"
// 28-bit address space), and NEG NEG ($42 $42) before an instruction makes it
// work on 32 bits (Q = A, X, Y and Z, "quad"), with NEG NEG NOP for a quad
// through a 32-bit pointer.
//
// Mnemonics are ACME's (its "m65" CPU, the assembler the parity tests run):
// LBNE and the other 16-bit branches carry an L, BSR is the 16-bit branch to
// a subroutine, RTN #n returns and drops n bytes, EOM is $EA (ACME refuses
// NOP on this CPU because $EA is a prefix), and the quad compare is CPQ.
//
// Cycle counts are the base counts of the opcode table of the MEGA65 Book
// (MEGA65 user guide, instruction_sets/4510.cycles and 45GS02.cycles), with
// two typos of that table fixed (SBC (zp,X) and SBC (zp),Y take 5 like
// their siblings). The real count depends on the CPU speed: at 1 and 2 MHz
// the 45GS02 takes the 6502's counts, at 40.5 MHz most memory reads take one
// more cycle and non-bus cycles are dropped. The gutter shows the table's
// count; "+" marks a branch (taken, page crossed) or a page-crossing index.

// The 45GS02's own addressing modes (after those of the 65C02).
const (
	IndirectZPZ    Mode = iota + ZeroPageRelative + 1 // (zp),Z
	StackIndirectY                                    // (d,SP),Y
	RelativeWord                                      // 16-bit branch: LBNE, BSR
	ImmediateWord                                     // PHW #nnnn
	FlatIndirectZ                                     // [zp],Z behind the NOP prefix
	FlatIndirect                                      // [zp] of a quad behind NEG NEG NOP
)

// NumModes is the number of addressing modes.
const NumModes = int(FlatIndirect) + 1

// Prefix bytes of a 45GS02 instruction (Opcode.Prefix).
const (
	PrefixNone     uint8 = iota
	PrefixFlat           // $EA: [zp],Z
	PrefixQuad           // $42 $42: 32-bit
	PrefixQuadFlat       // $42 $42 $EA: 32-bit through [zp]
)

// PrefixBytes are the bytes of a prefix.
func PrefixBytes(p uint8) []byte {
	switch p {
	case PrefixFlat:
		return []byte{0xea}
	case PrefixQuad:
		return []byte{0x42, 0x42}
	case PrefixQuadFlat:
		return []byte{0x42, 0x42, 0xea}
	}
	return nil
}

// Opcodes45GS02 is the 45GS02 matrix of single opcodes, indexed by byte.
var Opcodes45GS02 [256]Opcode

// Prefixed45GS02 are the 45GS02's prefixed instructions: the [zp],Z forms
// and the quad instructions, in opcode order within each prefix.
var Prefixed45GS02 []Opcode

// prefixed45 finds the prefixed instruction by prefix and opcode.
var prefixed45 [4][256]int16

// matrix45 is the 45GS02 matrix in the syntax of matrix, with the modes
// izz (zp),Z, isy (d,SP),Y, rlw (16-bit branch) and imw (#nnnn).
var matrix45 = [256]string{
	// $00
	"BRK imp 7", "ORA izx 6", "CLE imp 1", "SEE imp 1", "TSB zp 3", "ORA zp 3", "ASL zp 4", "RMB0 zp 4",
	"PHP imp 2", "ORA imm 2", "ASL acc 1", "TSY imp 1", "TSB abs 5", "ORA abs 4", "ASL abs 5", "BBR0 zpr 4+",
	// $10
	"BPL rel 2+", "ORA izy 5+", "ORA izz 5+", "LBPL rlw 3+", "TRB zp 5", "ORA zpx 3", "ASL zpx 4", "RMB1 zp 4",
	"CLC imp 1", "ORA aby 4", "INC acc 1", "INZ imp 1", "TRB abs 4", "ORA abx 4+", "ASL abx 5+", "BBR1 zpr 5+",
	// $20
	"JSR abs 5", "AND izx 5", "JSR ind 5", "JSR iax 5", "BIT zp 3", "AND zp 3", "ROL zp 4", "RMB2 zp 4",
	"PLP imp 4", "AND imm 2", "ROL acc 1", "TYS imp 1", "BIT abs 4", "AND abs 4", "ROL abs 5", "BBR2 zpr 5+",
	// $30
	"BMI rel 2+", "AND izy 5+", "AND izz 5+", "LBMI rlw 3+", "BIT zpx 3", "AND zpx 4", "ROL zpx 5", "RMB3 zp 4",
	"SEC imp 1", "AND aby 4", "DEC acc 1", "DEZ imp 1", "BIT abx 4+", "AND abx 4+", "ROL abx 5+", "BBR3 zpr 4+",
	// $40
	"RTI imp 6", "EOR izx 5", "NEG acc 1", "ASR acc 1", "ASR zp 4", "EOR zp 3", "LSR zp 4", "RMB4 zp 4",
	"PHA imp 2", "EOR imm 2", "LSR acc 1", "TAZ imp 1", "JMP abs 3", "EOR abs 4", "LSR abs 5", "BBR4 zpr 4+",
	// $50
	"BVC rel 2+", "EOR izy 5+", "EOR izz 5+", "LBVC rlw 3+", "ASR zpx 5", "EOR zpx 3", "LSR zpx 3", "RMB5 zp 4",
	"CLI imp 1", "EOR aby 4+", "PHY imp 2", "TAB imp 1", "MAP imp 1", "EOR abx 4+", "LSR abx 5+", "BBR5 zpr 4+",
	// $60
	"RTS imp 6", "ADC izx 5", "RTN imm 4", "BSR rlw 3+", "STZ zp 3", "ADC zp 3", "ROR zp 5", "RMB6 zp 5",
	"PLA imp 4", "ADC imm 2", "ROR acc 1", "TZA imp 1", "JMP ind 5", "ADC abs 4", "ROR abs 6", "BBR6 zpr 4+",
	// $70
	"BVS rel 2+", "ADC izy 5+", "ADC izz 5+", "LBVS rlw 3+", "STZ zpx 3", "ADC zpx 3", "ROR zpx 5", "RMB7 zp 4",
	"SEI imp 1", "ADC aby 4", "PLY imp 4", "TBA imp 1", "JMP iax 6", "ADC abx 4", "ROR abx 5+", "BBR7 zpr 4+",
	// $80
	"BRA rel 2+", "STA izx 5", "STA isy 6+", "LBRA rlw 3+", "STY zp 3", "STA zp 3", "STX zp 3", "SMB0 zp 4",
	"DEY imp 1", "BIT imm 2", "TXA imp 1", "STY abx 4+", "STY abs 4", "STA abs 4", "STX abs 4", "BBS0 zpr 4+",
	// $90
	"BCC rel 2+", "STA izy 5+", "STA izz 5+", "LBCC rlw 3+", "STY zpx 3", "STA zpx 3", "STX zpy 3", "SMB1 zp 4",
	"TYA imp 1", "STA aby 4+", "TXS imp 1", "STX aby 4+", "STZ abs 4", "STA abx 4+", "STZ abx 4+", "BBS1 zpr 4+",
	// $A0
	"LDY imm 2", "LDA izx 5", "LDX imm 2", "LDZ imm 2", "LDY zp 3", "LDA zp 3", "LDX zp 3", "SMB2 zp 4",
	"TAY imp 1", "LDA imm 2", "TAX imp 1", "LDZ abs 4", "LDY abs 4", "LDA abs 4", "LDX abs 4", "BBS2 zpr 4+",
	// $B0
	"BCS rel 2+", "LDA izy 5+", "LDA izz 5+", "LBCS rlw 3+", "LDY zpx 3", "LDA zpx 3", "LDX zpy 5", "SMB3 zp 4",
	"CLV imp 1", "LDA aby 4+", "TSX imp 1", "LDZ abx 4+", "LDY abx 4+", "LDA abx 4+", "LDX aby 4+", "BBS3 zpr 4+",
	// $C0
	"CPY imm 2", "CMP izx 5", "CPZ imm 2", "DEW zp 7", "CPY zp 3", "CMP zp 3", "DEC zp 5", "SMB4 zp 4",
	"INY imp 1", "CMP imm 2", "DEX imp 1", "ASW abs 7", "CPY abs 4", "CMP abs 4", "DEC abs 6", "BBS4 zpr 4+",
	// $D0
	"BNE rel 2+", "CMP izy 5+", "CMP izz 5+", "LBNE rlw 3+", "CPZ zp 3", "CMP zpx 3", "DEC zpx 5", "SMB5 zp 4",
	"CLD imp 1", "CMP aby 4+", "PHX imp 3", "PHZ imp 3", "CPZ abs 4", "CMP abx 4+", "DEC abx 6+", "BBS5 zpr 4+",
	// $E0
	"CPX imm 2", "SBC izx 5", "LDA isy 6+", "INW zp 7", "CPX zp 3", "SBC zp 3", "INC zp 5", "SMB6 zp 4",
	"INX imp 1", "SBC imm 2", "EOM imp 1", "ROW abs 5", "CPX abs 4", "SBC abs 4", "INC abs 6", "BBS6 zpr 4+",
	// $F0
	"BEQ rel 2+", "SBC izy 5+", "SBC izz 5+", "LBEQ rlw 3+", "PHW imw 5", "SBC zpx 3", "INC zpx 5", "SMB7 zp 4",
	"SED imp 1", "SBC aby 4+", "PLX imp 4", "PLZ imp 4", "PHW abs 7", "SBC abx 4+", "INC abx 6+", "BBS7 zpr 4+",
}

// prefixed45Spec lists the prefixed instructions as "prefix opcode MNE mode
// cycles": prefix f is $EA, q is $42 $42, qf is $42 $42 $EA. Modes: izp is
// the (zp) of a quad (Z is not added), fiz is [zp],Z, fi is [zp].
var prefixed45Spec = []string{
	"f 12 ORA fiz 7", "f 32 AND fiz 7", "f 52 EOR fiz 7", "f 72 ADC fiz 7",
	"f 92 STA fiz 8", "f B2 LDA fiz 7", "f D2 CMP fiz 7", "f F2 SBC fiz 7",
	"q 05 ORQ zp 8", "q 06 ASLQ zp 12", "q 0A ASLQ acc 3", "q 0D ORQ abs 9", "q 0E ASLQ abs 13",
	"q 12 ORQ izp 10", "q 16 ASLQ zpx 12", "q 1A INQ acc 3", "q 1E ASLQ abx 13+",
	"q 24 BITQ zp 8", "q 25 ANDQ zp 8", "q 26 ROLQ zp 12", "q 2A ROLQ acc 3", "q 2C BITQ abs 9",
	"q 2D ANDQ abs 9", "q 2E ROLQ abs 13", "q 32 ANDQ izp 10", "q 36 ROLQ zpx 12", "q 3A DEQ acc 3",
	"q 3E ROLQ abx 13+",
	"q 43 ASRQ acc 3", "q 44 ASRQ zp 12", "q 45 EORQ zp 8", "q 46 LSRQ zp 12", "q 4A LSRQ acc 3",
	"q 4D EORQ abs 9", "q 4E LSRQ abs 13", "q 52 EORQ izp 10", "q 54 ASRQ zpx 12", "q 56 LSRQ zpx 12",
	"q 5E LSRQ abx 13+",
	"q 65 ADCQ zp 8", "q 66 RORQ zp 12", "q 6A RORQ acc 3", "q 6D ADCQ abs 9", "q 6E RORQ abs 13",
	"q 72 ADCQ izp 10", "q 76 RORQ zpx 12", "q 7E RORQ abx 13+",
	"q 85 STQ zp 8", "q 8D STQ abs 9", "q 92 STQ izp 10",
	"q A5 LDQ zp 8", "q AD LDQ abs 9", "q B2 LDQ izp 10",
	"q C5 CPQ zp 8", "q C6 DEQ zp 12", "q CD CPQ abs 9", "q CE DEQ abs 13", "q D2 CPQ izp 10",
	"q D6 DEQ zpx 12", "q DE DEQ abx 13+",
	"q E5 SBCQ zp 8", "q E6 INQ zp 13", "q ED SBCQ abs 9", "q EE INQ abs 14", "q F2 SBCQ izp 10",
	"q F6 INQ zpx 13", "q FE INQ abx 14+",
	"qf 12 ORQ fi 13", "qf 32 ANDQ fi 13", "qf 52 EORQ fi 13", "qf 72 ADCQ fi 13",
	"qf 92 STQ fi 13", "qf B2 LDQ fi 13", "qf D2 CPQ fi 13", "qf F2 SBCQ fi 13",
}

var m45Modes = map[string]Mode{
	"izz": IndirectZPZ, "isy": StackIndirectY, "rlw": RelativeWord, "imw": ImmediateWord,
	"izp": IndirectZP, "iax": IndirectAbsX, "zpr": ZeroPageRelative, "fiz": FlatIndirectZ, "fi": FlatIndirect,
}

// m45Flags are the flags of the 45GS02's own instructions.
var m45Flags = map[string]Flags{
	"LDZ": FlagN | FlagZ, "CPZ": FlagN | FlagZ | FlagC, "INZ": FlagN | FlagZ, "DEZ": FlagN | FlagZ,
	"TAZ": FlagN | FlagZ, "TZA": FlagN | FlagZ, "TBA": FlagN | FlagZ, "TSY": FlagN | FlagZ, "PLZ": FlagN | FlagZ,
	"NEG": FlagN | FlagZ, "ASR": FlagN | FlagZ | FlagC, "ASW": FlagN | FlagZ | FlagC, "ROW": FlagN | FlagZ | FlagC,
	"INW": FlagN | FlagZ, "DEW": FlagN | FlagZ, "TSB": FlagZ, "TRB": FlagZ, "PLX": FlagN | FlagZ, "PLY": FlagN | FlagZ,
	"LDQ": FlagN | FlagZ, "STQ": FlagN | FlagZ, "ORQ": FlagN | FlagZ, "ANDQ": FlagN | FlagZ, "EORQ": FlagN | FlagZ,
	"ADCQ": FlagN | FlagV | FlagZ | FlagC, "SBCQ": FlagN | FlagV | FlagZ | FlagC, "CPQ": FlagN | FlagZ | FlagC,
	"BITQ": FlagN | FlagV | FlagZ, "ASLQ": FlagN | FlagZ | FlagC, "LSRQ": FlagN | FlagZ | FlagC,
	"ROLQ": FlagN | FlagZ | FlagC, "RORQ": FlagN | FlagZ | FlagC, "ASRQ": FlagN | FlagZ | FlagC,
	"INQ": FlagN | FlagZ, "DEQ": FlagN | FlagZ,
}

// parse45 reads one "MNE mode cycles" entry of the 45GS02 tables.
func parse45(code byte, f []string) Opcode {
	if len(f) != 3 {
		panic("m6502: bad 45GS02 entry")
	}
	o := Opcode{Code: code, Mnemonic: f[0]}
	if m, ok := m45Modes[f[1]]; ok {
		o.Mode = m
	} else if m, ok := modeByName[f[1]]; ok {
		o.Mode = m
	} else {
		panic("m6502: bad 45GS02 mode " + f[1])
	}
	cyc := f[2]
	if n := len(cyc); n > 0 && cyc[n-1] == '+' {
		o.Extra = ExtraPage
		if o.Mode == Relative || o.Mode == RelativeWord || o.Mode == ZeroPageRelative {
			o.Extra = ExtraBranch
		}
		cyc = cyc[:n-1]
	}
	n := 0
	for i := 0; i < len(cyc); i++ {
		if cyc[i] < '0' || cyc[i] > '9' {
			panic("m6502: bad 45GS02 cycles " + cyc)
		}
		n = n*10 + int(cyc[i]-'0')
	}
	if n < 1 || n > 20 {
		panic("m6502: bad 45GS02 cycles " + cyc)
	}
	o.Cycles = uint8(n)
	o.Size = uint8(o.Mode.Size())
	o.Flags = flagsOf[o.Mnemonic] | m45Flags[o.Mnemonic]
	if o.Mnemonic == "BIT" && o.Mode == Immediate {
		o.Flags = FlagZ
	}
	return o
}

func build45() {
	for code, spec := range matrix45 {
		Opcodes45GS02[code] = parse45(byte(code), splitSpec(spec))
	}
	for p := range prefixed45 {
		for i := range prefixed45[p] {
			prefixed45[p][i] = -1
		}
	}
	for _, spec := range prefixed45Spec {
		f := splitSpec(spec)
		if len(f) != 5 {
			panic("m6502: bad 45GS02 prefixed entry " + spec)
		}
		var p uint8
		switch f[0] {
		case "f":
			p = PrefixFlat
		case "q":
			p = PrefixQuad
		case "qf":
			p = PrefixQuadFlat
		default:
			panic("m6502: bad prefix in " + spec)
		}
		code := hexByte(f[1])
		o := parse45(code, f[2:])
		o.Prefix = p
		o.Size += uint8(len(PrefixBytes(p)))
		prefixed45[p][code] = int16(len(Prefixed45GS02))
		Prefixed45GS02 = append(Prefixed45GS02, o)
	}
	m45Only = buildM45Only()
}

func hexByte(s string) byte {
	var v byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 | (c - '0')
		case c >= 'A' && c <= 'F':
			v = v<<4 | (c - 'A' + 10)
		default:
			panic("m6502: bad hex " + s)
		}
	}
	return v
}

// DecodeCPU returns the instruction at the start of b for a CPU: on the
// 45GS02 a prefixed instruction ($EA, $42 $42, $42 $42 $EA before its
// opcode) is one instruction whose Size counts the prefix. ok is false when
// b is empty.
func DecodeCPU(c Variant, b []byte) (Opcode, bool) {
	if len(b) == 0 {
		return Opcode{}, false
	}
	if c == M45GS02 {
		if o, ok := prefixedAt(b); ok {
			return o, true
		}
	}
	return TableFor(c)[b[0]], true
}

// prefixedAt finds a prefixed 45GS02 instruction at the start of b.
func prefixedAt(b []byte) (Opcode, bool) {
	look := func(p uint8, at int) (Opcode, bool) {
		if at >= len(b) {
			return Opcode{}, false
		}
		if i := prefixed45[p][b[at]]; i >= 0 {
			return Prefixed45GS02[i], true
		}
		return Opcode{}, false
	}
	switch {
	case len(b) >= 3 && b[0] == 0x42 && b[1] == 0x42 && b[2] == 0xea:
		if o, ok := look(PrefixQuadFlat, 3); ok {
			return o, true
		}
		return Opcode{}, false
	case len(b) >= 2 && b[0] == 0x42 && b[1] == 0x42:
		return look(PrefixQuad, 2)
	case b[0] == 0xea:
		return look(PrefixFlat, 1)
	}
	return Opcode{}, false
}

// m45Only lists the mnemonics the 45GS02 adds to the 65C02's, lower case;
// build45 fills it.
var m45Only map[string]bool

func buildM45Only() map[string]bool {
	m := map[string]bool{}
	for _, o := range Opcodes45GS02 {
		m[lowerASCII(o.Mnemonic)] = true
	}
	for _, o := range Prefixed45GS02 {
		m[lowerASCII(o.Mnemonic)] = true
	}
	for code := range Opcodes65C02 {
		delete(m, lowerASCII(Opcodes65C02[code].Mnemonic))
	}
	for code := range Opcodes {
		delete(m, lowerASCII(Opcodes[code].Mnemonic))
		// ASR is also the name some assemblers give the NMOS ALR.
		delete(m, lowerASCII(Opcodes[code].Alias))
	}
	return m
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// Is45GS02MnemonicFold reports whether w, in any ASCII case, is a mnemonic
// that only the 45GS02 has (LDZ, LDQ, LBNE, ...). It does not allocate.
func Is45GS02MnemonicFold(w []byte) bool {
	var buf [4]byte
	if len(w) < 3 || len(w) > len(buf) {
		return false
	}
	for i, c := range w {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return m45Only[string(buf[:len(w)])]
}
