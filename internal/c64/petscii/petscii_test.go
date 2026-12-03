package petscii

import "testing"

func TestRune(t *testing.T) {
	for _, tc := range []struct {
		p     byte
		upper rune // upper case / graphics set
		lower rune // lower case / upper case set
	}{
		{0x20, ' ', ' '}, {0x30, '0', '0'}, {0x41, 'A', 'a'}, {0x5A, 'Z', 'z'},
		{0x40, '@', '@'}, {0x5B, '[', '['}, {0x5C, '£', '£'}, {0x5D, ']', ']'},
		{0x5E, '↑', '↑'}, {0x5F, '←', '←'},
		{0x61, '♠', 'A'}, {0xC1, '♠', 'A'}, {0xD3, '♥', 'S'}, {0xDA, '♦', 'Z'},
		{0xDB, '┼', '┼'}, {0xDE, 'π', '◥'}, {0xFF, 'π', '◥'},
		{0xA0, ' ', ' '}, {0xA1, '▌', '▌'}, {0xBF, '▚', '▚'}, {0xE1, '▌', '▌'},
		{0x0D, Placeholder, Placeholder}, {0x93, Placeholder, Placeholder},
		{0x00, Placeholder, Placeholder}, {0x9F, Placeholder, Placeholder},
	} {
		if got := Rune(tc.p, false); got != tc.upper {
			t.Errorf("$%02X upper set: %q, want %q", tc.p, got, tc.upper)
		}
		if got := Rune(tc.p, true); got != tc.lower {
			t.Errorf("$%02X lower set: %q, want %q", tc.p, got, tc.lower)
		}
	}
}

func TestScreenCode(t *testing.T) {
	for _, tc := range []struct {
		code  byte
		lower bool
		want  rune
		rev   bool
	}{
		{0x00, false, '@', false}, {0x01, false, 'A', false}, {0x01, true, 'a', false},
		{0x41, true, 'A', false}, {0x41, false, '♠', false}, {0x81, false, 'A', true},
		{0xC1, true, 'A', true}, {0x20, false, ' ', false}, {0xA0, false, ' ', true},
		{0x1E, false, '↑', false}, {0x5E, false, 'π', false},
	} {
		got, rev := ScreenCode(tc.code, tc.lower)
		if got != tc.want || rev != tc.rev {
			t.Errorf("$%02X lower=%v: %q %v, want %q %v", tc.code, tc.lower, got, rev, tc.want, tc.rev)
		}
	}
}

func TestEveryPrintableCodeHasAGlyph(t *testing.T) {
	for _, lower := range []bool{false, true} {
		for c := 0; c < 256; c++ {
			if r, _ := ScreenCode(byte(c), lower); r == 0 {
				t.Errorf("screen code $%02X has no glyph (lower=%v)", c, lower)
			}
			if r := Rune(byte(c), lower); r == 0 {
				t.Errorf("PETSCII $%02X has no glyph (lower=%v)", c, lower)
			}
		}
	}
}

func TestToScreenCode(t *testing.T) {
	for _, tc := range []struct {
		p    byte
		code byte
		ok   bool
	}{
		{0x41, 0x01, true}, {0x61, 0x41, true}, {0xC1, 0x41, true}, {0xA1, 0x61, true},
		{0xE1, 0x61, true}, {0xFF, 0x5E, true}, {0x0D, 0, false}, {0x93, 0, false}, {0x20, 0x20, true},
	} {
		code, ok := ToScreenCode(tc.p)
		if code != tc.code || ok != tc.ok {
			t.Errorf("$%02X: $%02X %v, want $%02X %v", tc.p, code, ok, tc.code, tc.ok)
		}
	}
}

func TestStrings(t *testing.T) {
	if got := String([]byte{0x48, 0x49, 0x0D, 0x21}, false); got != "HI·!" {
		t.Fatal(got)
	}
	if got := String([]byte{0x48, 0x49}, true); got != "hi" {
		t.Fatal(got)
	}
	if got := ScreenString([]byte{0x08, 0x09, 0x20}, true); got != "hi " {
		t.Fatal(got)
	}
	if name, ok := ControlName(0x93); !ok || name != "CLR" {
		t.Fatal(name)
	}
	if _, ok := ControlName(0x41); ok {
		t.Fatal("0x41 is not a control code")
	}
}
