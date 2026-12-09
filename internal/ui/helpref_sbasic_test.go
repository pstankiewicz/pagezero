package ui

import (
	"strings"
	"testing"
)

func TestF1StructuredWords(t *testing.T) {
	for _, c := range []struct {
		line, at, title string
	}{
		{"proc draw(x)", "proc", "PROC"},
		{"end function", "function", "FUNCTION"},
		{"  select case k$", "case", "SELECT"},
		{"  case else", "case", "SELECT"},
		{"until x > 3", "until", "REPEAT"},
		{"  local a, b$", "local", "LOCAL"},
		{"print x", "print", "PRINT"},
	} {
		for _, lang := range []string{"en", "pl"} {
			doc, ok := sbasicHelpAt(lang, c.line, strings.Index(c.line, c.at)+1)
			if !ok || doc.Title != c.title || doc.Markdown == "" {
				t.Errorf("%s %q: %v %q", lang, c.line, ok, doc.Title)
			}
		}
	}
	if _, ok := sbasicHelpAt("en", "proc = 1", 1); ok {
		t.Error("a variable named proc has a page")
	}
}
