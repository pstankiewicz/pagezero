// The first test mirrors test_memory_map in tests/c64_asm/test_opcodes_map.py
// of the C64 Studio plugin, used under the MIT License, Copyright (c) 2026
// Marcin Staniszczak and contributors. See THIRD_PARTY_NOTICES.md at the
// repository root.

package memmap

import (
	"strings"
	"testing"
)

func TestPluginCases(t *testing.T) {
	if _, d := Describe(0xD020); !strings.Contains(strings.ToLower(d), "border") {
		t.Errorf("$D020: %q", d)
	}
	if _, d := Describe(0xFFD2); !strings.Contains(d, "CHROUT") {
		t.Errorf("$FFD2: %q", d)
	}
	if n, d := Describe(0x0405); n != "screen" || d != "default screen memory (row = (addr - $0400) / 40) (+$5)" {
		t.Errorf("$0405: %q %q", n, d)
	}
	if len(ColorNames) != 16 {
		t.Error("colours")
	}
}

func TestDescribe(t *testing.T) {
	for _, tc := range []struct {
		addr uint16
		name string
		has  string
	}{
		{0x0001, "R6510", "memory configuration"},
		{0x002B, "TXTTAB", "low byte"},
		{0x002C, "TXTTAB", "high byte"},
		{0x002D, "VARTAB", "simple variables"},
		{0x0031, "STREND", "end of the BASIC arrays"},
		{0x00FB, "free", "free zero page"},
		{0x00AB, "zero page", "zero page"},
		{0x0100, "stack", "stack"},
		{0x0314, "CINV", "IRQ vector"},
		{0x0315, "CINV", "high byte"},
		{0x0801, "BASIC RAM", "BASIC program"},
		{0x07F8, "sprite pointers", "sprite"},
		{0xA000, "BASIC ROM", "BASIC ROM"},
		{0xD011, "SCROLY", "Control register 1"},
		{0xD400, "FRELO1", "frequency"},
		{0xD800, "color RAM", "colour"},
		{0xDC0D, "CIAICR", "Interrupt control"},
		{0xDD00, "CI2PRA", "VIC-II bank"},
		{0xDF10, "I/O 2", "I/O area 2"},
		{0xFFFE, "IRQ", "hardware IRQ"},
		{0xFFFF, "IRQ", "high byte"},
		{0xFFD3, "CHROUT", "operand"},
		{0xF000, "KERNAL ROM", "KERNAL ROM"},
	} {
		name, desc := Describe(tc.addr)
		if name != tc.name || !strings.Contains(desc, tc.has) {
			t.Errorf("$%04X: %q %q, want %q containing %q", tc.addr, name, desc, tc.name, tc.has)
		}
	}
}

func TestMirrorsAreFolded(t *testing.T) {
	name, desc := Describe(0xD060)
	if name != "EXTCOL" || !strings.Contains(desc, "mirror of $D020") {
		t.Errorf("$D060: %q %q", name, desc)
	}
	name, desc = Describe(0xD02F)
	if name != "VIC-II" || !strings.Contains(desc, "unused") {
		t.Errorf("$D02F: %q %q", name, desc)
	}
	if name, _ := Describe(0xD420); name != "FRELO1" {
		t.Errorf("$D420: %q", name)
	}
	if name, _ := Describe(0xDC1E); name != "CIACRA" {
		t.Errorf("$DC1E: %q", name)
	}
}

func TestEveryAddressIsSafe(t *testing.T) {
	known := 0
	for a := 0; a < 0x10000; a++ {
		name, desc := Describe(uint16(a))
		if (name == "") != (desc == "") {
			t.Fatalf("$%04X: half empty %q %q", a, name, desc)
		}
		if name != "" {
			known++
		}
	}
	if known < 0xA000 {
		t.Errorf("only %d addresses described", known)
	}
	// Addresses that are plain RAM without a purpose say nothing.
	if n, _ := Describe(0xD000 - 1); n != "free RAM" {
		t.Errorf("$CFFF: %q", n)
	}
}

func TestColorRegisters(t *testing.T) {
	if !ColorRegisters(0xD020) || !ColorRegisters(0xD02E) || ColorRegisters(0xD01F) || ColorRegisters(0xD02F) {
		t.Fatal("colour register range")
	}
}

func BenchmarkDescribe(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Describe(uint16(i))
	}
}
