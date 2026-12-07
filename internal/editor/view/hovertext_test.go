package view

import (
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
)

func TestShowHoverTextAndText(t *testing.T) {
	h := newHarness(t, "foo bar\n")
	h.ed.ShowHoverText("foo: a thing\nsecond", 0, 3)
	h.frame()
	if !h.ed.HoverShown() || h.ed.HoverText() != "foo: a thing\nsecond" {
		t.Fatalf("shown %v text %q", h.ed.HoverShown(), h.ed.HoverText())
	}
	_, _ = h.ed.Buf.Edit(0, 0, []byte("x"), buffer.Other)
	h.frame()
	if h.ed.HoverShown() || h.ed.HoverText() != "" {
		t.Fatal("stale help")
	}
	h.ed.ShowHoverText("", 0, 3)
	h.ed.ShowHoverText("a", 1<<20, 1<<20+1)
	if h.ed.HoverShown() {
		t.Fatal("bad arguments opened it")
	}
	h.ed.ShowHoverText(strings.Repeat("x", hoverMaxText*2), 0, 3)
	if len(h.ed.HoverText()) > hoverMaxText+16*len("…") {
		t.Errorf("text not capped: %d", len(h.ed.HoverText()))
	}
}

func TestWrapLinesAndWordAt(t *testing.T) {
	long := strings.Repeat("word ", 60)
	lines := wrapLines("sig\n"+long, 30)
	if len(lines) < 3 || len(lines) > maxHoverRows {
		t.Fatalf("%d lines", len(lines))
	}
	for _, l := range lines {
		if len([]rune(l)) > 32 {
			t.Errorf("line too long: %q", l)
		}
	}
	if got := wrapLines(strings.Repeat("a\n", 100), 30); len(got) != maxHoverRows {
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
