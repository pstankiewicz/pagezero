package ui

// plural is "N things" with the plural form of the language: the texts
// base_one, base_few and base_many take the count as {{.N}} (Polish: 1, 2-4
// but not 12-14, and the rest; English repeats the plural for the last two).
func (s *state) plural(base string, n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF(base+"_one", d)
	case 1:
		return s.tr.TF(base+"_few", d)
	}
	return s.tr.TF(base+"_many", d)
}
