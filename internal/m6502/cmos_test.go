package m6502

import "testing"

// The 65C02 matrix against the W65C02S data sheet: the new instructions,
// their modes, sizes and cycles, and the counts that changed.
func TestOpcodes65C02(t *testing.T) {
	for _, c := range []struct {
		code   byte
		mn     string
		mode   Mode
		size   uint8
		cycles uint8
		extra  Extra
		wdc    bool
	}{
		{0x80, "BRA", Relative, 2, 3, ExtraPage, false},
		{0x64, "STZ", ZeroPage, 2, 3, ExtraNone, false},
		{0x74, "STZ", ZeroPageX, 2, 4, ExtraNone, false},
		{0x9C, "STZ", Absolute, 3, 4, ExtraNone, false},
		{0x9E, "STZ", AbsoluteX, 3, 5, ExtraNone, false},
		{0xDA, "PHX", Implied, 1, 3, ExtraNone, false},
		{0xFA, "PLX", Implied, 1, 4, ExtraNone, false},
		{0x5A, "PHY", Implied, 1, 3, ExtraNone, false},
		{0x7A, "PLY", Implied, 1, 4, ExtraNone, false},
		{0x04, "TSB", ZeroPage, 2, 5, ExtraNone, false},
		{0x1C, "TRB", Absolute, 3, 6, ExtraNone, false},
		{0x1A, "INC", Accumulator, 1, 2, ExtraNone, false},
		{0x3A, "DEC", Accumulator, 1, 2, ExtraNone, false},
		{0x89, "BIT", Immediate, 2, 2, ExtraNone, false},
		{0x3C, "BIT", AbsoluteX, 3, 4, ExtraPage, false},
		{0xB2, "LDA", IndirectZP, 2, 5, ExtraNone, false},
		{0x92, "STA", IndirectZP, 2, 5, ExtraNone, false},
		{0x7C, "JMP", IndirectAbsX, 3, 6, ExtraNone, false},
		{0x6C, "JMP", Indirect, 3, 6, ExtraNone, false},
		{0x1E, "ASL", AbsoluteX, 3, 6, ExtraPage, false},
		{0xFE, "INC", AbsoluteX, 3, 7, ExtraNone, false},
		{0xCB, "WAI", Implied, 1, 3, ExtraNone, true},
		{0xDB, "STP", Implied, 1, 3, ExtraNone, true},
		{0x07, "RMB0", ZeroPage, 2, 5, ExtraNone, true},
		{0xF7, "SMB7", ZeroPage, 2, 5, ExtraNone, true},
		{0x0F, "BBR0", ZeroPageRelative, 3, 5, ExtraBranch, true},
		{0xFF, "BBS7", ZeroPageRelative, 3, 5, ExtraBranch, true},
		{0xA9, "LDA", Immediate, 2, 2, ExtraNone, false},
		{0xD0, "BNE", Relative, 2, 2, ExtraBranch, false},
	} {
		o := Opcodes65C02[c.code]
		if o.Mnemonic != c.mn || o.Mode != c.mode || o.Size != c.size || o.Cycles != c.cycles || o.Extra != c.extra || o.WDC != c.wdc || o.Illegal {
			t.Errorf("$%02X: %+v, want %+v", c.code, o, c)
		}
	}
	// Every opcode the 65C02 leaves free is a NOP; the NMOS undocumented
	// ones are gone.
	for code := 0; code < 256; code++ {
		o := Opcodes65C02[code]
		if o.Illegal && o.Mnemonic != "NOP" {
			t.Errorf("$%02X: free opcode %q", code, o.Mnemonic)
		}
		if o.Mnemonic == "" || o.Jam || o.Size != uint8(o.Mode.Size()) {
			t.Errorf("$%02X: %+v", code, o)
		}
	}
	if o := Opcodes65C02[0x5C]; !o.Illegal || o.Size != 3 || o.Cycles != 8 {
		t.Errorf("$5C: %+v", o)
	}
	if o := Opcodes65C02[0x03]; !o.Illegal || o.Size != 1 || o.Cycles != 1 {
		t.Errorf("$03: %+v", o)
	}
	if Opcodes65C02[0x89].Flags != FlagZ || Opcodes65C02[0x04].Flags != FlagZ || Opcodes65C02[0xFA].Flags != FlagN|FlagZ {
		t.Errorf("flags: %v %v %v", Opcodes65C02[0x89].Flags, Opcodes65C02[0x04].Flags, Opcodes65C02[0xFA].Flags)
	}
	// The NMOS matrix is untouched.
	if Opcodes[0x80].Mnemonic != "NOP" || Opcodes[0x6C].Cycles != 5 || !Opcodes[0x07].Illegal {
		t.Errorf("NMOS changed: %+v %+v", Opcodes[0x80], Opcodes[0x6C])
	}
}

func TestVariantAvailable(t *testing.T) {
	if CMOS65C02.Available(&Opcodes65C02[0x07]) || !W65C02.Available(&Opcodes65C02[0x07]) {
		t.Error("RMB0 is WDC only")
	}
	if CMOS65C02.Available(&Opcodes65C02[0x03]) || !CMOS65C02.Available(&Opcodes65C02[0x64]) {
		t.Error("CMOS availability")
	}
	if !NMOS6502.Available(&Opcodes[0x07]) {
		t.Error("NMOS keeps its undocumented opcodes")
	}
	for _, s := range []string{"65C02", "w65c02", "6510", "6502"} {
		if _, ok := ParseCPU(s); !ok {
			t.Errorf("ParseCPU(%q)", s)
		}
	}
	if _, ok := ParseCPU("65816"); ok {
		t.Error("65816 is not a variant")
	}
}

func TestDisassemble65C02(t *testing.T) {
	mem := []byte{0x64, 0x10, 0xB2, 0x20, 0x7C, 0x00, 0x30, 0x0F, 0x12, 0xFD, 0x80, 0xFE}
	got := DisassembleCPU(W65C02, mem, 0x1000, 10, nil, nil)
	want := []string{"STZ $10", "LDA ($20)", "JMP ($3000,X)", "BBR0 $12,$1007", "BRA $100a"}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i, w := range want {
		if got[i].Text != w {
			t.Errorf("%d: %q, want %q", i, got[i].Text, w)
		}
	}
	if !got[3].HasTarget || got[3].Target != 0x1007 {
		t.Errorf("BBR0 target %+v", got[3])
	}
	// The NMOS decoder reads the same bytes as other instructions.
	if n := Disassemble(mem, 0x1000, 1, nil); n[0].Text == "STZ $10" {
		t.Errorf("NMOS: %q", n[0].Text)
	}
}

func TestIsCMOSMnemonicFold(t *testing.T) {
	for _, w := range []string{"stz", "BRA", "Phx", "bbr7", "SMB0", "wai"} {
		if !IsCMOSMnemonicFold([]byte(w)) {
			t.Errorf("%q", w)
		}
	}
	for _, w := range []string{"lda", "bbr8", "st", "stzz"} {
		if IsCMOSMnemonicFold([]byte(w)) {
			t.Errorf("%q", w)
		}
	}
}
