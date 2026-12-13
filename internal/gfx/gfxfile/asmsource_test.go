package gfxfile

import (
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/source"
)

func TestWriteTextScreenAsm(t *testing.T) {
	s := gfx.NewTextScreen(gfx.TextECM)
	if err := s.Set(0, 0, 0xA1|0xF00); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		d    source.Dialect
		want []string
		not  []string
	}{
		{source.ACME, []string{"title_mode = 2", "title_border = 14", "title_background3 = 0", "\ntitle_screen\n", "\ntitle_colour\n", "        !byte $a1,$20,", "        !byte $0f,"}, []string{"title_screen:", ".const"}},
		{source.Tass64, []string{"        .byte $a1,", "\ntitle_screen\n", "; Text screen"}, []string{"!byte"}},
		{source.KickAss, []string{".const title_mode = 2", "\ntitle_screen:\n", "        .byte $a1,", "// Text screen"}, nil},
		{source.CA65, []string{"\ntitle_colour:\n", "        .byte $0f,"}, nil},
		{source.DASM, []string{"        dc.b $a1,"}, nil},
		{source.C, []string{"!byte"}, nil}, // not an assembler: written as ACME
	}
	for _, c := range cases {
		out, err := WriteTextScreenAsm(s, AsmOptions{Name: "title", Dialect: c.d})
		if err != nil {
			t.Fatal(err)
		}
		txt := string(out)
		for _, w := range c.want {
			if !strings.Contains(txt, w) {
				t.Errorf("%s: missing %q in\n%.400s", c.d, w, txt)
			}
		}
		for _, w := range c.not {
			if strings.Contains(txt, w) {
				t.Errorf("%s: unexpected %q", c.d, w)
			}
		}
		// 1000 bytes in rows of 16 make 63 rows for each of the two tables.
		if n := strings.Count(txt, "        "); n != 126 {
			t.Errorf("%s: %d data rows, want 126", c.d, n)
		}
	}
}

func TestWriteTextScreenAsmCRLFAndName(t *testing.T) {
	s := gfx.NewTextScreen(gfx.TextStandard)
	out, err := WriteTextScreenAsm(s, AsmOptions{CRLF: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ReplaceAll(string(out), "\r\n", ""), "\n") || !strings.Contains(string(out), "screen_screen\r\n") {
		t.Fatal("lines must all end with CR LF and the default name is screen")
	}
	if _, err := WriteTextScreenAsm(s, AsmOptions{Name: "a b"}); err == nil {
		t.Fatal("a bad label prefix must be refused")
	}
	if _, err := WriteTextScreenAsm(nil, AsmOptions{}); err == nil {
		t.Fatal("no screen must be refused")
	}
}
