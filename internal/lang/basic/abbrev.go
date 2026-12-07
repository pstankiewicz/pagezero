package basic

import "strings"

// Abbreviation returns the shortest way to type a BASIC V2 keyword with a
// shifted letter: the lower case letters, then the shifted one in upper case
// ("pO" for POKE, "pR" for PRINT#), or "?" for PRINT. It is the form that
// matchAbbreviation turns back into the keyword, so it follows the ROM: the
// first keyword of the table with those letters wins, which is why
// PRINT#, not PRINT, has pR. It returns "" for a keyword that has no
// abbreviation (TO, IF) and for words that are not in the table.
func Abbreviation(keyword string) string { return AbbreviationIn(nil, keyword) }

// AbbreviationIn is Abbreviation for the words of a dialect. Only BASIC V2
// and the words of BASIC 3.5 and 7.0 have one: in BASIC 7.0 the words of the
// prefix tables come first in the ROM, so pO is POT there and POKE needs
// poK.
func AbbreviationIn(d *Dialect, keyword string) string {
	keyword = strings.ToLower(keyword)
	if keyword == "print" {
		return "?"
	}
	var tok uint16
	found := false
	if d.IsMachine() {
		for _, w := range d.mt.words {
			if w.text == keyword {
				tok, found = w.tok, true
				break
			}
		}
	} else {
		for _, k := range Keywords {
			if k.Text == keyword {
				tok, found = uint16(k.Token), true
				break
			}
		}
	}
	if !found || keyword[0] < 'a' || keyword[0] > 'z' {
		return ""
	}
	// The last letter of a word is the word itself, not an abbreviation.
	for i := 1; i < len(keyword)-1; i++ {
		c := keyword[i]
		if c < 'a' || c > 'z' {
			break
		}
		typed := keyword[:i] + strings.ToUpper(string(c))
		if got, n := matchAbbreviation(d, []byte(typed)); n == len(typed) && got == tok {
			return typed
		}
	}
	return ""
}
