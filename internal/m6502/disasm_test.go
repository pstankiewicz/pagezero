package m6502

import (
	"encoding/hex"
	"fmt"
	"testing"
)

func texts(in []Instr) []string {
	var out []string
	for _, i := range in {
		out = append(out, fmt.Sprintf("%04X %s", i.Addr, i.Text))
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Ported from test_debug_parts.py::test_disassembler of the C64 Studio
// plugin (MIT License, Copyright (c) 2026 Marcin Staniszczak and contributors;
// see THIRD_PARTY_NOTICES.md); the plugin showed an unknown opcode
// as ".byte", PageZero knows them all.
func TestDisassemblePluginSequence(t *testing.T) {
	code, _ := hex.DecodeString("201608ee20d04c1008a90160d0feb1fb9d0004ff")
	got := Disassemble(code, 0x080D, 20, nil)
	eq(t, texts(got), []string{
		"080D JSR $0816", "0810 INC $d020", "0813 JMP $0810", "0816 LDA #$01",
		"0818 RTS", "0819 BNE $0819", "081B LDA ($fb),Y", "081D STA $0400,X",
		"0820 .byte $ff",
	})
	// $FF $.. $.. needs 3 bytes; with only one left it becomes data.
	last := got[len(got)-1]
	if !last.Data || last.Text != ".byte $ff" || last.Size != 1 {
		t.Errorf("cut-short instruction: %+v", last)
	}
	cut := Disassemble([]byte{0x4c, 0x00}, 0x1000, 5, nil)
	if len(cut) != 1 || cut[0].Text != ".byte $4c,$00" {
		t.Errorf("cut JMP: %+v", cut)
	}
}

func TestDisassembleAddressingModes(t *testing.T) {
	code, _ := hex.DecodeString("0a" + "a5fb" + "b5fb" + "b6fb" + "adfffe" + "bdfffe" + "b9fffe" + "6c00ff" + "a1fb" + "00" + "a7fb" + "02")
	eq(t, texts(Disassemble(code, 0xC000, 99, nil)), []string{
		"C000 ASL A", "C001 LDA $fb", "C003 LDA $fb,X", "C005 LDX $fb,Y",
		"C007 LDA $feff", "C00A LDA $feff,X", "C00D LDA $feff,Y", "C010 JMP ($ff00)",
		"C013 LDA ($fb,X)", "C015 BRK", "C016 LAX $fb", "C018 JAM",
	})
}

func TestDisassembleBranchesAndWrap(t *testing.T) {
	// BNE -2 at $0819 loops to itself; BEQ +2 across a page; branch wrapping $FFFF.
	got := Disassemble([]byte{0xD0, 0xFE, 0xF0, 0x7F}, 0x08FD, 9, nil)
	eq(t, texts(got), []string{"08FD BNE $08fd", "08FF BEQ $0980"})
	if !got[1].HasTarget || got[1].Target != 0x0980 || got[1].Operand != 0x7F {
		t.Errorf("target: %+v", got[1])
	}
	// the address of an instruction wraps past $FFFF, and so does a branch target
	wrap := Disassemble([]byte{0xEA, 0xEA, 0x90, 0x10, 0xEA}, 0xFFFE, 9, nil)
	eq(t, texts(wrap), []string{"FFFE NOP", "FFFF NOP", "0000 BCC $0012", "0002 NOP"})
	back := Disassemble([]byte{0xD0, 0x80}, 0x0000, 1, nil) // -128 from $0002 wraps to $FF82
	eq(t, texts(back), []string{"0000 BNE $ff82"})
	// an operand that straddles $FFFF
	eq(t, texts(Disassemble([]byte{0xAD, 0x34, 0x12}, 0xFFFF, 1, nil)), []string{"FFFF LDA $1234"})
}

func TestDisassembleLabels(t *testing.T) {
	labels := map[uint16]string{0x0810: "loop", 0xD020: "border", 0x00FB: "ptr"}
	look := func(a uint16) (string, bool) { s, ok := labels[a]; return s, ok }
	code, _ := hex.DecodeString("ee20d0a5fb4c1008a9d0")
	got := Disassemble(code, 0x0810, 9, look)
	eq(t, texts(got), []string{"0810 INC border", "0813 LDA ptr", "0815 JMP loop", "0818 LDA #$d0"})
	if got[0].Label != "loop" || got[1].Label != "" {
		t.Errorf("labels at addresses: %q %q", got[0].Label, got[1].Label)
	}
	// immediate operands are never labels
	if got[3].HasTarget {
		t.Error("immediate has a target")
	}
}

func TestDisassembleDataRanges(t *testing.T) {
	var d DataRanges
	d.Add(0x0803, 0x080D) // 10 bytes: $0803..$080C
	d.Add(0x0808, 0x0810) // overlaps: merged
	d.Add(0x0900, 0x0900) // empty: ignored
	mem := make([]byte, 0x14)
	for i := range mem {
		mem[i] = 0xEA
	}
	got := DisassembleWith(mem, 0x0800, 40, nil, &d)
	eq(t, texts(got), []string{
		"0800 NOP", "0801 NOP", "0802 NOP",
		"0803 .byte $ea,$ea,$ea,$ea,$ea,$ea,$ea,$ea", // 8 bytes at most
		"080B .byte $ea,$ea,$ea,$ea,$ea",             // to the end of the merged range
		"0810 NOP", "0811 NOP", "0812 NOP", "0813 NOP",
	})
	if !got[3].Data || got[3].Size != 8 || got[4].Size != 5 {
		t.Errorf("data sizes: %d %d", got[3].Size, got[4].Size)
	}
	if _, ok := d.DataEnd(0x0802); ok {
		t.Error("0802 is not data")
	}
	if end, ok := d.DataEnd(0x080F); !ok || end != 0x0810 {
		t.Errorf("DataEnd(080F) = %x, %v", end, ok)
	}
	var top DataRanges
	top.Add(0xFFF0, 0x20000) // clamped to $10000
	if end, ok := top.DataEnd(0xFFFF); !ok || end != 0x10000 {
		t.Errorf("clamped end %x", end)
	}
}

func TestDisassembleBounds(t *testing.T) {
	if Disassemble(nil, 0, 5, nil) != nil || Disassemble([]byte{0xEA}, 0, 0, nil) != nil {
		t.Error("empty input should give nothing")
	}
	big := make([]byte, 3*0x10000)
	got := Disassemble(big, 0, 1<<30, nil)
	if len(got) == 0 {
		t.Error("no lines")
	}
	if len(got) > 0x10000 {
		t.Errorf("%d lines, more than the address space", len(got))
	}
}

func TestIllegalNames(t *testing.T) {
	code, _ := hex.DecodeString("a7fb87fbc7fbe7fb0750ab42")
	got := Disassemble(code, 0x1000, 9, nil)
	want := []string{"1000 LAX $fb", "1002 SAX $fb", "1004 DCP $fb", "1006 ISC $fb", "1008 SLO $50", "100A LXA #$42"}
	eq(t, texts(got), want)
}

func BenchmarkDisassemble(b *testing.B) {
	mem := make([]byte, 0x10000)
	for i := range mem {
		mem[i] = byte(i * 7)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Disassemble(mem, 0, 1<<20, nil)
	}
}
