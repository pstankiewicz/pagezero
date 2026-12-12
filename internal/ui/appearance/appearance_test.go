package appearance

import "testing"

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in         string
		dark, good bool
	}{
		{"'prefer-dark'\n", true, true},
		{"'prefer-light'\r\n", false, true},
		{"'default'\n", false, true},
		{"", false, false},
		{"'something'", false, false},
		{"error", false, false},
	} {
		d, ok := Parse(c.in)
		if d != c.dark || ok != c.good {
			t.Errorf("Parse(%q) = %v, %v", c.in, d, ok)
		}
	}
}
