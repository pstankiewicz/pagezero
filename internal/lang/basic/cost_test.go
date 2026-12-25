package basic

import "testing"

// Known lines with their exact cost: the bytes in memory (link, number,
// tokens, zero), the LIST length and the keyword tokens.
func TestLineCostKnownLines(t *testing.T) {
	cases := []struct {
		src                string
		size, list, tokens int
	}{
		// FOR I = 1 TO 10 : PRINT I : NEXT: 81 49 B2 31 A4 31 30 3A 99 49 3A 82.
		{"10 fori=1to10:printi:next", 5 + 12, 3 + 22, 5},
		{"10 ?\"hi\"", 5 + 5, 3 + 9, 1},
		// REM keeps the rest as text: 8F and " PRINT".
		{"10 rem print", 5 + 7, 3 + 9, 1},
		// A control code is one byte and one character on the screen.
		{"10 print\"{clr}\"", 5 + 4, 3 + 8, 1},
		{"63999 a=1", 5 + 3, 6 + 3, 1},
		// A Simons' BASIC word is two bytes ($64 and its number) and one token.
		{"#dialect simons\n10 hires 0,1", 5 + 6, 3 + 9, 1},
	}
	for _, c := range cases {
		_, lines, _ := Tokenize([]byte(c.src), Options{})
		if len(lines) != 1 {
			t.Fatalf("%q: %d lines", c.src, len(lines))
		}
		l := lines[0]
		if l.Size != c.size || l.ListLen != c.list || l.Tokens != c.tokens {
			t.Errorf("%q: size %d list %d tokens %d, want %d %d %d", c.src, l.Size, l.ListLen, l.Tokens, c.size, c.list, c.tokens)
		}
	}
}

func TestSpanCostTiles(t *testing.T) {
	text := []byte(`a=1:print"x:y":b=2`)
	type span struct{ s, e, bytes, list, tokens int }
	spans := []span{{0, 4, 4, 4, 1}, {4, 14, 6, 10, 1}, {14, len(text), 4, 4, 1}}
	sb, sl, stok := 0, 0, 0
	for _, sp := range spans {
		b, l, tk := SpanCost(nil, text, sp.s, sp.e)
		if b != sp.bytes || l != sp.list || tk != sp.tokens {
			t.Errorf("[%d,%d): %d %d %d, want %d %d %d", sp.s, sp.e, b, l, tk, sp.bytes, sp.list, sp.tokens)
		}
		sb, sl, stok = sb+b, sl+l, stok+tk
	}
	b, l, tk := SpanCost(nil, text, 0, len(text))
	if sb != b || sl != l || stok != tk {
		t.Errorf("spans add up to %d %d %d, the line is %d %d %d", sb, sl, stok, b, l, tk)
	}
	// A span inside a REM stays text: no tokens.
	rem := []byte("rem a:print")
	if b, _, tk := SpanCost(nil, rem, 5, len(rem)); b != 6 || tk != 0 {
		t.Errorf("REM tail: %d bytes %d tokens, want 6 and 0", b, tk)
	}
	// Bounds are clamped.
	if b, l, tk := SpanCost(nil, text, -3, 999); b != 14 || l != 18 || tk != 3 {
		t.Errorf("clamped: %d %d %d", b, l, tk)
	}
}
