package view

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFitCompletionRow(t *testing.T) {
	long := strings.Repeat("x", 60)
	for _, c := range []struct {
		label, detail string
		cols          int
		wantL, wantD  string
	}{
		{"lda", "opcode", 20, "lda", "opcode"},
		{"lda", "", 2, "l…", ""},
		{long, "", 10, "xxxxxxxxx…", ""},
		{long, "byte", 24, strings.Repeat("x", 17) + "…", "byte"},
		{"short", strings.Repeat("d", 40), 20, "short", strings.Repeat("d", 12) + "…"},
		{long, strings.Repeat("d", 40), 30, strings.Repeat("x", 17) + "…", strings.Repeat("d", 9) + "…"},
		{long, "detail", 6, "xxxxx…", ""},
	} {
		l, d := fitCompletionRow(c.label, c.detail, c.cols)
		if l != c.wantL || d != c.wantD {
			t.Errorf("%q %q in %d: got %q %q, want %q %q", c.label[:min(len(c.label), 6)], c.detail[:min(len(c.detail), 6)], c.cols, l, d, c.wantL, c.wantD)
		}
		if n := utf8.RuneCountInString(l); d != "" && n+2+utf8.RuneCountInString(d) > c.cols || n > c.cols {
			t.Errorf("%d columns overflowed: %q %q", c.cols, l, d)
		}
	}
}
