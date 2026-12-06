package pettext

import (
	"testing"

	"pagezero/internal/c64/pixfont"
)

func TestScanBasicEscapes(t *testing.T) {
	line := []byte(`10 print "{clr}{red}hi{CBM-A}{bogus}{3 clr}"`)
	got := Scan(line, Options{Mode: Basic, Lower: true}, nil)
	if len(got) != 3 {
		t.Fatalf("spans = %+v", got)
	}
	for i, want := range []string{"{clr}", "{red}", "{CBM-A}"} {
		if s := string(line[got[i].Start:got[i].End]); s != want {
			t.Fatalf("span %d = %q, want %q", i, s, want)
		}
	}
}

func TestScanOutsideStringUntouched(t *testing.T) {
	if got := Scan([]byte(`10 a{clr}=1: rem x`), Options{Mode: Basic}, nil); len(got) != 0 {
		t.Fatalf("spans outside a string: %+v", got)
	}
	if got := Scan([]byte(`"x"`), Options{}, nil); got != nil {
		t.Fatal("None must scan nothing")
	}
}

func TestScanUpperSetShowsLetters(t *testing.T) {
	got := Scan([]byte(`"aB1"`), Options{Mode: Basic}, nil)
	if len(got) != 2 {
		t.Fatalf("spans = %+v", got)
	}
	ba, _ := Bitmap(got[0].R)
	bb, _ := Bitmap(got[1].R)
	capA, _ := pixfont.Glyph('A')
	if ba != capA {
		t.Error("lower case a shows as capital A in the upper case set")
	}
	capB, _ := pixfont.Glyph('B')
	if bb == capB {
		t.Error("capital B is a graphic in the upper case set")
	}
}

func TestControlCodeIsReversed(t *testing.T) {
	r := CodeCell(0x93, true)
	b, ok := Bitmap(r)
	if !ok {
		t.Fatal("no bitmap")
	}
	plain, _ := Bitmap(r &^ 0x80)
	if b != plain.Reverse() {
		t.Fatal("control codes must be drawn reversed")
	}
}

func TestEscapeRoundTrip(t *testing.T) {
	for c := 1; c < 256; c++ {
		if c == '"' {
			continue
		}
		line := []byte(`"` + Escape(byte(c)) + `"`)
		got := Scan(line, Options{Mode: Basic, Lower: true}, nil)
		if len(got) != 1 {
			t.Fatalf("code $%02x: escape %q not recognised", c, line)
		}
		if got[0].R != CodeCell(byte(c), true) {
			t.Fatalf("code $%02x: wrong cell", c)
		}
	}
}

func TestKeyCode(t *testing.T) {
	cases := []struct {
		name             string
		ctrl, cbm, shift bool
		want             byte
		ok               bool
	}{
		{"1", true, false, false, 0x90, true},
		{"3", true, false, false, 0x1C, true},
		{"9", true, false, false, 0x12, true},
		{"0", true, false, false, 0x92, true},
		{"1", false, true, false, 0x81, true},
		{"A", false, true, false, 0xB0, true},
		{"A", false, false, true, 0xC1, true},
		{"A", false, false, false, 0, false},
	}
	for _, c := range cases {
		got, ok := KeyCode(c.name, c.ctrl, c.cbm, c.shift)
		if got != c.want || ok != c.ok {
			t.Errorf("%+v: got $%02x %v", c, got, ok)
		}
	}
}

func TestInsertText(t *testing.T) {
	if s, ok := InsertText(0x93, Basic, "", true); !ok || s != "{clr}" {
		t.Fatalf("basic: %q %v", s, ok)
	}
	if s, ok := InsertText(0x93, Asm, "acme", true); !ok || s != `",$93,"` {
		t.Fatalf("acme in string: %q %v", s, ok)
	}
	if s, ok := InsertText(0x93, Asm, "acme", false); !ok || s != "$93" {
		t.Fatalf("acme outside: %q %v", s, ok)
	}
	if _, ok := InsertText(0x93, Asm, "kickass", true); ok {
		t.Fatal("kickass string cannot take a list")
	}
	if s, _ := InsertText(0x93, Asm, "64tass", true); s != "{clr}" {
		t.Fatalf("64tass: %q", s)
	}
}

func TestEntries(t *testing.T) {
	es := Entries(false)
	if len(es) != 254 {
		t.Fatalf("entries = %d", len(es))
	}
	for _, e := range es {
		if _, ok := Bitmap(e.R); !ok {
			t.Fatalf("no bitmap for %s", e.Name)
		}
	}
}

func TestInString(t *testing.T) {
	l := []byte(`print "ab" x`)
	if !InString(l, 8) || InString(l, 11) || InString(l, 3) {
		t.Fatal("InString wrong")
	}
}
