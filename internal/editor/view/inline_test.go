package view

import (
	"image"
	"testing"

	"gioui.org/gpu/headless"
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

// An annotation after a line never reaches the gutter or the text before it,
// scrolled or not (V60C-P17).
func TestInlineValsStayRightOfTheText(t *testing.T) {
	h := newHarness(t, "10 print 1\n20 goto 10\n")
	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	shot := func() *image.RGBA {
		h.frame()
		if err := w.Frame(&h.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.Size()})
		if err := w.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	for _, left := range []int{0, 3, 8, 40} {
		h.ed.InlineVals = nil
		h.ed.left = left
		base := shot()
		h.ed.InlineVals = func(line int) []InlineSeg { return []InlineSeg{{Text: "A=$00"}, {Text: "X=$01"}} }
		with := shot()
		// Row of line 0, left of where its text ends (and the gutter).
		end := h.ed.gutterW + int(h.ed.colX(h.ed.colOf[len(h.ed.line)]))
		end = max(end, h.ed.gutterW)
		for y := 0; y < h.ed.lineH; y++ {
			for x := 0; x < min(end+int(h.ed.advance)/64, h.size.X); x++ {
				if base.RGBAAt(x, y) != with.RGBAAt(x, y) {
					t.Fatalf("left %d: pixel %d,%d changed by the annotation (text ends at %d, gutter %d)", left, x, y, end, h.ed.gutterW)
				}
			}
		}
	}
}
