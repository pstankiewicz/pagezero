package ui

import "testing"

func TestWrapWords(t *testing.T) {
	got := wrapWords("aaa bbb ccc ddd", 8, 2)
	if len(got) != 2 || got[0] != "aaa bbb" || got[1] != "ccc ddd" {
		t.Fatalf("got %q", got)
	}
	if got := wrapWords("short", 8, 2); len(got) != 1 {
		t.Fatalf("got %q", got)
	}
}
