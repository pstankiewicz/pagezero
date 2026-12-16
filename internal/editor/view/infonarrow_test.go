package view

import (
	"image"
	"testing"
)

func TestInfoColumnsHiddenWhenNarrow(t *testing.T) {
	h := newHarness(t, "lda #1\nrts\n")
	h.ed.Info = func(line int) InfoCell { return InfoCell{OK: true, Addr: 0x1000, Bytes: 2, Cycles: 2} }

	h.size = image.Pt(300, 400)
	h.frame()
	if h.ed.infoW() != 0 || !h.ed.infoOff {
		t.Fatalf("narrow: infoW %d off %v, want hidden", h.ed.infoW(), h.ed.infoOff)
	}
	narrowGutter := h.ed.gutterW

	h.size = image.Pt(1200, 400)
	h.frame()
	if h.ed.infoW() == 0 || h.ed.infoOff {
		t.Fatalf("wide: infoW %d off %v, want shown", h.ed.infoW(), h.ed.infoOff)
	}
	if h.ed.gutterW <= narrowGutter {
		t.Fatalf("gutter %d should be wider than %d with the info columns", h.ed.gutterW, narrowGutter)
	}
	if h.ed.visCols < minCodeCh {
		t.Fatalf("visCols %d < %d", h.ed.visCols, minCodeCh)
	}
	if minCodeCh < 60 {
		t.Fatalf("minCodeCh %d, want at least 60", minCodeCh)
	}
}

// TestInfoNotDrawnWhenNarrow checks that the info cells are not even asked
// for when the columns are off: drawn there they would land over the line
// numbers.
func TestInfoNotDrawnWhenNarrow(t *testing.T) {
	h := newHarness(t, "lda #1\nrts\n")
	calls := 0
	h.ed.Info = func(line int) InfoCell {
		calls++
		return InfoCell{OK: true, Addr: 0x1000, Bytes: 2, Cycles: 2}
	}
	h.size = image.Pt(300, 400)
	h.frame()
	if !h.ed.infoOff {
		t.Fatal("columns should be off at 300 px")
	}
	calls = 0
	h.frame()
	if calls != 0 {
		t.Fatalf("Info called %d times while the columns are off", calls)
	}
	h.size = image.Pt(1200, 400)
	h.frame()
	calls = 0
	h.frame()
	if calls == 0 {
		t.Fatal("Info never called while the columns are on")
	}
}
