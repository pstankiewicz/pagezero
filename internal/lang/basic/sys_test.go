package basic

// Cases ported from test_sys_address of tests/c64_asm/test_debug_pro.py of the
// c64_asm plugin of C64 Studio for Untitled 3000 (MIT License, Copyright (c)
// 2026 Marcin Staniszczak and contributors).

import (
	"encoding/hex"
	"testing"
)

func TestSysAddress(t *testing.T) {
	for _, c := range []struct {
		name, prg string
		want      uint16
		ok        bool
	}{
		{"sys 2061", "01080c080a009e32303631000000a200", 2061, true},
		{"sys (49152)", "01080c080a009e20283439313532290000", 49152, true},
		{"no basic line", "00c0a900", 0, false},
		{"print, not sys", "01080c080a00992231220000", 0, false},
		{"five digits over 65535", "01080c080a009e39393939390000", 0, false},
		{"no digits", "01080c080a009e41424300000000", 0, false},
		{"short", "0108", 0, false},
	} {
		prg, err := hex.DecodeString(c.prg)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := SysAddress(prg)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %d, %v; want %d, %v", c.name, got, ok, c.want, c.ok)
		}
	}
	// the program built from text starts at 2061 as well
	prg, _, _ := Tokenize([]byte("10 sys 2061\n"), Options{})
	if got, ok := SysAddress(prg); !ok || got != 2061 {
		t.Errorf("tokenized: %d %v", got, ok)
	}
}
