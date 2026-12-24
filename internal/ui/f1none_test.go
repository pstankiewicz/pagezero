package ui

import (
	"testing"

	"gioui.org/io/key"
)

// F1 with nothing under the caret shows a toast with a Help action (V60B-R5).
func TestF1NothingAtCaretToast(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "* = $c000\n\n  rts\n"}, "main.asm")
	h.s.ed.SetCaret(11)
	h.frame()
	h.press(key.NameF1, 0)
	h.frame()
	n := h.s.toastByKey("help_none")
	if n == nil || len(n.acts) != 1 {
		t.Fatalf("no toast with an action: %v", n)
	}
	n.acts[0].act()
	if !h.s.help.visible {
		t.Error("the action did not open the help panel")
	}
}
