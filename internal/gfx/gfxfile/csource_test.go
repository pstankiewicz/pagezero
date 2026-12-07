package gfxfile

import (
	"strings"
	"testing"

	"pagezero/internal/gfx"
)

func TestWriteTextScreenC(t *testing.T) {
	s := gfx.NewTextScreen(gfx.TextECM)
	if err := s.Set(0, 0, 0xA1|0xF00); err != nil {
		t.Fatal(err)
	}
	cs := gfx.NewCharset(false)
	out, err := WriteTextScreenC(s, COptions{Name: "title", Charset: cs})
	if err != nil {
		t.Fatal(err)
	}
	txt := string(out)
	for _, want := range []string{
		"#define TITLE_MODE 2", "#define TITLE_BORDER 14", "#define TITLE_BACKGROUND3 0",
		"const unsigned char title_screen[1000] = {", "const unsigned char title_colour[1000] = {",
		"const unsigned char title_charset[2048] = {", "    0xa1, 0x20,",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in\n%.400s", want, txt)
		}
	}
	if strings.Contains(txt, "\r") {
		t.Error("CR in an LF export")
	}
	// Colour values stay 4 bits even when the file kept upper nibbles.
	raw, err := gfx.NewTextScreenFrom(gfx.TextStandard, make([]byte, gfx.Cells), []byte(strings.Repeat("\xf7", gfx.Cells)), [5]byte{})
	if err != nil {
		t.Fatal(err)
	}
	out, _ = WriteTextScreenC(raw, COptions{})
	if strings.Contains(string(out), "0xf7") || !strings.Contains(string(out), "screen_colour") {
		t.Error("colour nibbles not masked or default name missing")
	}
	if strings.Contains(string(out), "_charset") {
		t.Error("charset written without being asked")
	}
	crlf, _ := WriteTextScreenC(s, COptions{CRLF: true})
	if strings.Count(string(crlf), "\r\n") != strings.Count(string(crlf), "\n") {
		t.Error("a bare LF in a CRLF export")
	}
	// Last element of an array has no comma; 1000 values means 1000 "0x".
	if n := strings.Count(txt[:strings.Index(txt, "title_colour")], "0x"); n != 1000 {
		t.Errorf("%d screen values", n)
	}
}

func TestWriteTextScreenCNames(t *testing.T) {
	s := gfx.NewTextScreen(gfx.TextStandard)
	for _, n := range []string{"1a", "a b", "a-b", "x;", strings.Repeat("a", MaxCName+1), "é"} {
		if _, err := WriteTextScreenC(s, COptions{Name: n}); err == nil {
			t.Errorf("name %q accepted", n)
		}
	}
	for _, n := range []string{"_a1", "A", strings.Repeat("a", MaxCName)} {
		if _, err := WriteTextScreenC(s, COptions{Name: n}); err != nil {
			t.Errorf("name %q: %v", n, err)
		}
	}
	if _, err := WriteTextScreenC(nil, COptions{}); err == nil {
		t.Error("nil screen accepted")
	}
}
