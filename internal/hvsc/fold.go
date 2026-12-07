// Package hvsc reads the user's local copy of the High Voltage SID Collection:
// it indexes the tree of .sid files (title, author and path, in a worker, with
// caps, cancellable, cached in the user's cache folder), searches the index,
// and parses the two documents the collection ships, STIL.txt (comments) and
// Songlengths.md5 (song lengths). Nothing is downloaded and nothing here runs
// until the caller asks: the package has no init work and no goroutine of its
// own that outlives a call.
package hvsc

import (
	"unicode"
	"unicode/utf8"
)

// Fold lowercases s and removes diacritics, for searching: "Łukasz" and
// "lukasz" are the same, as are "Müller" and "MULLER". It is linear in the
// length of s. Characters it has no mapping for are only lowercased.
func Fold(s string) string {
	return string(AppendFold(make([]byte, 0, len(s)), s))
}

// AppendFold appends Fold(s) to dst. Invalid UTF-8 bytes are kept as they are.
func AppendFold(dst []byte, s string) []byte {
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			dst = append(dst, c)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			dst = append(dst, c)
			i++
			continue
		}
		i += n
		dst = appendFoldRune(dst, r)
	}
	return dst
}

// AppendFoldBytes is AppendFold for a byte slice.
func AppendFoldBytes(dst, s []byte) []byte {
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			dst = append(dst, c)
			i++
			continue
		}
		r, n := utf8.DecodeRune(s[i:])
		if r == utf8.RuneError && n == 1 {
			dst = append(dst, c)
			i++
			continue
		}
		i += n
		dst = appendFoldRune(dst, r)
	}
	return dst
}

func appendFoldRune(dst []byte, r rune) []byte {
	if m, ok := foldMap(r); ok {
		return append(dst, m...)
	}
	return utf8.AppendRune(dst, unicode.ToLower(r))
}

// foldMap maps the Latin letters with diacritics (Latin-1 Supplement, Latin
// Extended-A and a few of Extended-B and Additional) to ASCII.
func foldMap(r rune) (string, bool) {
	switch {
	case r >= 0xC0 && r <= 0xFF:
		return latin1Fold[r-0xC0], latin1Fold[r-0xC0] != ""
	case r >= 0x100 && r <= 0x17F:
		return latinAFold[r-0x100], latinAFold[r-0x100] != ""
	}
	switch r {
	case 0x1CD, 0x1CE:
		return "a", true
	case 0x218, 0x219:
		return "s", true
	case 0x21A, 0x21B:
		return "t", true
	case 0x1E9E:
		return "ss", true
	}
	return "", false
}

// Latin-1 Supplement from U+00C0: the upper-case letters, the multiplication
// sign (no mapping), the lower-case letters, the division sign.
var latin1Fold = [64]string{
	"a", "a", "a", "a", "a", "a", "ae", "c", "e", "e", "e", "e", "i", "i", "i", "i",
	"d", "n", "o", "o", "o", "o", "o", "", "o", "u", "u", "u", "u", "y", "th", "ss",
	"a", "a", "a", "a", "a", "a", "ae", "c", "e", "e", "e", "e", "i", "i", "i", "i",
	"d", "n", "o", "o", "o", "o", "o", "", "o", "u", "u", "u", "u", "y", "th", "y",
}

// Latin Extended-A from U+0100.
var latinAFold = [128]string{
	"a", "a", "a", "a", "a", "a", "c", "c", "c", "c", "c", "c", "c", "c", "d", "d",
	"d", "d", "e", "e", "e", "e", "e", "e", "e", "e", "e", "e", "g", "g", "g", "g",
	"g", "g", "g", "g", "h", "h", "h", "h", "i", "i", "i", "i", "i", "i", "i", "i",
	"i", "i", "ij", "ij", "j", "j", "k", "k", "k", "l", "l", "l", "l", "l", "l", "l",
	"l", "l", "l", "n", "n", "n", "n", "n", "n", "n", "n", "n", "o", "o", "o", "o",
	"o", "o", "oe", "oe", "r", "r", "r", "r", "r", "r", "s", "s", "s", "s", "s", "s",
	"s", "s", "t", "t", "t", "t", "t", "t", "u", "u", "u", "u", "u", "u", "u", "u",
	"u", "u", "u", "u", "w", "w", "y", "y", "y", "z", "z", "z", "z", "z", "z", "s",
}
