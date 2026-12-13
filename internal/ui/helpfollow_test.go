package ui

import "testing"

// F1 opens the help of the word at the caret, the panel follows the caret
// while it is open, and F1 again closes it.
func TestHelpPanelFollowsCaretAndToggles(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tlda #1\n\tsta $d020\n"}, "main.asm")
	s := h.s
	h.at("lda")
	s.helpSymbol()
	if !s.help.visible || !s.help.follow {
		t.Fatal("F1 did not open a following panel")
	}
	first := s.help.title
	h.at("$d020")
	h.frame()
	if s.help.title == first || !s.help.follow || !s.help.visible {
		t.Fatalf("panel did not follow the caret: %q (was %q)", s.help.title, first)
	}
	// A word without help keeps the page.
	cur := s.help.title
	s.fgroup().cur().ed.SetCaret(0)
	h.frame()
	if s.help.title != cur {
		t.Fatalf("page changed to %q on a blank spot", s.help.title)
	}
	s.helpSymbol()
	if s.help.visible || s.help.follow {
		t.Fatal("F1 did not close the panel")
	}
	// Other pages do not follow.
	s.showHelp("x", "text")
	h.at("lda")
	h.frame()
	if s.help.title != "x" {
		t.Fatal("a page that is not caret help followed the caret")
	}
}
