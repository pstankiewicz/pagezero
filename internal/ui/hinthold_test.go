package ui

import "testing"

// A hint toast does not show over a dialog and comes back after it (V60B-R7).
func TestHintToastHeldWhileDialogOpen(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "* = $c000\n  rts\n"}, "main.asm")
	h.frame()
	h.frame()
	if h.s.toastByKey("hint") == nil {
		t.Skip("no hint is due in this state")
	}
	h.s.openRoutines()
	h.frame()
	h.frame()
	if h.s.toastByKey("hint") != nil {
		t.Fatal("the hint shows over the Routines dialog")
	}
	h.s.closeRoutines()
	h.frame()
	h.frame()
	if h.s.toastByKey("hint") == nil {
		t.Fatal("the hint did not come back")
	}
	h.s.gp.visible = true
	h.frame()
	h.frame()
	if h.s.toastByKey("hint") != nil {
		t.Fatal("the hint shows over the Git panel")
	}
}
