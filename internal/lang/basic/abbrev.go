package basic

import "strings"

// Abbreviation returns the shortest way to type a BASIC V2 keyword with a
// shifted letter: the lower case letters, then the shifted one in upper case
// ("pO" for POKE, "pR" for PRINT#), or "?" for PRINT. It is the form that
// matchAbbreviation turns back into the keyword, so it follows the ROM: the
// first keyword of the table with those letters wins, which is why
// PRINT#, not PRINT, has pR. It returns "" for a keyword that has no
// abbreviation (TO, IF) and for words that are not in the table.
func Abbreviation(keyword string) string {
	keyword = strings.ToLower(keyword)
	if keyword == "print" {
		return "?"
	}
	for _, k := range Keywords {
		if k.Text != keyword {
			continue
		}
		if k.Text[0] < 'a' || k.Text[0] > 'z' {
			return ""
		}
		// The last letter of a word is the word itself, not an abbreviation.
		for i := 1; i < len(k.Text)-1; i++ {
			c := k.Text[i]
			if c < 'a' || c > 'z' {
				break
			}
			typed := k.Text[:i] + strings.ToUpper(string(c))
			if tok, n := matchAbbreviation(nil, []byte(typed)); n == len(typed) && byte(tok) == k.Token {
				return typed
			}
		}
		return ""
	}
	return ""
}
