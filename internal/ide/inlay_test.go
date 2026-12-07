package ide

import "testing"

func TestInlayAsm(t *testing.T) {
	syms := map[string]int64{"border": 0xD020, "start": 0xC000, "base": 0x0400}
	env := InlayEnv{
		Symbol: func(n string) (int64, bool) { v, ok := syms[n]; return v, ok },
		Tr: func(id string, d map[string]any) string {
			if id == "inlay_bytes" {
				return itoa(d["N"].(int)) + " bytes"
			}
			return id
		},
	}
	cases := []struct{ row, want string }{
		{"border = $d020", "= 53280"},
		{"count = 40", "= $0028"},
		{"screen = base + 40*2", "= $0450 · 1104"},
		{"start:", "$C000"},
		{"start", "$C000"},
		{"@local", ""},
		{"\tlda #1", ""},
		{"unknown = foo+1", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := InlayAsm(c.row, env); got != c.want {
			t.Errorf("%q: got %q, want %q", c.row, got, c.want)
		}
	}
	// A label with an instruction shows the address of the line; data shows its size.
	e2 := env
	e2.Cell = func() (int, int, bool) { return 0xC010, 3, true }
	if got := InlayAsm("loop lda $d020", e2); got != "$C010" {
		t.Errorf("loop: %q", got)
	}
	if got := InlayAsm("\t!byte 1,2,3", e2); got != "3 bytes" {
		t.Errorf("data: %q", got)
	}
	e2.Cell = func() (int, int, bool) { return 0xC010, 1, true }
	if got := InlayAsm("\t.byte 7", e2); got != "inlay_byte" {
		t.Errorf("one byte: %q", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func TestInlayCAndProg8(t *testing.T) {
	env := InlayEnv{}
	for row, want := range map[string]string{
		"#define VIC 0xD000":        "= 53248",
		"#define SIZE 40  // cols":  "= $0028",
		"#define SQ(x) ((x)*(x))":   "",
		"#define EMPTY":             "",
		"int x = 5;":                "",
		"#define BORDER (0xD020+1)": "= $D021 · 53281",
	} {
		if got := InlayC(row, env); got != want {
			t.Errorf("C %q: got %q, want %q", row, got, want)
		}
	}
	for row, want := range map[string]string{
		"    const uword SCREEN = $0400": "= 1024",
		"const ubyte W = 40 ; width":     "= $0028",
		"ubyte x = 3":                    "",
	} {
		if got := InlayProg8(row, env); got != want {
			t.Errorf("Prog8 %q: got %q, want %q", row, got, want)
		}
	}
}

func TestInlayDataSizeWithoutAssembly(t *testing.T) {
	env := InlayEnv{Tr: func(id string, d map[string]any) string {
		if id == "inlay_bytes" {
			return itoa(d["N"].(int)) + " bytes"
		}
		return id
	}}
	for row, want := range map[string]string{
		"tbl\t!byte 1,2,3 ; three": "3 bytes",
		"\t.byte $01, \"ab,c\", 7": "6 bytes",
		"\t.word $c000, $d000":     "4 bytes",
		"\t!fill 16, 0":            "16 bytes",
		"\t.text \"hello\"":        "5 bytes",
		"\t.byte":                  "",
	} {
		if got := InlayAsm(row, env); got != want {
			t.Errorf("%q: got %q, want %q", row, got, want)
		}
	}
}
