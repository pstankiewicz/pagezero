package view

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestBulbColumnAndClick(t *testing.T) {
	h := newHarness(t, "10 print\n20 poke 1,300\n30 end")
	h.frame()
	w0 := h.ed.gutterW
	h.ed.Marks = func(int) Mark { return MarkNone }
	h.ed.Bulb = func(line int) bool { return line == 1 }
	h.frame()
	if h.ed.bulbW <= 0 || h.ed.gutterW <= w0 {
		t.Fatalf("no bulb column: bulb %d gutter %d (was %d)", h.ed.bulbW, h.ed.gutterW, w0)
	}
	x := float32(h.ed.markW + h.ed.bulbW/2)
	// a click on line 1's bulb is reported and keeps the caret
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, float32(h.ed.lineH+h.ed.lineH/2))})
	h.frame()
	ev := h.ed.Events()
	want := BulbClick{Line: 1, At: image.Pt(h.ed.markW, 2*h.ed.lineH)}
	if len(ev) != 1 || ev[0] != want {
		t.Fatalf("events %+v, want %+v", ev, want)
	}
	if line, _ := h.ed.Caret(); line != 0 {
		t.Fatalf("the caret moved to line %d", line)
	}
	// a line without a bulb reports nothing, and no breakpoint either
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, float32(h.ed.lineH/2))})
	h.frame()
	if ev := h.ed.Events(); len(ev) != 0 {
		t.Fatalf("events %+v", ev)
	}
	h.ed.Bulb = nil
	h.frame()
	if h.ed.bulbW != 0 {
		t.Fatal("the column stays without Bulb")
	}
}
