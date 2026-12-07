package langedit

import (
	"strings"
	"testing"
)

func TestWrappedLines(t *testing.T) {
	md := "**$D020 · 53280 · EXTCOL**\n\n" + strings.Repeat("word ", 40) + "\n\n" +
		"| Bits | Name | Meaning |\n|---|---|---|\n| 3-0 | COLOR | " + strings.Repeat("colour ", 20) + " |\n| 7-4 | - | short |\n"
	lines := Hover{Markdown: md}.WrappedLines(60, 100)
	if len(lines) < 8 {
		t.Fatalf("%d lines: %+v", len(lines), lines)
	}
	if !lines[0].Bold || lines[0].Text != "$D020 · 53280 · EXTCOL" {
		t.Errorf("first line %+v", lines[0])
	}
	for _, l := range lines {
		if n := len([]rune(l.Text)); n > 60 {
			t.Errorf("line of %d columns: %q", n, l.Text)
		}
	}
	// The wrapped last column of the table lines up under its heading.
	var idx []int
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l.Text), "3-0") || strings.HasPrefix(l.Text, "  ") && strings.Contains(l.Text, "colour") {
			idx = append(idx, i)
		}
	}
	if len(idx) < 2 {
		t.Fatalf("the table row did not wrap: %+v", lines)
	}
	if got := lines[idx[1]].Text; !strings.HasPrefix(got, "        ") {
		t.Errorf("continuation not indented: %q", got)
	}
	// The limit.
	if got := (Hover{Markdown: strings.Repeat("a\n", 50)}).WrappedLines(40, 10); len(got) != 10 {
		t.Errorf("limit: %d lines", len(got))
	}
	// A very long word is cut, not looped on.
	if got := (Hover{Markdown: strings.Repeat("x", 500)}).WrappedLines(40, 100); len(got) != 13 {
		t.Errorf("long word: %d lines", len(got))
	}
}
