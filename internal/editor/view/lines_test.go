package view

import (
	"reflect"
	"runtime"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/fold"
)

func (h *harness) sels() []buffer.Sel { return h.ed.Carets() }

// at puts one caret (or a selection) at line l, column c .. line l2, column c2.
func (h *harness) selectAt(l, c, l2, c2 int) {
	b := h.ed.Buf
	h.ed.SetCarets([]buffer.Sel{{Anchor: b.LineStart(l) + c, Head: b.LineStart(l2) + c2}})
}

func TestMoveLineDownAndUp(t *testing.T) {
	h := newHarness(t, "a\nbb\nc\nd")
	h.selectAt(1, 1, 1, 1)
	if !h.ed.MoveSelectedLines(1) || h.text() != "a\nc\nbb\nd" {
		t.Fatalf("down: %q", h.text())
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 5, Head: 5}}) { // line 2, column 1
		t.Fatalf("caret %v", got)
	}
	if !h.ed.MoveSelectedLines(-1) || h.text() != "a\nbb\nc\nd" {
		t.Fatalf("up: %q", h.text())
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 3, Head: 3}}) {
		t.Fatalf("caret %v", got)
	}
}

func TestMoveLinesBlockKeepsTheSelection(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\ne")
	h.selectAt(1, 0, 2, 1) // b, c
	h.ed.MoveSelectedLines(1)
	if got := h.text(); got != "a\nd\nb\nc\ne" {
		t.Fatalf("text %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 4, Head: 7}}) {
		t.Fatalf("selection %v", got)
	}
	// A selection that ends at the start of a line does not touch that line.
	h = newHarness(t, "a\nb\nc\nd\ne")
	h.selectAt(1, 0, 3, 0) // b, c and the start of d
	h.ed.MoveSelectedLines(-1)
	if got := h.text(); got != "b\nc\na\nd\ne" {
		t.Fatalf("text %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 0, Head: 4}}) {
		t.Fatalf("selection %v", got)
	}
}

func TestMoveLinesAtTheEdgesDoesNothing(t *testing.T) {
	h := newHarness(t, "a\nb\nc")
	h.selectAt(0, 0, 0, 0)
	if h.ed.MoveSelectedLines(-1) || h.text() != "a\nb\nc" || h.ed.Buf.UndoLen() != 0 {
		t.Fatalf("up at the top: %q", h.text())
	}
	h.selectAt(2, 1, 2, 1)
	if h.ed.MoveSelectedLines(1) || h.text() != "a\nb\nc" || h.ed.Buf.UndoLen() != 0 {
		t.Fatalf("down at the end: %q", h.text())
	}
	h.selectAt(0, 0, 2, 1) // everything
	if h.ed.MoveSelectedLines(1) || h.ed.MoveSelectedLines(-1) {
		t.Fatal("moved all the lines")
	}
}

func TestMoveLinesWithSeveralCarets(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\ne\nf")
	b := h.ed.Buf
	h.ed.SetCarets([]buffer.Sel{
		{Anchor: b.LineStart(1), Head: b.LineStart(1)},
		{Anchor: b.LineStart(2), Head: b.LineStart(2)}, // adjacent: one block
		{Anchor: b.LineStart(4), Head: b.LineStart(4)},
	})
	h.ed.MoveSelectedLines(-1)
	if got := h.text(); got != "b\nc\na\ne\nd\nf" {
		t.Fatalf("up: %q", got)
	}
	if got := h.sels(); len(got) != 3 || got[0].Head != 0 || got[1].Head != 2 || got[2].Head != 6 {
		t.Fatalf("carets %v", got)
	}
	if n := h.ed.Buf.UndoLen(); n != 1 {
		t.Fatalf("%d undo steps", n)
	}
	h.press("Z", key.ModShortcut)
	if got := h.text(); got != "a\nb\nc\nd\ne\nf" {
		t.Fatalf("undo: %q", got)
	}
	if got := h.sels(); len(got) != 3 || got[0].Head != 2 || got[1].Head != 4 || got[2].Head != 8 {
		t.Fatalf("carets after undo %v", got)
	}
	// Down: the block at the end stays, the others move.
	h.ed.SetCarets([]buffer.Sel{{Anchor: 0, Head: 0}, {Anchor: b.LineStart(5), Head: b.LineStart(5)}})
	h.ed.MoveSelectedLines(1)
	if got := h.text(); got != "b\na\nc\nd\ne\nf" {
		t.Fatalf("down: %q", got)
	}
}

func TestMoveLinesCarriesFoldsAndUndoRestoresThem(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\ne\nf\n")
	h.ed.CreateFold(1, 2)
	h.selectAt(0, 0, 0, 0)
	h.ed.MoveSelectedLines(1) // a goes below b, c: the fold stays
	h.ed.MoveSelectedLines(1)
	h.selectAt(3, 0, 3, 0)
	h.ed.MoveSelectedLines(-1) // the line above the fold... moves to the fold's line 3
	want := h.manual()
	h.ed.undo()
	h.ed.undo()
	h.ed.undo()
	if got := h.text(); got != "a\nb\nc\nd\ne\nf\n" {
		t.Fatalf("undo: %q", got)
	}
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 1, End: 2}}) {
		t.Fatalf("manual folds after undo %v (before %v)", got, want)
	}
}

func TestMoveLinesFoldGoesAlong(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\ne\nf\n")
	h.ed.CreateFold(1, 2)
	h.ed.Unfold(1)
	h.selectAt(1, 0, 2, 1) // the folded lines themselves
	h.ed.MoveSelectedLines(1)
	if got := h.text(); got != "a\nd\nb\nc\ne\nf\n" {
		t.Fatalf("text %q", got)
	}
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 2, End: 3}}) {
		t.Fatalf("manual folds %v", got)
	}
	h.ed.undo()
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 1, End: 2}}) {
		t.Fatalf("manual folds after undo %v", got)
	}
}

func TestDuplicateLines(t *testing.T) {
	h := newHarness(t, "a\nbb\nc")
	h.selectAt(1, 1, 1, 1)
	h.ed.DuplicateLines(true)
	if got := h.text(); got != "a\nbb\nbb\nc" {
		t.Fatalf("down: %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 6, Head: 6}}) { // on the copy
		t.Fatalf("caret %v", got)
	}
	h.ed.undo()
	if got := h.text(); got != "a\nbb\nc" || !reflect.DeepEqual(h.sels(), []buffer.Sel{{Anchor: 3, Head: 3}}) {
		t.Fatalf("undo: %q %v", got, h.sels())
	}
	h.ed.DuplicateLines(false)
	if got := h.text(); got != "a\nbb\nbb\nc" {
		t.Fatalf("up: %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 3, Head: 3}}) { // stays on the upper copy
		t.Fatalf("caret %v", got)
	}
}

func TestDuplicateLinesSelectionAndLastLine(t *testing.T) {
	h := newHarness(t, "a\nb\nc")
	h.selectAt(1, 0, 2, 1) // b, c: the last line has no line break
	h.ed.DuplicateLines(true)
	if got := h.text(); got != "a\nb\nc\nb\nc" {
		t.Fatalf("down: %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 6, Head: 9}}) {
		t.Fatalf("selection %v", got)
	}
	// Part of a line selected: the whole line is copied.
	h = newHarness(t, "abc\nd")
	h.selectAt(0, 1, 0, 2)
	h.ed.DuplicateLines(true)
	if got := h.text(); got != "abc\nabc\nd" {
		t.Fatalf("partial: %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 5, Head: 6}}) {
		t.Fatalf("selection %v", got)
	}
	// A selection that ends at the start of a line does not copy that line.
	h = newHarness(t, "a\nb\nc")
	h.selectAt(0, 0, 1, 0)
	h.ed.DuplicateLines(false)
	if got := h.text(); got != "a\na\nb\nc" {
		t.Fatalf("to line start: %q", got)
	}
	if got := h.sels(); !reflect.DeepEqual(got, []buffer.Sel{{Anchor: 0, Head: 2}}) {
		t.Fatalf("selection %v", got)
	}
}

func TestDuplicateLinesSeveralCaretsOneStep(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd")
	b := h.ed.Buf
	h.ed.SetCarets([]buffer.Sel{{Anchor: b.LineStart(0), Head: b.LineStart(0)}, {Anchor: b.LineStart(2), Head: b.LineStart(2)}})
	h.ed.DuplicateLines(true)
	if got := h.text(); got != "a\na\nb\nc\nc\nd" {
		t.Fatalf("text %q", got)
	}
	if got := h.sels(); len(got) != 2 || got[0].Head != 2 || got[1].Head != 8 {
		t.Fatalf("carets %v", got)
	}
	if n := h.ed.Buf.UndoLen(); n != 1 {
		t.Fatalf("%d undo steps", n)
	}
	h.ed.undo()
	if got := h.text(); got != "a\nb\nc\nd" {
		t.Fatalf("undo %q", got)
	}
}

func TestDuplicateLinesLeavesFoldsOfTheOriginal(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\n")
	h.ed.CreateFold(1, 2)
	h.ed.Unfold(1)
	h.selectAt(1, 0, 2, 1)
	h.ed.DuplicateLines(true)
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 1, End: 2}}) {
		t.Fatalf("manual folds %v", got)
	}
}

func TestLineKeys(t *testing.T) {
	h := newHarness(t, "a\nb\nc")
	h.selectAt(1, 0, 1, 0)
	move, dup := key.ModCtrl|key.ModShift, key.ModCtrl|key.ModShift
	if runtime.GOOS == "darwin" {
		move, dup = key.ModAlt, key.ModAlt|key.ModShift
	}
	h.press(key.NameUpArrow, move)
	if got := h.text(); got != "b\na\nc" {
		t.Fatalf("move up: %q", got)
	}
	h.press(key.NameDownArrow, move)
	if got := h.text(); got != "a\nb\nc" {
		t.Fatalf("move down: %q", got)
	}
	if runtime.GOOS == "darwin" {
		h.press(key.NameDownArrow, dup)
		if got := h.text(); got != "a\nb\nb\nc" {
			t.Fatalf("duplicate down: %q", got)
		}
		h.press(key.NameUpArrow, dup)
		if got := h.text(); got != "a\nb\nb\nb\nc" {
			t.Fatalf("duplicate up: %q", got)
		}
	}
}

func TestReadOnlyIgnoresLineCommands(t *testing.T) {
	h := newHarness(t, "a\nb")
	h.ed.Buf.SetReadOnly(true)
	if h.ed.MoveSelectedLines(1) || h.ed.DuplicateLines(true) || h.text() != "a\nb" {
		t.Fatal("changed a read-only text")
	}
}

// The fold stays with the original lines when the copy goes above them, and
// Undo gives it back.
func TestDuplicateLinesUpLeavesTheFoldOnTheOriginal(t *testing.T) {
	h := newHarness(t, "a\nb\nc\nd\n")
	h.ed.CreateFold(1, 2)
	h.ed.Unfold(1)
	h.selectAt(1, 0, 2, 1)
	h.ed.DuplicateLines(false)
	if got := h.text(); got != "a\nb\nc\nb\nc\nd\n" {
		t.Fatalf("text %q", got)
	}
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 3, End: 4}}) {
		t.Fatalf("manual folds %v", got)
	}
	h.ed.undo()
	if got := h.manual(); !reflect.DeepEqual(got, []fold.Region{{Start: 1, End: 2}}) {
		t.Fatalf("manual folds after undo %v", got)
	}
}
