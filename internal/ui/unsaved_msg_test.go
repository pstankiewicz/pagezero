package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// TestUnsavedMessagePlural: one unsaved file never reads "1 files".
func TestUnsavedMessagePlural(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		one := unsavedMessage(tr, 1, "a.asm", false)
		if !strings.Contains(one, "a.asm") || strings.Contains(one, "1 ") || strings.Contains(one, "{{") {
			t.Errorf("%s one: %q", lang, one)
		}
		many := unsavedMessage(tr, 3, "a, b, c", true)
		if !strings.Contains(many, "3") || !strings.Contains(many, "a, b, c") {
			t.Errorf("%s many: %q", lang, many)
		}
	}
	tr, _ := i18n.New("en")
	if got := unsavedMessage(tr, 1, "a.asm", false); strings.Contains(got, "files") {
		t.Errorf("plural in singular: %q", got)
	}
}
