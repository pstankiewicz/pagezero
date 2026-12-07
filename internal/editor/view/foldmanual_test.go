package view

import (
	"reflect"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/fold"
)

// Folds made by hand (Vim's zf) on the text of foldSrc:
//
//	0 main:        region of the rules 0-3
//	4 other:       region of the rules 4-6
//	10 tail

func TestCreateFold(t *testing.T) {
	h := foldHarness(t)
	if h.ed.CreateFold(10, 10) || h.ed.CreateFold(-1, 2) || h.ed.CreateFold(10, 99) {
		t.Fatal("a one-line fold is no fold")
	}
	// A fold that no rule finds: lines 5 to 9.
	if h.ed.Foldable(5) {
		t.Fatal("line 5 is foldable by the rules")
	}
	if !h.ed.CreateFold(5, 9) {
		t.Fatal("CreateFold failed")
	}
	if !h.ed.IsFolded(5) || !h.ed.Foldable(5) {
		t.Fatal("the new fold is closed and foldable")
	}
	if got := h.ed.visTotal(); got != 11-4 {
		t.Fatalf("visible lines %d", got)
	}
	// zo opens it, zc closes it again: it is remembered.
	if !h.ed.Unfold(5) || h.ed.IsFolded(5) {
		t.Fatal("zo")
	}
	if !h.ed.Fold(5) || !h.ed.IsFolded(5) {
		t.Fatal("zc on a fold made by hand")
	}
	h.ed.Unfold(5)
	// A caret inside closes the innermost fold around it.
	h.ed.FoldAround(7)
	if !h.ed.IsFolded(5) {
		t.Fatal("FoldAround missed the manual fold")
	}
}

func TestCreateFoldWinsOverRules(t *testing.T) {
	h := foldHarness(t)
	h.ed.CreateFold(0, 1) // the rules say 0-3
	if got := h.ed.visTotal(); got != 10 {
		t.Fatalf("visible %d", got)
	}
	h.ed.Unfold(0)
	h.ed.Fold(0)
	if got := h.ed.visTotal(); got != 10 {
		t.Fatalf("visible after zc %d", got)
	}
}

func TestFoldAllIncludesManual(t *testing.T) {
	h := foldHarness(t)
	h.ed.CreateFold(5, 9)
	h.ed.UnfoldAll()
	h.ed.FoldAll()
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 4, 5, 7}) {
		t.Fatalf("folded %v", got)
	}
}

func TestDeleteFold(t *testing.T) {
	h := foldHarness(t)
	h.ed.CreateFold(5, 9)
	if h.ed.DeleteFold(2) {
		t.Fatal("no manual fold around line 2")
	}
	if !h.ed.DeleteFold(7) { // inside: deletes the innermost around it
		t.Fatal("zd")
	}
	if h.ed.IsFolded(5) || h.ed.Foldable(5) {
		t.Fatal("the fold is still there")
	}
	h.ed.CreateFold(5, 9)
	h.ed.CreateFold(1, 2)
	h.ed.DeleteAllFolds()
	if h.ed.Foldable(5) || h.ed.Foldable(1) || len(h.folded()) != 0 {
		t.Fatal("zE left folds")
	}
	// Folds of the rules stay.
	if !h.ed.Foldable(0) {
		t.Fatal("zE removed a fold of the rules")
	}
}

func TestManualFoldShifts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(h *harness)
		start int
		end   int // -1: the fold is gone
	}{
		{"line inserted above", func(h *harness) {
			h.ed.Buf.Edit(0, 0, []byte("x\n"), buffer.Other)
		}, 6, 10},
		{"line removed above", func(h *harness) {
			h.ed.Buf.Edit(0, h.ed.Buf.LineStart(1), nil, buffer.Other)
		}, 4, 8},
		{"line inserted in the body", func(h *harness) {
			h.ed.Buf.Edit(h.ed.Buf.LineEnd(6), h.ed.Buf.LineEnd(6), []byte("\nx"), buffer.Other)
		}, 5, 10},
		{"line removed in the body", func(h *harness) {
			h.ed.Buf.Edit(h.ed.Buf.LineEnd(6), h.ed.Buf.LineEnd(7), nil, buffer.Other)
		}, 5, 8},
		{"edit below", func(h *harness) {
			h.ed.Buf.Edit(h.ed.Buf.LineEnd(10), h.ed.Buf.LineEnd(10), []byte("\nx"), buffer.Other)
		}, 5, 9},
		{"edit across the header", func(h *harness) {
			h.ed.Buf.Edit(h.ed.Buf.LineEnd(4), h.ed.Buf.LineEnd(5), nil, buffer.Other)
		}, 0, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := foldHarness(t)
			h.ed.CreateFold(5, 9)
			h.ed.Unfold(5) // open: the body can be edited
			tc.edit(h)
			h.frame()
			if tc.end < 0 {
				if h.ed.Foldable(tc.start) && len(h.ed.folds.manual) != 0 {
					t.Fatalf("manual folds %v", h.ed.folds.manual)
				}
				return
			}
			if len(h.ed.folds.manual) != 1 || h.ed.folds.manual[0].Start != tc.start || h.ed.folds.manual[0].End != tc.end {
				t.Fatalf("manual folds %v, want %d-%d\n%s", h.ed.folds.manual, tc.start, tc.end, h.text())
			}
		})
	}
}

func TestManualFoldCap(t *testing.T) {
	h := newHarness(t, "a\nb\nc")
	for i := 0; i < maxManualFolds; i++ {
		h.ed.folds.manual = append(h.ed.folds.manual, fold.Region{Start: 100000 + i, End: 100001 + i})
	}
	if h.ed.CreateFold(0, 1) {
		t.Fatal("over the cap")
	}
}
