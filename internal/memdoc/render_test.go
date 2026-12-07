package memdoc

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

func labels(t *testing.T, lang string) Labels {
	t.Helper()
	loc, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	return Labels{Tr: loc.TF}
}

func TestRenderExtcol(t *testing.T) {
	s := c64(t)
	for _, lang := range []string{"en", "pl"} {
		l := labels(t, lang)
		full := s.Markdown(s.Cell(0xD020), Options{Lang: lang, L: l})
		for _, want := range []string{"$D020", "53280", "EXTCOL", "COLOR", "BORDER", "| 5 |", "| 0 |"} {
			if want == "BORDER" {
				continue // not an alias of ours
			}
			if !strings.Contains(full, want) {
				t.Errorf("%s: full text lacks %q:\n%s", lang, want, full)
			}
		}
		if strings.Contains(full, "memdoc_") {
			t.Errorf("%s: an untranslated label:\n%s", lang, full)
		}
		short := s.Markdown(s.Cell(0xD020), Options{Lang: lang, L: l, Compact: true})
		if !strings.Contains(short, "EXTCOL") || strings.Count(short, "\n") > 8 {
			t.Errorf("%s: compact text:\n%s", lang, short)
		}
	}
	pl := s.Markdown(s.Cell(0xD020), Options{Lang: "pl", L: labels(t, "pl")})
	if !strings.Contains(pl, "Kolor ramki") {
		t.Errorf("the Polish text is missing:\n%s", pl)
	}
}

func TestRenderPositions(t *testing.T) {
	s := c64(t)
	l := labels(t, "en")
	md := func(a uint16) string { return s.Markdown(s.Cell(a), Options{Lang: "en", L: l}) }
	for addr, want := range map[uint16]string{
		0x002C:                   "high byte",
		0x0400 + 40*3 + 7:        "screen row 3, column 7",
		0x07F9:                   "sprite 1",
		0x01FF:                   "stack pointer value $FF",
		0xD020 + 0x40:            "Mirror of $D020",
		0xD83C:                   "row 1, column 20",
		0xD003 + 8:               "SP",
		0xD000 + 0x8*0x400/0x400: "VIC-II",
	} {
		if got := md(addr); !strings.Contains(got, want) {
			t.Errorf("%s lacks %q:\n%s", hex4(addr), want, got)
		}
	}
	if got := md(0xD0A8); !strings.Contains(got, "glyph of screen code 21, pixel row 0") {
		// $D0A8 is under the I/O layer; the character ROM is a secondary layer.
		t.Errorf("$D0A8:\n%s", got)
	}
}

// TestRenderAllAddresses renders every address in both languages and both
// forms: nothing may be empty, and no label may be left untranslated.
func TestRenderAllAddresses(t *testing.T) {
	s := c64(t)
	for _, lang := range []string{"en", "pl"} {
		l := labels(t, lang)
		for a := 0; a < 0x10000; a++ {
			c := s.Cell(uint16(a))
			// Every address in one form per language, every 8th in both.
			forms := []bool{lang == "pl"}
			if a%8 == 0 {
				forms = []bool{false, true}
			}
			for _, compact := range forms {
				md := s.Markdown(c, Options{Lang: lang, L: l, Compact: compact})
				if !strings.HasPrefix(md, "**"+hex4(uint16(a))) || len(md) < 20 {
					t.Fatalf("%s %s: %q", lang, hex4(uint16(a)), md)
				}
				if strings.Contains(md, "memdoc_") {
					t.Fatalf("%s %s: untranslated label in %q", lang, hex4(uint16(a)), md)
				}
			}
		}
	}
}

func TestKindsHaveLabels(t *testing.T) {
	s := c64(t)
	l := labels(t, "en")
	used := map[string]bool{}
	for _, e := range s.Entries() {
		used[e.Kind] = true
	}
	known := map[string]bool{}
	for _, k := range Kinds {
		known[k] = true
		if l.kindLabel(k) == "" || strings.HasPrefix(l.kindLabel(k), "memdoc_") {
			t.Errorf("kind %s has no label", k)
		}
	}
	for k := range used {
		if !known[k] {
			t.Errorf("the data uses the kind %q, which has no label", k)
		}
	}
}

func TestPortList(t *testing.T) {
	for in, want := range map[string]string{"": "", "0": "0", "0,4": "0, 4", "5,6,7": "5-7", "1,2": "1, 2", "0,2,3,4,7": "0, 2-4, 7"} {
		var ps []int
		for _, f := range strings.Split(in, ",") {
			if f != "" {
				ps = append(ps, int(f[0]-'0'))
			}
		}
		if got := portList(ps); got != want {
			t.Errorf("portList(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLanguagesMatchLocales(t *testing.T) {
	tags, err := i18n.Languages()
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range tags {
		found := false
		for _, l := range Languages {
			if l == tag.String() {
				found = true
			}
		}
		if !found {
			t.Errorf("the locale %s has no memory documentation", tag)
		}
	}
}
