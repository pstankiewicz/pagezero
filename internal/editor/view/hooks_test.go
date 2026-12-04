package view

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
)

// A second view of a buffer keeps its carets in place when the first view
// edits, undoes and redoes.
func TestSharedBufferViewsFollowEdits(t *testing.T) {
	h := newHarness(t, "one\ntwo\nthree\nfour\n")
	other := New(h.ed.Buf, h.ed.HL, h.ed.Shaper)
	defer other.Close()
	other.SetCarets([]buffer.Sel{{Anchor: 8, Head: 8}, {Anchor: 14, Head: 17}})

	h.ed.SetCaret(0)
	h.typeText("xx\n") // 3 bytes at offset 0
	got := other.Carets()
	if len(got) != 2 || got[0].Head != 11 || got[1].Anchor != 17 || got[1].Head != 20 {
		t.Fatalf("after typing: %+v", got)
	}
	h.press("Z", key.ModShortcut) // undo
	got = other.Carets()
	if got[0].Head != 8 || got[1].Anchor != 14 || got[1].Head != 17 {
		t.Fatalf("after undo: %+v", got)
	}
	// Deleting the text around a caret puts it at the deletion's start.
	h.ed.SetCarets([]buffer.Sel{{Anchor: 4, Head: 12}})
	h.press(key.NameDeleteBackward, 0)
	if got = other.Carets(); got[0].Head != 4 {
		t.Fatalf("after delete: %+v", got)
	}
}

func TestClampAllCarets(t *testing.T) {
	h := newHarness(t, "abc\ndef\n")
	h.ed.SetCarets([]buffer.Sel{{Anchor: 1, Head: 1}, {Anchor: 5, Head: 7}})
	h.ed.Carets() // keep the carets, then shrink the text without the editor knowing
	h.ed.Buf.Edit(2, 8, nil, buffer.Other)
	h.ed.Clamp()
	for _, c := range h.ed.Carets() {
		if c.Anchor > h.ed.Buf.Len() || c.Head > h.ed.Buf.Len() {
			t.Fatalf("not clamped: %+v", c)
		}
	}
}
