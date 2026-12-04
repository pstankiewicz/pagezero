package view

import (
	"testing"

	"gioui.org/io/key"
)

func TestChangeColumnIsAskedForVisibleLinesOnly(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\ne\n")
	asked := map[int]int{}
	h.ed.Change = func(line int) ChangeMark {
		asked[line]++
		switch line {
		case 0:
			return ChangeAdded
		case 1:
			return ChangeModified | ChangeDelBelow
		case 2:
			return ChangeDelAbove
		case 3:
			return ChangeRemoved
		}
		return 0
	}
	h.frame()
	if asked[0] == 0 || asked[4] == 0 {
		t.Errorf("asked %v", asked)
	}
	if len(asked) > h.ed.Buf.Lines() {
		t.Errorf("asked for lines outside the text: %v", asked)
	}
}

func TestReadOnlyBufferRefusesEdits(t *testing.T) {
	h := newHarness(t, "lda #0\nrts")
	h.ed.Buf.SetReadOnly(true)
	h.press(key.NameEnd, key.ModShortcut)
	h.typeText("x")
	h.press(key.NameReturn, 0)
	h.press(key.NameDeleteBackward, 0)
	h.press("Z", key.ModShortcut)
	h.ed.InsertText("more")
	if got := h.text(); got != "lda #0\nrts" {
		t.Fatalf("text %q", got)
	}
	if h.ed.Buf.Modified() {
		t.Error("modified")
	}
	h.ed.Buf.SetReadOnly(false)
	h.typeText("!")
	if got := h.text(); got != "lda #0\nrts!" {
		t.Fatalf("text %q after unlocking", got)
	}
}
