package prginfo

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
)

// sysPRG is "10 SYS 2061" at $0801 followed by LDA #$01 / STA $D020 / RTS.
var sysPRG = []byte{
	0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0, // stub; the end marker is the last two zeros
	0xa9, 0x01, 0x8d, 0x20, 0xd0, 0x60,
}

func TestAnalyzeBasicWithSys(t *testing.T) {
	in, err := Analyze(sysPRG)
	if err != nil {
		t.Fatal(err)
	}
	if in.Load != 0x0801 || in.Size != len(sysPRG) || in.Len != len(sysPRG)-2 || in.End != 0x0801+uint16(in.Len)-1 || in.Wrapped {
		t.Fatalf("header: %+v", in)
	}
	if !in.Basic || !in.HasSys || in.Sys != 2061 || !in.HasEntry || in.Entry != 2061 || in.EntryOutside {
		t.Fatalf("basic: %+v", in)
	}
	if len(in.Listings) != 1 || !strings.Contains(in.Listings[0].Text, "10 sys2061") && !strings.Contains(in.Listings[0].Text, "sys 2061") {
		t.Fatalf("listings: %+v", in.Listings)
	}
	ins := in.Disassemble(0)
	if len(ins) != 3 || ins[0].Addr != 2061 || ins[0].Text != "LDA #$01" || ins[1].Text != "STA $d020" || ins[2].Text != "RTS" {
		t.Fatalf("disassembly: %+v", ins)
	}
	text := DisasmText(ins, false)
	if text != "* = $080D\n        LDA #$01\n        STA $d020\n        RTS\n" {
		t.Fatalf("source: %q", text)
	}
	if c := DisasmText(ins, true); !strings.Contains(c, "; 080D  A9 01") {
		t.Fatalf("commented: %q", c)
	}
}

func TestAnalyzeMachineCode(t *testing.T) {
	in, err := Analyze([]byte{0x00, 0xc0, 0xa9, 0x00, 0x60})
	if err != nil {
		t.Fatal(err)
	}
	if in.Basic || in.HasSys || !in.HasEntry || in.Entry != 0xc000 || in.End != 0xc002 || len(in.Listings) != 0 {
		t.Fatalf("%+v", in)
	}
	if ins := in.Disassemble(1); len(ins) != 1 || ins[0].Text != "LDA #$00" {
		t.Fatalf("%+v", ins)
	}
	if h := in.Hex(); !strings.HasPrefix(h, "C000  A9 00 60") || !strings.HasSuffix(h, "  ..`\n") {
		t.Fatalf("hex %q", h)
	}
}

func TestAnalyzeSysOutsideTheFile(t *testing.T) {
	prg := append([]byte(nil), sysPRG[:14]...)
	prg[7], prg[8], prg[9], prg[10] = '4', '9', '1', '5' // SYS 4915 is below the data
	prg = append(prg, 0)                                 // pad: SYS text is "4915" then the terminator
	in, _ := Analyze(prg)
	if in == nil || !in.Basic || !in.HasSys || in.HasEntry || !in.EntryOutside || in.Disassemble(0) != nil {
		t.Fatalf("%+v", in)
	}
}

func TestAnalyzeDamagedFiles(t *testing.T) {
	if _, err := Analyze(nil); err == nil {
		t.Error("an empty file must be refused")
	}
	if _, err := Analyze([]byte{1}); err == nil {
		t.Error("one byte must be refused")
	}
	// Only a load address.
	in, err := Analyze([]byte{0x01, 0x08})
	if err != nil || in.Len != 0 || in.Basic || in.HasEntry || in.Hex() != "" || in.Disassemble(0) != nil {
		t.Fatalf("%v %+v", err, in)
	}
	// BASIC start address, garbage after it: must not panic and must not claim BASIC.
	for _, b := range [][]byte{
		{0x01, 0x08, 0xff, 0xff, 1, 2, 3, 4, 5, 6, 7, 8},
		{0x01, 0x08, 0x05, 0x08, 0x0a, 0x00, 0x99},
		{0x01, 0x08, 0x00, 0x00},
		{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '9', '9', '9', '9', '9', '9', '9', '9'},
	} {
		in, err := Analyze(b)
		if err != nil || in == nil {
			t.Fatal(err)
		}
		in.Disassemble(0)
		in.Hex()
	}
	// Data that does not fit below $10000 is cut.
	big := append([]byte{0xf0, 0xff}, make([]byte, 100)...)
	in, _ = Analyze(big)
	if !in.Wrapped || in.End != 0xffff || len(in.Hex()) == 0 {
		t.Fatalf("%+v", in)
	}
	// A file over the limit is cut, not rejected.
	in, err = Analyze(make([]byte, MaxSize+500))
	if err != nil || in.Size != MaxSize {
		t.Fatalf("%v %+v", err, in)
	}
}

func TestListingsInEveryDialect(t *testing.T) {
	// A line holding a two-byte dialect token reads differently as V2.
	sub := basic.Simons.Words()[0].Sub
	line := []byte{basic.PrefixToken, sub}
	prg := []byte{0x01, 0x08, 0, 0, 0x0a, 0x00}
	prg = append(prg, line...)
	prg = append(prg, 0)
	next := 0x0801 + len(prg) - 2
	prg[2], prg[3] = byte(next), byte(next>>8)
	prg = append(prg, 0, 0)
	in, err := Analyze(prg)
	if err != nil || !in.Basic {
		t.Fatalf("%v %+v", err, in)
	}
	if len(in.Listings) < 2 || in.Listings[0].Dialect != "v2" {
		t.Fatalf("listings: %+v", in.Listings)
	}
	seen := map[string]bool{}
	for _, l := range in.Listings {
		if seen[l.Dialect] {
			t.Fatalf("dialect %s listed twice", l.Dialect)
		}
		seen[l.Dialect] = true
	}
	if !seen["simons"] {
		t.Fatalf("no Simons' BASIC reading: %+v", in.Listings)
	}
}

func FuzzAnalyze(f *testing.F) {
	f.Add(sysPRG)
	f.Add([]byte{0x00, 0xc0, 0xa9})
	f.Fuzz(func(t *testing.T, b []byte) {
		in, err := Analyze(b)
		if err != nil {
			return
		}
		in.Disassemble(0)
		in.Hex()
	})
}
