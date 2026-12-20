package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// An explicit command that opens a panel moves the keyboard into it; Escape
// closes or leaves it and the editor gets the keyboard back (ux-principles 6.2).
// A panel that follows the caret (F1 help) keeps the keyboard in the editor.

func TestHelpSymbolKeepsTheKeyboardInTheEditor(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	h.frame()
	h.s.runCommand(ide.CmdHelpSymbol)
	for range 4 {
		h.frame()
	}
	hp := &h.s.help
	if !hp.visible {
		t.Fatal("no help for the word at the caret")
	}
	// The panel follows the caret, so the keyboard stays in the editor.
	if h.router.Source().Focused(hp) {
		t.Fatal("the following Help panel took the keyboard")
	}
	h.typeText("Q")
	if !strings.Contains(h.text(), "Q") {
		t.Fatalf("typing did not reach the editor: %q", h.text())
	}
}

func TestSnapshotsCommandTakesTheKeyboardAndEscapeGivesItBack(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.frame()
	r.s.runCommand(ide.CmdSnapshotList)
	for range 4 {
		r.frame()
	}
	d := r.s.dbg
	if d.tab != tabSnapshots || !r.router.Source().Focused(&d.tag) {
		t.Fatalf("tab %v: the Snapshots panel did not take the keyboard", d.tab)
	}
	before := r.text()
	r.typeText("Z")
	if r.text() != before {
		t.Fatal("typing reached the editor while the Snapshots panel has the keyboard")
	}
	r.press(key.NameEscape, 0)
	r.frame()
	r.typeText("Q")
	if !strings.Contains(r.text(), "Q") {
		t.Fatalf("the editor did not get the keyboard back: %q", r.text())
	}
}
