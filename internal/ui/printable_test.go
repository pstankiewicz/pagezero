package ui

import (
	"strings"
	"testing"
)

// Lines of source shown in result lists keep no control characters: a tab
// drew as a missing-glyph box.
func TestPrintableExpandsTabs(t *testing.T) {
	if got := printable("start\tlda #2"); got != "start"+strings.Repeat(" ", shownTabWidth)+"lda #2" {
		t.Fatalf("tab: %q", got)
	}
	if got := printable("a\x01b\x7fc"); got != "a b c" {
		t.Fatalf("control: %q", got)
	}
	if got := printable("plain ü"); got != "plain ü" {
		t.Fatalf("plain: %q", got)
	}
}

// The three parts of a Find in Files row (before, match, after) are each
// printable, so the highlight columns stay where they were.
func TestPrintableKeepsSegmentsApart(t *testing.T) {
	line := "start\tlda #2"
	lo, hi := 6, 9
	a, b, c := printable(line[:lo]), printable(line[lo:hi]), printable(line[hi:])
	if strings.ContainsAny(a+b+c, "\t") || b != "lda" {
		t.Fatalf("%q %q %q", a, b, c)
	}
}
