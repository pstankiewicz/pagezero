package ui

import (
	"strconv"
	"strings"
)

// plural is "N things" with the plural form of the language: the texts
// base_one, base_few and base_many take the count as {{.N}} (Polish: 1, 2-4
// but not 12-14, and the rest; English repeats the plural for the last two).
func (s *state) plural(base string, n int) string {
	return s.pluralWith(base, n, map[string]any{"N": n})
}

// pluralWith is plural for a whole sentence: d has the other values the text
// takes (and N, the count).
func (s *state) pluralWith(base string, n int, d map[string]any) string {
	switch plCount(n) {
	case 0:
		return s.tr.TF(base+"_one", d)
	case 1:
		return s.tr.TF(base+"_few", d)
	}
	return s.tr.TF(base+"_many", d)
}

// num writes a formatted number in the language's way: Polish has a decimal
// comma where English has a point. Every number with a fraction in a 1.5 view
// goes through it (or through decimal).
func (s *state) num(text string) string {
	if b, _ := s.tr.Language().Base(); b.String() == "pl" {
		return strings.ReplaceAll(text, ".", ",")
	}
	return text
}

// decimal formats f with prec digits after the point (-1: as few as it
// takes) in the language's way.
func (s *state) decimal(f float64, prec int) string {
	return s.num(strconv.FormatFloat(f, 'f', prec, 64))
}
