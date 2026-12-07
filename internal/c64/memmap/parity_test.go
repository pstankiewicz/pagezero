package memmap

// The rest of test_memory_map of tests/c64_asm/test_opcodes_map.py of the
// c64_asm plugin of C64 Studio for Untitled 3000 (MIT License, Copyright (c)
// 2026 Marcin Staniszczak and contributors); see THIRD_PARTY_NOTICES.md.

import (
	"strings"
	"testing"
)

func TestParityMirror(t *testing.T) {
	// $D040 mirrors the VIC-II registers. The plugin says "VIC-II registers
	// (repeated every 64 bytes) (+$40)"; PageZero names the register it
	// mirrors (differs by design: more precise).
	n, d := Describe(0xD040)
	if n != "SP0X" || !strings.Contains(d, "mirror of $D000") {
		t.Errorf("$D040: %q %q", n, d)
	}
	// $F000: the plugin knows nothing about it (None); PageZero names the
	// KERNAL ROM there (differs by design: a fuller map).
	if n, d := Describe(0xF000); n != "KERNAL ROM" || d == "" {
		t.Errorf("$F000: %q %q", n, d)
	}
}
