package addrref

import (
	"os"
	"testing"

	"pagezero/internal/cheaders"
)

// TestRealCC65Headers: in C the names come from the headers that define them.
// It runs only where cc65 is installed.
func TestRealCC65Headers(t *testing.T) {
	var include string
	for _, p := range []string{os.Getenv("CC65_INC"), "/opt/homebrew/share/cc65/include", "/usr/share/cc65/include", "/usr/local/share/cc65/include"} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p + "/c64.h"); err == nil {
			include = p
			break
		}
	}
	if include == "" {
		t.Skip("cc65 headers not found")
	}
	x := cheaders.Build(include)
	env := Env{
		Symbol: func(name string) (SymInfo, bool) {
			if e, ok := x.Lookup(name); ok && e.Kind == cheaders.KindMacro && e.HasValue {
				return SymInfo{Value: e.Value}, true
			}
			return SymInfo{}, false
		},
		Field: func(base, path string) (int64, bool) {
			a, _, _, ok := x.FieldAt(base, path)
			return a, ok
		},
		Base: func(name string) (int64, bool) {
			if b, ok := x.Bases[name]; ok {
				return b.Addr, true
			}
			return 0, false
		},
	}
	for src, addr := range map[string]int{
		"  VIC.bord|ercolor = 1;\n":         0xD020,
		"  VIC.bg|color0 = 1;\n":            0xD021,
		"  CIA1.pr|a = 0;\n":                0xDC00,
		"  SID.flt_c|trl = 0;\n":            0xD417,
		"  POKE(CO|LOR_RAM, 1);\n":          0xD800,
		"  *(char*)(COLOR_RAM+4|0) = 1;\n":  0xD828,
		"  x = *(unsigned char*)0xD0|20;\n": 0xD020,
	} {
		refs := resolve(t, LangC, src, env)
		if len(refs) == 0 || !refs[0].Known || refs[0].Addr != addr {
			t.Errorf("%q: %+v, want $%04X", src, refs, addr)
		}
	}
	// A name the headers do not define is not a built-in name in C.
	if refs := resolve(t, LangC, "  x = EXT|COL;\n", env); len(refs) != 0 {
		t.Errorf("EXTCOL in C: %+v", refs)
	}
}
