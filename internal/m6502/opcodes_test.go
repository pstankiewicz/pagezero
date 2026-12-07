package m6502

import (
	"strings"
	"testing"
)

// Ported from tests/c64_asm/test_opcodes_map.py of the C64 Studio plugin (MIT
// License, Copyright (c) 2026 Marcin Staniszczak and contributors; see
// THIRD_PARTY_NOTICES.md): 151 documented opcodes, 56 mnemonics.
func TestDocumentedOpcodes(t *testing.T) {
	doc := map[string]bool{}
	n := 0
	for _, o := range Opcodes {
		if !o.Illegal {
			n++
			doc[o.Mnemonic] = true
		}
	}
	if n != 151 || len(doc) != 56 {
		t.Errorf("%d documented opcodes with %d mnemonics, want 151 and 56", n, len(doc))
	}
	for m := range doc {
		if !IsLegal(strings.ToLower(m)) {
			t.Errorf("%s is documented but IsLegal says no", m)
		}
	}
}

func TestEveryOpcodeIsFilled(t *testing.T) {
	jam := 0
	for i, o := range Opcodes {
		if o.Code != byte(i) || o.Mnemonic == "" || o.Size < 1 || o.Size > 3 || o.Cycles < 2 {
			t.Errorf("opcode %02X is incomplete: %+v", i, o)
		}
		if int(o.Size) != o.Mode.Size() {
			t.Errorf("opcode %02X: size %d, mode %d", i, o.Size, o.Mode)
		}
		if !IsMnemonic(strings.ToLower(o.Mnemonic)) {
			t.Errorf("opcode %02X: %s is not a known mnemonic", i, o.Mnemonic)
		}
		if o.Jam {
			jam++
			if !o.Illegal || o.Alias != "KIL" {
				t.Errorf("JAM %02X: %+v", i, o)
			}
		}
		if o.Extra == ExtraBranch && o.Mode != Relative {
			t.Errorf("opcode %02X: branch extra on a non-branch", i)
		}
		if (o.Mode == Relative) != (o.Extra == ExtraBranch) {
			t.Errorf("opcode %02X: a branch without the branch extra", i)
		}
	}
	if jam != 12 {
		t.Errorf("%d JAM opcodes, want 12", jam)
	}
}

func TestWellKnownEntries(t *testing.T) {
	cases := []struct {
		code   byte
		mne    string
		mode   Mode
		cycles string
		flags  string
		illeg  bool
	}{
		{0xA9, "LDA", Immediate, "2", "NZ", false},
		{0xB1, "LDA", IndirectY, "5+", "NZ", false},
		{0x9D, "STA", AbsoluteX, "5", "", false}, // stores never shorten
		{0x91, "STA", IndirectY, "6", "", false},
		{0x6C, "JMP", Indirect, "5", "", false},
		{0x20, "JSR", Absolute, "6", "", false},
		{0xFE, "INC", AbsoluteX, "7", "NZ", false},
		{0xD0, "BNE", Relative, "2+", "", false},
		{0xB6, "LDX", ZeroPageY, "4", "NZ", false},
		{0x00, "BRK", Implied, "7", "BI", false},
		{0x28, "PLP", Implied, "4", "NVDIZC", false},
		{0x69, "ADC", Immediate, "2", "NVZC", false},
		{0xA7, "LAX", ZeroPage, "3", "NZ", true},
		{0xB3, "LAX", IndirectY, "5+", "NZ", true},
		{0x87, "SAX", ZeroPage, "3", "", true},
		{0xC7, "DCP", ZeroPage, "5", "NZC", true},
		{0xE7, "ISC", ZeroPage, "5", "NVZC", true},
		{0x07, "SLO", ZeroPage, "5", "NZC", true},
		{0x27, "RLA", ZeroPage, "5", "NZC", true},
		{0x47, "SRE", ZeroPage, "5", "NZC", true},
		{0x67, "RRA", ZeroPage, "5", "NVZC", true},
		{0x0B, "ANC", Immediate, "2", "NZC", true},
		{0x4B, "ALR", Immediate, "2", "NZC", true},
		{0x6B, "ARR", Immediate, "2", "NVZC", true},
		{0xCB, "SBX", Immediate, "2", "NZC", true},
		{0xBB, "LAS", AbsoluteY, "4+", "NZ", true},
		{0x93, "SHA", IndirectY, "6", "", true},
		{0x9E, "SHX", AbsoluteY, "5", "", true},
		{0x9C, "SHY", AbsoluteX, "5", "", true},
		{0x9B, "TAS", AbsoluteY, "5", "", true},
		{0x02, "JAM", Implied, "2", "", true},
		{0xEB, "SBC", Immediate, "2", "NVZC", true},
		{0x1C, "NOP", AbsoluteX, "4+", "", true},
		{0x80, "NOP", Immediate, "2", "", true},
		{0xEA, "NOP", Implied, "2", "", false},
	}
	for _, c := range cases {
		o := Lookup(c.code)
		if o.Mnemonic != c.mne || o.Mode != c.mode || o.CyclesText() != c.cycles || o.Flags.String() != c.flags || o.Illegal != c.illeg {
			t.Errorf("%02X = %s %d %s %q illegal=%v, want %s %d %s %q illegal=%v", c.code,
				o.Mnemonic, o.Mode, o.CyclesText(), o.Flags, o.Illegal, c.mne, c.mode, c.cycles, c.flags, c.illeg)
		}
	}
}

// Every mode a documented mnemonic uses has one opcode, and the matrix is a
// bijection (each of the 256 bytes is one entry, none repeated by name+mode
// except the documented duplicates of NOP and SBC).
func TestMnemonicModesAreUnique(t *testing.T) {
	seen := map[string]byte{}
	for _, o := range Opcodes {
		key := o.Mnemonic + string(rune('a'+o.Mode))
		if first, dup := seen[key]; dup {
			if o.Mnemonic != "NOP" && o.Mnemonic != "ANC" && o.Mnemonic != "JAM" && o.Mnemonic != "SBC" {
				t.Errorf("%s mode %d at %02X and %02X", o.Mnemonic, o.Mode, first, o.Code)
			}
			continue
		}
		seen[key] = o.Code
	}
}

func TestModeSyntax(t *testing.T) {
	if IndirectY.Syntax() != "(nn),Y" || Relative.Syntax() != "label" || Implied.Syntax() != "" {
		t.Error("mode syntax")
	}
	if (FlagN|FlagC).String() != "NC" || Flags(0).String() != "" {
		t.Error("flags string")
	}
}
