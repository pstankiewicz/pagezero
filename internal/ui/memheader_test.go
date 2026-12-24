package ui

import (
	"strings"
	"testing"
)

func TestStripMemHeader(t *testing.T) {
	md := "**$D020 · 53280 · EXTCOL** · VIC-II\n\n**I/O area** · EXTCOL\nBorder colour."
	got := stripMemHeader(md, 0xd020)
	if !strings.HasPrefix(got, "53280 · VIC-II\n\n**I/O area**") || strings.Contains(got, "EXTCOL**") && strings.Contains(got, "$D020") {
		t.Errorf("got %q", got)
	}
	// A note before the header stays; text with no header is untouched.
	if got := stripMemHeader("note\n\n**$0001 · 1**\n\nx", 1); got != "note\n\n1\n\nx" {
		t.Errorf("note: %q", got)
	}
	if got := stripMemHeader("plain", 1); got != "plain" {
		t.Errorf("plain: %q", got)
	}
}
