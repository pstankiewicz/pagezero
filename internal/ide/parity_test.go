package ide

// Cases ported from test_expressions, test_bad_expressions and test_ops of
// tests/c64_asm/test_debug_pro.py of the c64_asm plugin of C64 Studio for
// Untitled 3000 (MIT License, Copyright (c) 2026 Marcin Staniszczak and
// contributors). Where PageZero's syntax differs by design the case says so.

import (
	"testing"

	"pagezero/internal/debuginfo"
	"pagezero/internal/vice/binmon"
)

func labelsInfo(t *testing.T) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	text := "al C:d020 .border\nal C:080d .start\nal 000900 .counter\nnonsense\nal C:zzzz .bad\n"
	if err := b.Parse(debuginfo.VICELabels, []byte(text)); err != nil {
		t.Fatal(err)
	}
	return b.Info()
}

func TestParityWatchExpressions(t *testing.T) {
	in := labelsInfo(t)
	for _, c := range []struct {
		text       string
		addr       uint16
		length     int
		differs    string // why the plugin's value is not PageZero's, if so
		pluginAddr uint16
		pluginLen  int
	}{
		{text: "$D020", addr: 0xD020, length: 1},
		{text: "53280", addr: 0xD020, length: 1},
		{text: "0xd020", addr: 0xD020, length: 1},
		{text: "$0400-$07E7", addr: 0x400, length: 0x7E7 - 0x400 + 1},
		{text: "$0400..$07e7", addr: 0x400, length: 0x7E7 - 0x400 + 1},
		{text: "border", addr: 0xD020, length: 1},
		{text: "start-$0810", addr: 0x80D, length: 4},
		// PageZero reads label+N as "N bytes from the label" ($0400+40 in the
		// documentation of ParseWatch); the plugin adds N to the address.
		{text: "border+1", addr: 0xD020, length: 1, differs: "label+N is a length", pluginAddr: 0xD021, pluginLen: 1},
		// the plugin widens a label to its size (counter is 2 bytes there);
		// VICE's label files carry no sizes, so PageZero watches one byte
		{text: "counter", addr: 0x900, length: 1, differs: "label size unknown", pluginAddr: 0x900, pluginLen: 2},
	} {
		w, err := ParseWatch(in, c.text)
		if err != nil {
			if c.differs != "" {
				continue
			}
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		if w.Addr != c.addr || w.Len != c.length {
			t.Errorf("%q: got $%04X len %d, want $%04X len %d", c.text, w.Addr, w.Len, c.addr, c.length)
		}
	}
	// %1010: a binary address is the plugin's; PageZero now reads it too, as
	// every address prompt shares the memory documentation's resolver.
	if a, err := ParseAddr(in, "%1010"); err != nil || a != 10 {
		t.Errorf("%%1010 = %d, %v", a, err)
	}
}

func TestParityBadWatchExpressions(t *testing.T) {
	in := labelsInfo(t)
	long := ""
	for i := 0; i < 65; i++ {
		long += "x"
	}
	for _, text := range []string{"", "$10000", "$0500-$0400", long, "lda #1", "$zz", "missing", "--------------------------------------"} {
		if _, err := ParseWatch(in, text); err == nil {
			t.Errorf("%q accepted", text)
		}
	}
	// "border+q": the length must be a number
	if _, err := ParseWatch(in, "border+q"); err == nil {
		t.Error("border+q accepted")
	}
}

func TestParityWatchOps(t *testing.T) {
	in := labelsInfo(t)
	for _, c := range []struct {
		text string
		mode binmon.CPUOp
	}{
		{"w $d020", binmon.OpStore},
		{"rw $d020", binmon.OpLoad | binmon.OpStore},
		{"x $d020", binmon.OpExec},
		{"rwx $d020", binmon.OpLoad | binmon.OpStore | binmon.OpExec},
		{"$d020", binmon.OpLoad | binmon.OpStore}, // the default
	} {
		w, err := ParseWatch(in, c.text)
		if err != nil || w.Mode != c.mode {
			t.Errorf("%q: mode %v, %v; want %v", c.text, w.Mode, err, c.mode)
		}
	}
	for _, bad := range []string{"q $d020", "rwxq $d020", "z $d020"} {
		if _, err := ParseWatch(in, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// "W" (a capital) and "rwxr" (a repeat) are errors in the plugin; PageZero
	// folds case and ignores repeats (differs by design).
}
