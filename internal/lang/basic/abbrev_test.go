package basic

import (
	"strings"
	"testing"
)

// TestAbbreviation checks the abbreviation that the help pages show: it
// tokenizes back to the keyword, it is the shortest such form, and the
// known ones are those of a real C64 (checked in a real VICE).
func TestAbbreviation(t *testing.T) {
	known := map[string]string{"poke": "pO", "print#": "pR", "print": "?", "input#": "iN", "input": "",
		"goto": "gO", "gosub": "goS", "restore": "reS", "return": "reT", "read": "rE", "rem": "", "to": "", "if": "",
		"then": "tH", "next": "nE", "peek": "pE", "pos": "", "left$": "leF", "tab(": "tA", "end": "eN"}
	for kw, want := range known {
		if got := Abbreviation(kw); got != want {
			t.Errorf("Abbreviation(%q) = %q, want %q", kw, got, want)
		}
	}
	for _, k := range Keywords {
		a := Abbreviation(k.Text)
		if a == "" || a == "?" {
			continue
		}
		prg, _, _ := Tokenize([]byte("10 "+a+"\n"), Options{})
		if prg[6] != k.Token {
			t.Errorf("%s: %q tokenizes to %#x, want %#x", k.Text, a, prg[6], k.Token)
		}
		if len(a) > 2 {
			// A shorter form would be another keyword's.
			short := a[:len(a)-2] + strings.ToUpper(a[len(a)-2:len(a)-1])
			if tok, n := matchAbbreviation(nil, []byte(short)); n == len(short) && byte(tok) == k.Token {
				t.Errorf("%s: %q is shorter than %q", k.Text, short, a)
			}
		}
	}
}
