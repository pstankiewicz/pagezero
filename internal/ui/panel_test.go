package ui

import "testing"

func TestTestsOnlyKeysShowT(t *testing.T) {
	if got := testsOnlyKeys(""); got != "T" {
		t.Errorf("no shortcut: %q", got)
	}
	if got := testsOnlyKeys("Ctrl+X"); got != "Ctrl+X, T" {
		t.Errorf("shortcut: %q", got)
	}
}
