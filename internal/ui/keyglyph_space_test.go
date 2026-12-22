package ui

import "testing"

func TestSpaceKeyGlyphs(t *testing.T) {
	if got, want := spaceKeyGlyphs("⌥⇧⌘H"), "⌥\u2009⇧\u2009⌘\u2009H"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := spaceKeyGlyphs("Ctrl+Alt+H"); got != "Ctrl+Alt+H" {
		t.Fatalf("got %q", got)
	}
}
