package ui

import (
	"testing"

	"gioui.org/io/key"
)

// The chooser holds the keyboard on open but draws no focus frame until a key
// is pressed (V60B-P9).
func TestTutorialChooserFocusFrameAfterKey(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "* = $c000\n  rts\n"}, "main.asm")
	h.s.openTutorials()
	h.frame()
	h.frame()
	if h.s.tut.kbd {
		t.Fatal("the focus frame shows before any key")
	}
	h.press(key.NameTab, 0)
	h.frame()
	if !h.s.tut.kbd {
		t.Fatal("a key did not turn the focus frame on")
	}
	h.s.openTutorials()
	if h.s.tut.kbd {
		t.Fatal("opening again keeps the focus frame")
	}
}
