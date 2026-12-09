package basic

import (
	"bytes"
	"strings"
	"testing"
)

// The X16's tokens against the ROM's tables (token2.s, tokens.s) and its
// search order: BASIC V2's words first, then the $CE table.
func TestX16Tokens(t *testing.T) {
	cases := []struct {
		src  string
		body []byte
	}{
		{"10 screen 128", []byte{0xce, 0x86, ' ', '1', '2', '8'}},
		{"10 color 1,6", []byte{0xce, 0x8d, ' ', '1', ',', '6'}},
		{"10 vpoke 1,$b000,0", []byte{0xce, 0x84, ' ', '1', ',', '$', 'B', '0', '0', '0', ',', '0'}},
		{"10 cls", []byte{0xce, 0x90}},
		{"10 bank 1", []byte{0xce, 0x98, ' ', '1'}},
		{"10 sleep 60", []byte{0xce, 0xaf, ' ', '6', '0'}},
		{"10 linput# 1,a$", []byte{0xce, 0xb3, ' ', '1', ',', 'A', '$'}},
		{"10 linput a$", []byte{0xce, 0xb4, ' ', 'A', '$'}},
		{"10 hbload", []byte{0xce, 0xc1}},
		{"10 x=vpeek(1,0)", []byte{'X', 0xb2, 0xce, 0xd0, '(', '1', ',', '0', ')'}},
		{"10 a$=hex$(255)", []byte{'A', '$', 0xb2, 0xce, 0xd5, '(', '2', '5', '5', ')'}},
		{"10 x=mod(7,3)", []byte{'X', 0xb2, 0xce, 0xde, '(', '7', ',', '3', ')'}},
		{"10 print joy(1)", []byte{0x99, ' ', 0xce, 0xd4, '(', '1', ')'}},
		// BASIC V2's words are the same bytes and win: "go" before "goto"
		// is V2's own business, "poke" stays $97.
		{"10 poke 1,2", []byte{0x97, ' ', '1', ',', '2'}},
		{"10 goto 10", []byte{0x89, ' ', '1', '0'}},
		{"10 rem color", []byte{0x8f, ' ', 'C', 'O', 'L', 'O', 'R'}},
		{"10 print \"cls\"", []byte{0x99, ' ', '"', 'C', 'L', 'S', '"'}},
	}
	for _, c := range cases {
		prg, _, diags := Tokenize([]byte(c.src+"\n"), Options{Dialect: X16})
		if HasErrors(diags) || prg == nil {
			t.Fatalf("%q: %v", c.src, diags)
		}
		if prg[0] != 0x01 || prg[1] != 0x08 {
			t.Errorf("%q: load address % x", c.src, prg[:2])
		}
		body := prg[6 : len(prg)-3]
		if !bytes.Equal(body, c.body) {
			t.Errorf("%q: % x, want % x", c.src, body, c.body)
		}
	}
}

// Every word of the X16 table lists back as it was written, and a number
// the table does not have lists as its bytes.
func TestX16RoundTrip(t *testing.T) {
	var src strings.Builder
	n := 10
	for _, w := range X16.Words() {
		src.WriteString(itoa(n) + " " + w.Text + "\n")
		n += 10
	}
	if got := len(X16.Words()); got != 66+15 {
		t.Fatalf("%d words", got)
	}
	prg, _, diags := Tokenize([]byte(src.String()), Options{Dialect: X16})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	out, err := DetokenizeDialect(prg, X16)
	if err != nil {
		t.Fatal(err)
	}
	var listed strings.Builder // petcat's listing right-aligns the numbers
	for _, l := range strings.SplitAfter(string(out), "\n") {
		listed.WriteString(strings.TrimLeft(l, " "))
	}
	if listed.String() != src.String() {
		t.Errorf("round trip:\n%s\nwant\n%s", listed.String(), src.String())
	}
	odd := []byte{0x01, 0x08, 0x07, 0x08, 0x0a, 0x00, 0xce, 0xc5, 0x00, 0x00, 0x00}
	if out, err := DetokenizeDialect(odd, X16); err != nil || !strings.Contains(string(out), "($cec5)") {
		t.Errorf("unknown number: %q %v", out, err)
	}
	if w, ok := X16.Lookup("movspr"); !ok || w.Token != 0xcebd {
		t.Errorf("movspr: %+v", w)
	}
	if d, ok := DialectByID("cx16"); !ok || d != X16 || d.LoadAddress() != 0x0801 {
		t.Errorf("cx16: %v", d)
	}
	// $0801 is no hint of the X16: the caller's dialect stands.
	if DetectDialect(prg) != nil {
		t.Error("an $0801 program is guessed to be X16 BASIC")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
