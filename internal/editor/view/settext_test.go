package view

import (
	"testing"

	"gioui.org/io/key"
)

func TestSetTextIsOneUndoStep(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\n")
	h.ed.SetCaret(len("a\nb\nc\nd\n"))
	if h.ed.SetText([]byte("a\nb\nc\nd\n")) {
		t.Fatal("same text reported as changed")
	}
	if !h.ed.SetText([]byte("a\n  b\nc\n  d\n")) {
		t.Fatal("no change reported")
	}
	if got := h.text(); got != "a\n  b\nc\n  d\n" {
		t.Fatalf("text %q", got)
	}
	if off := h.ed.CaretOffset(); off != len(h.text()) {
		t.Fatalf("caret at the end moved to %d", off)
	}
	h.press("Z", key.ModShortcut)
	if got := h.text(); got != "a\nb\nc\nd\n" {
		t.Fatalf("one undo should restore, got %q", got)
	}
}
