package view

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func (h *harness) rightClick(line, col int) {
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary, Position: h.point(line, col)})
	h.frame()
}

func contextEvents(h *harness) []ContextMenuEvent {
	var out []ContextMenuEvent
	for _, ev := range h.ed.Events() {
		if c, ok := ev.(ContextMenuEvent); ok {
			out = append(out, c)
		}
	}
	return out
}

func TestRightClickAsksForAMenu(t *testing.T) {
	h := newHarness(t, "lda $d020\nsta $d021\n")
	h.frame()
	h.rightClick(1, 6)
	evs := contextEvents(h)
	if len(evs) != 1 {
		t.Fatalf("events: %+v", evs)
	}
	want := h.ed.Buf.LineStart(1) + 6
	if evs[0].Offset != want || h.ed.CaretOffset() != want {
		t.Errorf("offset %d caret %d, want %d", evs[0].Offset, h.ed.CaretOffset(), want)
	}
	if evs[0].At.X < h.ed.gutterW || evs[0].At.Y < h.ed.lineH {
		t.Errorf("point %v", evs[0].At)
	}
}

func TestRightClickInsideASelectionKeepsIt(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("lda [$d020]\n")
	h.rightClick(0, 6)
	if got := contextEvents(h); len(got) != 1 {
		t.Fatalf("events: %+v", got)
	}
	h.check("lda [$d020]\n")
	// Outside it the caret moves and the selection goes.
	h.rightClick(0, 1)
	contextEvents(h)
	h.check("l|da $d020\n")
}

func TestRightClickInTheGutterDoesNothing(t *testing.T) {
	h := newHarness(t, "lda $d020\n")
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary, Position: f32.Pt(2, float32(h.ed.lineH/2))})
	h.frame()
	if got := contextEvents(h); len(got) != 0 {
		t.Errorf("events: %+v", got)
	}
}

func TestRequestContextMenuUsesTheCaret(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("lda $d0|20\n")
	h.ed.RequestContextMenu()
	evs := contextEvents(h)
	if len(evs) != 1 || evs[0].Offset != h.ed.CaretOffset() {
		t.Fatalf("events: %+v", evs)
	}
	if evs[0].At.Y != h.ed.lineH {
		t.Errorf("the menu should open under the caret's line: %v", evs[0].At)
	}
}
