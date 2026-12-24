package view

import (
	"reflect"
	"runtime"
	"testing"

	"pagezero/internal/editor/fold"
)

func (h *harness) manual() []fold.Region { return append([]fold.Region(nil), h.ed.folds.manual...) }

// Deleting the header of a fold made by hand drops the fold; Undo brings it
// back (collapsed, as the buffer restores it; the view opens it when the
// cursor lands inside), Redo drops it again.
func TestUndoRestoresADeletedManualFold(t *testing.T) {
	h := foldHarness(t)
	h.ed.CreateFold(5, 9)
	h.deleteLine(5)
	if len(h.manual()) != 0 {
		t.Fatalf("manual folds %v", h.manual())
	}
	h.ed.Buf.Undo()
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 5, End: 9}}) || !h.ed.IsFolded(5) {
		t.Fatalf("manual folds after undo %v, collapsed %v", got, h.ed.IsFolded(5))
	}
	h.ed.redo()
	if len(h.manual()) != 0 || h.ed.IsFolded(5) {
		t.Fatalf("redo kept %v", h.manual())
	}
	h.ed.undo() // the cursor goes inside the fold: it opens
	h.frame()
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 5, End: 9}}) {
		t.Fatalf("manual folds after the second undo %v", got)
	}
	h.ed.redo()
	if len(h.manual()) != 0 || h.ed.IsFolded(5) {
		t.Fatalf("redo kept %v", h.manual())
	}
}

// Undo of Vim dd brings back the collapsed language fold whose header it
// deleted.
func TestUndoOfVimDDRestoresTheCollapsedFold(t *testing.T) {
	h := vimHarness(t, foldSrc)
	h.ed.SetLanguage("asm")
	h.ed.Fold(4)
	h.ed.Fold(0)
	h.ed.SetCaret(h.ed.Buf.LineStart(4))
	h.vimType("dd")
	if got := h.folded(); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("folded after dd %v", got)
	}
	h.ed.Buf.Undo() // as u, without placing the cursor (in the fold, it would open it)
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 4}) {
		t.Fatalf("folded after undo %v\n%s", got, h.text())
	}
}

// Vim :m carries the folds with the lines, and Undo moves them back.
func TestVimMoveCarriesFolds(t *testing.T) {
	h := vimHarness(t, "a\nb\nc\nd\ne\nf\n")
	h.ed.CreateFold(1, 2) // b-c, collapsed
	h.ed.CreateFold(4, 5) // e-f
	h.ed.Unfold(4)
	h.ed.SetCaret(h.ed.Buf.LineStart(1))
	h.vimType(":1,3m4<CR>") // a, b, c below d
	if got := h.text(); got != "d\na\nb\nc\ne\nf\n" {
		t.Fatalf("text %q", got)
	}
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 2, End: 3}, {Start: 4, End: 5}}) {
		t.Fatalf("manual folds %v", got)
	}
	if h.ed.Buf.UndoLen() != 1 {
		t.Fatalf("%d undo steps", h.ed.Buf.UndoLen())
	}
	h.vimType("u")
	if got := h.text(); got != "a\nb\nc\nd\ne\nf\n" {
		t.Fatalf("undo %q", got)
	}
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 1, End: 2}, {Start: 4, End: 5}}) {
		t.Fatalf("manual folds after undo %v", got)
	}
}

// A collapsed fold moved with its lines stays collapsed.
func TestMoveKeepsACollapsedFold(t *testing.T) {
	h := foldHarness(t)
	h.ed.Fold(7)          // .proc p: 7-8
	h.ed.CreateFold(4, 6) // other and its two nops, collapsed
	if !h.ed.MoveLines(4, 6, 0) {
		t.Fatal("no move")
	}
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 7}) {
		t.Fatalf("folded %v\n%s", got, h.text())
	}
	h.ed.Buf.Undo()
	if got := h.folded(); !reflect.DeepEqual(got, []int{4, 7}) {
		t.Fatalf("folded after undo %v", got)
	}
}

// A move that takes only a part of a fold drops it (its lines are no longer
// together); Undo puts it back.
func TestMoveSplittingAFoldDropsItUntilUndo(t *testing.T) {
	h := foldHarness(t)
	h.ed.CreateFold(4, 6) // other: nop nop
	if !h.ed.MoveLines(6, 6, 7) {
		t.Fatal("no move")
	}
	if len(h.manual()) != 0 || h.ed.IsFolded(4) {
		t.Fatalf("manual folds %v", h.manual())
	}
	h.ed.undo()
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 4, End: 6}}) || !h.ed.IsFolded(4) {
		t.Fatalf("manual folds after undo %v", got)
	}
}

// The sticky scopes go with moved lines until they are computed again; a
// move that would break the order of the list leaves it as it was.
func TestMoveTakesTheStickyScopes(t *testing.T) {
	h := foldHarness(t)
	h.ed.sticky.have = true
	list := []fold.Scope{{Start: 0, End: 3, Name: "main", Parent: -1}, {Start: 4, End: 6, Name: "other", Parent: -1}}
	h.ed.sticky.scopes = append([]fold.Scope(nil), list...)
	h.ed.MoveLines(4, 6, 0) // other above main
	if got := h.ed.sticky.scopes; !reflect.DeepEqual(got, list) {
		t.Fatalf("scopes %+v", got)
	}
	h.ed.sticky.scopes = []fold.Scope{{Start: 4, End: 6, Name: "other", Parent: -1}}
	h.ed.MoveLines(7, 8, 3) // .proc p and its nop above other
	if got := h.ed.sticky.scopes[0]; got.Start != 6 || got.End != 8 {
		t.Fatalf("scope %+v, want 6-8", got)
	}
}

// A stash of a closed view does not keep the view alive, and restores
// nothing.
func TestFoldStashHoldsTheViewWeakly(t *testing.T) {
	h := foldHarness(t)
	b := h.ed.Buf
	other := New(b, nil, h.ed.Shaper)
	other.CreateFold(5, 9)
	gone := make(chan struct{})
	runtime.AddCleanup(other, func(ch chan struct{}) { close(ch) }, gone)
	h.deleteLine(5)
	other.Close()
	other = nil
	for range 20 {
		runtime.GC()
		select {
		case <-gone:
			b.Undo() // restores into nothing
			return
		default:
		}
	}
	t.Fatal("the closed view is kept alive by the undo history")
}
