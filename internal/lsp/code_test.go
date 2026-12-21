package lsp

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanCode(t *testing.T) {
	long := strings.Repeat("é", 100) // 2 bytes each, would be cut inside a rune
	for _, c := range []struct{ in, want string }{
		{`"abc"`, "abc"},
		{"a\x00b\x1b[31mc\n", "ab[31mc"},
		{"a\xffb\xc3", "ab"},
	} {
		if got := cleanCode(c.in); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
	got := cleanCode(long)
	if len(got) > 64 || !utf8.ValidString(got) || len(got) < 63 {
		t.Errorf("long code: %d bytes valid=%v", len(got), utf8.ValidString(got))
	}
}
