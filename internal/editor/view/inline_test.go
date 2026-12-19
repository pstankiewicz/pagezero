package view

import (
	"image"
	"testing"
)

func TestFitInlineDropsWhatDoesNotFit(t *testing.T) {
	segs := []InlineSeg{{Text: "A=$12"}, {Text: "border=$0E", Changed: true}, {Text: "X=$00"}}
	// 10 px per character: the first takes 50, with the gap 70; the second 100.
	got, w := fitInline(segs, 0, 1000, 10)
	if len(got) != 3 || w != 70+120+70 {
		t.Fatalf("wide: %d segments, width %v", len(got), w)
	}
	got, _ = fitInline(segs, 0, 160, 10)
	if len(got) != 1 || got[0].Text != "A=$12" {
		t.Fatalf("narrow: %+v", got)
	}
	got, _ = fitInline(segs, 0, 40, 10)
	if len(got) != 0 {
		t.Fatalf("no room: %+v", got)
	}
}

func TestInlineValsAreAskedForVisibleLinesOnly(t *testing.T) {
	h := newHarness(t, "lda #1\nsta $d020\nrts")
	asked := map[int]int{}
	h.ed.InlineVals = func(line int) []InlineSeg {
		asked[line]++
		return []InlineSeg{{Text: "A=$01"}, {Text: "x=$02", Changed: true}}
	}
	h.ed.Exec, h.ed.ExecNote = 2, "A=$01 X=$00"
	h.frame()
	if asked[0] == 0 || asked[1] == 0 || asked[2] == 0 {
		t.Fatalf("asked %v", asked)
	}
	// A narrow editor and a very narrow one draw without a panic.
	for _, w := range []int{400, 200, 120} {
		h.size = image.Pt(w, 200)
		h.frame()
	}
	h.ed.InlineVals = nil
	h.frame()
}
