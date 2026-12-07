package pixfont

import (
	"testing"

	"pagezero/internal/c64/petscii"
)

func TestASCIICovered(t *testing.T) {
	for r := rune(0x20); r < 0x7F; r++ {
		b, ok := Glyph(r)
		if !ok {
			t.Errorf("no glyph for %q", r)
		}
		if r != ' ' && b == (Bitmap{}) {
			t.Errorf("glyph %q is empty", r)
		}
	}
}

func TestGlyphsDistinct(t *testing.T) {
	seen := map[Bitmap]rune{}
	for r := rune(0x21); r < 0x7F; r++ {
		b, _ := Glyph(r)
		if o, dup := seen[b]; dup {
			t.Errorf("%q and %q share a glyph", r, o)
		}
		seen[b] = r
	}
}

func TestMarginsStayFree(t *testing.T) {
	// Text glyphs leave the left and right column of the cell empty.
	for r := range ascii {
		b, _ := Glyph(r)
		for y, row := range b {
			if row&0x81 != 0 {
				t.Errorf("%q row %d touches the cell edge: %08b", r, y, row)
			}
		}
	}
}

func TestEveryScreenCodeHasAGlyph(t *testing.T) {
	for _, lower := range []bool{false, true} {
		for c := 0; c < 128; c++ {
			r, _ := petscii.ScreenCode(byte(c), lower)
			if _, ok := Glyph(r); !ok {
				t.Errorf("screen code $%02x (lower %v): no glyph for %q", c, lower, r)
			}
		}
	}
}

func TestKeyRoundTrip(t *testing.T) {
	b, _ := Glyph('A')
	if FromKey(b.Key()) != b {
		t.Fatal("key does not round trip")
	}
	if b.Reverse().Reverse() != b {
		t.Fatal("reverse is not an involution")
	}
}

func TestParseRowCount(t *testing.T) {
	for r, s := range ascii {
		n := 1
		for _, c := range s {
			if c == '/' {
				n++
			}
		}
		if s != "" && n > Cell {
			t.Errorf("%q has %d rows", r, n)
		}
	}
}
