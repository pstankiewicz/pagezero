package m6502

// This file holds the opcode matrix of the WDC 65C02 (W65C02S), the CPU of
// the Commander X16. It is the NMOS matrix without the undocumented
// opcodes, plus the CMOS instructions (BRA, PHX, PHY, PLX, PLY, STZ, TRB,
// TSB, INC A, DEC A, BIT #, BIT zp,X, BIT abs,X), the (zp) and (abs,X)
// addressing modes, the WDC instructions WAI and STP and the Rockwell bit
// instructions RMB, SMB, BBR and BBS. The opcodes the 65C02 leaves free
// are NOPs of 1 to 3 bytes.
//
// Cycle counts follow the W65C02S data sheet (WDC, table 6-4): JMP (abs)
// takes 6 cycles, ASL, LSR, ROL and ROR abs,X take 6 plus one on a page
// cross, BRA takes 3 plus one on a page cross. ADC and SBC take one cycle
// more in decimal mode; the matrix gives the binary count.

// Variant is a processor of the 6502 family.
type Variant uint8

// The processors.
const (
	// NMOS6502 is the MOS 6502/6510 with the undocumented opcodes.
	NMOS6502 Variant = iota
	// CMOS65C02 is the 65C02 without the bit instructions and WAI/STP:
	// what ACME's "65c02" and 64tass's --m65c02 assemble.
	CMOS65C02
	// W65C02 is the WDC 65C02 with RMB, SMB, BBR, BBS, WAI and STP
	// (ACME's "w65c02", 64tass's --mw65c02).
	W65C02
	// M45GS02 is the 45GS02 of the MEGA65 (ACME's "m65", 64tass's
	// --m45gs02): the 65CE02's matrix and the prefixed instructions (see
	// m45gs02.go).
	M45GS02
)

// String is the name used in assembler directives: "6502", "65c02",
// "w65c02".
func (c Variant) String() string {
	switch c {
	case CMOS65C02:
		return "65c02"
	case W65C02:
		return "w65c02"
	case M45GS02:
		return "45gs02"
	}
	return "6502"
}

// ParseCPU converts a CPU name of an assembler directive or a machine
// profile ("6502", "6510", "65c02", "w65c02"; case is ignored).
func ParseCPU(s string) (Variant, bool) {
	var b [8]byte
	if len(s) > len(b) {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	switch string(b[:len(s)]) {
	case "6502", "6510", "nmos6502", "6502i", "default", "":
		return NMOS6502, true
	case "65c02", "65sc02", "cmos":
		return CMOS65C02, true
	case "w65c02", "r65c02", "wdc65c02":
		return W65C02, true
	case "45gs02", "m65", "mega65":
		return M45GS02, true
	}
	return 0, false
}

// Opcodes65C02 is the 65C02 matrix, indexed by opcode byte. Undefined
// opcodes are NOPs marked Illegal; the bit instructions, WAI and STP are
// marked WDC (they are not part of CMOS65C02).
var Opcodes65C02 [256]Opcode

// TableFor returns the opcode matrix of a CPU variant.
func TableFor(c Variant) *[256]Opcode {
	switch c {
	case NMOS6502:
		return &Opcodes
	case M45GS02:
		return &Opcodes45GS02
	}
	return &Opcodes65C02
}

// LookupCPU returns the description of an opcode byte on a CPU variant.
func LookupCPU(c Variant, code byte) Opcode { return TableFor(c)[code] }

// Available reports whether an opcode of the variant's matrix may be
// assembled for it: documented, and for CMOS65C02 not a WDC instruction.
func (c Variant) Available(o *Opcode) bool {
	if o.Illegal && c != NMOS6502 {
		return false
	}
	if o.WDC && c != W65C02 {
		return false
	}
	return true
}

// cmosChanges are the entries of the 65C02 matrix that differ from the
// documented NMOS ones, in the matrix syntax (see matrix) with two more
// modes: izp for (zp) and iax for (abs,X), and zpr for the zp,label of
// BBR and BBS. A "!" after the cycles marks a WDC instruction.
var cmosChanges = map[byte]string{
	0x04: "TSB zp 5", 0x0C: "TSB abs 6", 0x14: "TRB zp 5", 0x1C: "TRB abs 6",
	0x12: "ORA izp 5", 0x32: "AND izp 5", 0x52: "EOR izp 5", 0x72: "ADC izp 5",
	0x92: "STA izp 5", 0xB2: "LDA izp 5", 0xD2: "CMP izp 5", 0xF2: "SBC izp 5",
	0x1A: "INC acc 2", 0x3A: "DEC acc 2",
	0x34: "BIT zpx 4", 0x3C: "BIT abx 4+", 0x89: "BIT imm 2",
	0x5A: "PHY imp 3", 0x7A: "PLY imp 4", 0xDA: "PHX imp 3", 0xFA: "PLX imp 4",
	0x64: "STZ zp 3", 0x74: "STZ zpx 4", 0x9C: "STZ abs 4", 0x9E: "STZ abx 5",
	0x7C: "JMP iax 6", 0x6C: "JMP ind 6", 0x80: "BRA rel 3+",
	0x1E: "ASL abx 6+", 0x3E: "ROL abx 6+", 0x5E: "LSR abx 6+", 0x7E: "ROR abx 6+",
	0xCB: "WAI imp 3!", 0xDB: "STP imp 3!",
	// Undefined opcodes: NOPs that read their operand.
	0x02: "NOP imm 2*", 0x22: "NOP imm 2*", 0x42: "NOP imm 2*", 0x62: "NOP imm 2*",
	0x82: "NOP imm 2*", 0xC2: "NOP imm 2*", 0xE2: "NOP imm 2*",
	0x44: "NOP zp 3*", 0x54: "NOP zpx 4*", 0xD4: "NOP zpx 4*", 0xF4: "NOP zpx 4*",
	0x5C: "NOP abs 8*", 0xDC: "NOP abs 4*", 0xFC: "NOP abs 4*",
}

var cmosFlags = map[string]Flags{
	"TSB": FlagZ, "TRB": FlagZ, "PLX": FlagN | FlagZ, "PLY": FlagN | FlagZ,
}

var cmosModes = map[string]Mode{"izp": IndirectZP, "iax": IndirectAbsX, "zpr": ZeroPageRelative}

// buildCMOS fills Opcodes65C02 from the NMOS matrix; the init of
// opcodes.go calls it once Opcodes is filled.
func buildCMOS() {
	for code := 0; code < 256; code++ {
		var o Opcode
		spec, changed := cmosChanges[byte(code)]
		switch {
		case changed:
			o = parseCMOS(byte(code), spec)
		case code&0x0F == 0x07: // RMB0-7, SMB0-7
			n := byte(code>>4) & 7
			name := "RMB"
			if code >= 0x80 {
				name = "SMB"
			}
			o = Opcode{Code: byte(code), Mnemonic: name + string('0'+n), Mode: ZeroPage, Cycles: 5, WDC: true}
		case code&0x0F == 0x0F: // BBR0-7, BBS0-7
			n := byte(code>>4) & 7
			name := "BBR"
			if code >= 0x80 {
				name = "BBS"
			}
			o = Opcode{Code: byte(code), Mnemonic: name + string('0'+n), Mode: ZeroPageRelative, Cycles: 5, Extra: ExtraBranch, WDC: true}
		case Opcodes[code].Illegal:
			// The rest of the free opcodes ($x3, $xB) are 1-byte NOPs
			// of one cycle.
			o = Opcode{Code: byte(code), Mnemonic: "NOP", Mode: Implied, Cycles: 1, Illegal: true}
		default:
			o = Opcodes[code]
		}
		o.Size = uint8(o.Mode.Size())
		if o.Flags == 0 {
			o.Flags = flagsOf[o.Mnemonic] | cmosFlags[o.Mnemonic]
		}
		if o.Mnemonic == "BIT" && o.Mode == Immediate {
			o.Flags = FlagZ // BIT # sets Z only
		}
		Opcodes65C02[code] = o
	}
}

// parseCMOS reads one entry of cmosChanges.
func parseCMOS(code byte, spec string) Opcode {
	f := splitSpec(spec)
	if len(f) != 3 {
		panic("m6502: bad 65C02 entry " + spec)
	}
	o := Opcode{Code: code, Mnemonic: f[0]}
	if m, ok := cmosModes[f[1]]; ok {
		o.Mode = m
	} else {
		o.Mode = modeByName[f[1]]
	}
	cyc := f[2]
	if n := len(cyc); n > 0 && cyc[n-1] == '!' {
		o.WDC = true
		cyc = cyc[:n-1]
	}
	if n := len(cyc); n > 0 && cyc[n-1] == '*' {
		o.Illegal = true
		cyc = cyc[:n-1]
	}
	if n := len(cyc); n > 0 && cyc[n-1] == '+' {
		o.Extra = ExtraPage
		if o.Mode == Relative && o.Mnemonic != "BRA" {
			o.Extra = ExtraBranch
		}
		cyc = cyc[:len(cyc)-1]
	}
	if len(cyc) != 1 || cyc[0] < '1' || cyc[0] > '9' {
		panic("m6502: bad cycles in " + spec)
	}
	o.Cycles = cyc[0] - '0'
	return o
}

// cmosOnly lists the mnemonics the 65C02 adds, lower case.
var cmosOnly = func() map[string]bool {
	m := map[string]bool{"bra": true, "phx": true, "phy": true, "plx": true, "ply": true,
		"stz": true, "trb": true, "tsb": true, "wai": true, "stp": true}
	for n := byte('0'); n <= '7'; n++ {
		for _, p := range []string{"rmb", "smb", "bbr", "bbs"} {
			m[p+string(n)] = true
		}
	}
	return m
}()

// IsCMOSMnemonicFold reports whether w, in any ASCII case, is a mnemonic
// that only the 65C02 has (STZ, BRA, BBR0, ...). It does not allocate.
func IsCMOSMnemonicFold(w []byte) bool {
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
	return cmosOnly[string(buf[:len(w)])]
}
