package view

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestGutterClickReportsLineAndKeepsCaret(t *testing.T) {
	h := newHarness(t, "lda #0\nsta $d020\nrts")
	h.ed.Marks = func(line int) Mark {
		if line == 1 {
			return MarkBreak
		}
		return MarkNone
	}
	h.frame()
	if h.ed.markW <= 0 {
		t.Fatal("no breakpoint column")
	}
	y := float32(h.ed.lineH + h.ed.lineH/2)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(h.ed.markW)/2, y)})
	h.frame()
	ev := h.ed.Events()
	if len(ev) != 1 || ev[0] != (GutterClick{Line: 1}) {
		t.Fatalf("events %+v", ev)
	}
	if line, _ := h.ed.Caret(); line != 0 {
		t.Fatalf("the caret moved to line %d", line)
	}
	// A click in the text still moves the caret and reports nothing.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(h.ed.gutterW+20), y)})
	h.frame()
	if ev := h.ed.Events(); len(ev) != 0 {
		t.Fatalf("events %+v", ev)
	}
	if line, _ := h.ed.Caret(); line != 1 {
		t.Fatalf("caret on line %d", line)
	}
}
