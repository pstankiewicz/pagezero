package view

import (
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/editor/buffer"
)

func (h *harness) moveTo(line, col int) {
	e := h.ed
	x := float32(e.gutterW) + (float32(col)+0.5)*float32(e.advance)/64
	y := float32(line*e.lineH + e.lineH/2)
	h.router.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(x, y)})
	h.frame()
}

func hoverEvents(h *harness) []HoverEvent {
	var out []HoverEvent
	for _, ev := range h.ed.Events() {
		if he, ok := ev.(HoverEvent); ok {
			out = append(out, he)
		}
	}
	return out
}

func TestHoverAsksOncePerWordAndCloses(t *testing.T) {
	h := newHarness(t, "void f(void) {\n  say(\"x\");\n}\n")
	h.frame()
	h.moveTo(1, 3) // on "say"
	evs := hoverEvents(h)
	if len(evs) != 1 || evs[0].Start != len("void f(void) {\n  ") || evs[0].End != evs[0].Start+3 {
		t.Fatalf("events %+v", evs)
	}
	h.ed.ShowHover("void say (const char* s);\n\nPrint a string.\n\nio.h (cc65)", evs[0].Start)
	h.frame()
	if !h.ed.HoverOpen() {
		t.Fatal("popup not open")
	}
	h.moveTo(1, 4) // still "say": no new question, popup stays
	if evs := hoverEvents(h); len(evs) != 0 || !h.ed.HoverOpen() {
		t.Fatalf("events %+v open %v", evs, h.ed.HoverOpen())
	}
	h.moveTo(1, 6) // on the string quote: not a word
	if h.ed.HoverOpen() {
		t.Fatal("popup stays off the word")
	}
	h.moveTo(1, 3)
	if evs := hoverEvents(h); len(evs) != 1 {
		t.Fatalf("a second visit asks again, got %+v", evs)
	}
	h.ed.ShowHover("x", 0)
	h.press(key.NameLeftArrow, 0)
	if h.ed.HoverOpen() {
		t.Fatal("a key closes the popup")
	}
}

func TestHoverClosesWhenTheTextChanges(t *testing.T) {
	h := newHarness(t, "foo bar\n")
	h.ed.ShowHover("foo: a thing", 0)
	h.frame()
	if !h.ed.HoverOpen() {
		t.Fatal("not open")
	}
	_, _ = h.ed.Buf.Edit(0, 0, []byte("x"), buffer.Other)
	h.frame()
	if h.ed.HoverOpen() {
		t.Fatal("stale popup")
	}
	h.ed.ShowHover("", 0)
	h.ed.ShowHover("a", 1<<20)
	if h.ed.HoverOpen() {
		t.Fatal("bad arguments opened it")
	}
}

func TestWrapLinesAndWordAt(t *testing.T) {
	long := strings.Repeat("word ", 60)
	lines := wrapLines("sig\n"+long, 30)
	if len(lines) < 3 || len(lines) > hoverMaxRows {
		t.Fatalf("%d lines", len(lines))
	}
	for _, l := range lines {
		if len([]rune(l)) > 32 {
			t.Errorf("line too long: %q", l)
		}
	}
	if got := wrapLines(strings.Repeat("a\n", 100), 30); len(got) != hoverMaxRows {
		t.Errorf("rows %d", len(got))
	}
	h := newHarness(t, "ab_1 + cd")
	if s, e, ok := h.ed.WordAt(2); !ok || s != 0 || e != 4 {
		t.Errorf("WordAt = %d %d %v", s, e, ok)
	}
	if _, _, ok := h.ed.WordAt(5); ok {
		t.Error("a word on a plus")
	}
}
