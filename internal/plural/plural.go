// Package plural picks the singular or the plural of an English noun for
// text that is written in English only (generated files, assembler errors).
// Text shown in the UI goes through i18n instead, with its own plural forms.
package plural

import "strconv"

// Word returns one for n == 1 and other for any other number.
func Word(n int, one, other string) string {
	if n == 1 {
		return one
	}
	return other
}

// Count returns "N one" for 1 and "N other" for any other number.
func Count(n int, one, other string) string {
	return strconv.Itoa(n) + " " + Word(n, one, other)
}
