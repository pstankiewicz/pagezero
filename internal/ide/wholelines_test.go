package ide

import (
	"slices"
	"testing"

	"pagezero/internal/editor/buffer"
)

// wholeLineBuf returns a five-line buffer whose edits are passed to f.
func wholeLineBuf(f func(buffer.Edit)) *buffer.Buffer {
	b := buffer.New([]byte("l1\nl2\nl3\nl4\nl5\n"))
	b.SetOnEdit(f)
	return b
}

// Deleting line 2 as a whole (Vim dd, a full-line selection and Delete) takes
// the marks of line 2 with it; line 3 keeps its own, now on line 2.
func TestWholeLineDeleteKeepsTheNextLinesMarks(t *testing.T) {
	var bm Bookmarks
	var bp Breakpoints
	bm.Toggle("a.asm", 2)
	bm.Toggle("a.asm", 3)
	bm.Toggle("a.asm", 5)
	bp.Toggle("a.asm", 2)
	bp.Toggle("a.asm", 3)
	bp.Update("a.asm", 3, func(b *Breakpoint) { b.Condition = "a == $10"; b.Log = "hit" })
	dropped := 0
	b := wholeLineBuf(func(e buffer.Edit) {
		dropped += bm.Shift("a.asm", e)
		bp.Shift("a.asm", e)
	})
	if _, err := b.Edit(b.LineStart(1), b.LineStart(2), nil, buffer.Other); err != nil {
		t.Fatal(err)
	}
	if got := marks(&bm); got != "a.asm:2 a.asm:4" || dropped != 1 {
		t.Fatalf("bookmarks %s, dropped %d", got, dropped)
	}
	if got := bpLines(&bp); !slices.Equal(got, []int{2}) {
		t.Fatalf("breakpoints %v", got)
	}
	if got, _ := bp.Get("a.asm", 2); got.Condition != "a == $10" || got.Log != "hit" {
		t.Fatalf("the condition did not move with its line: %+v", got)
	}

	// Undo brings the text back and pushes the lines below down again. The
	// marks of the deleted line are not brought back: the buffer's undo
	// history holds text only.
	b.Undo()
	if got := marks(&bm); got != "a.asm:3 a.asm:5" {
		t.Fatalf("bookmarks after undo %s", got)
	}
	if got := bpLines(&bp); !slices.Equal(got, []int{3}) {
		t.Fatalf("breakpoints after undo %v", got)
	}
}

// Deleting two whole lines, and rewriting whole lines with others.
func TestWholeLinesRewriteAndMultiDelete(t *testing.T) {
	var bm Bookmarks
	for _, l := range []int{1, 2, 3, 4, 5} {
		bm.Toggle("a.asm", l)
	}
	b := wholeLineBuf(func(e buffer.Edit) { bm.Shift("a.asm", e) })
	// Lines 2-3 out.
	b.Edit(b.LineStart(1), b.LineStart(3), nil, buffer.Other)
	if got := marks(&bm); got != "a.asm:1 a.asm:2 a.asm:3" {
		t.Fatalf("after deleting two lines %s", got)
	}
	// Line 2 (old l4) rewritten as three lines: it keeps its mark, and old
	// l5 keeps its own two lines further down.
	b.Edit(b.LineStart(1), b.LineStart(2), []byte("x\ny\nz\n"), buffer.Other)
	if got := marks(&bm); got != "a.asm:1 a.asm:2 a.asm:5" {
		t.Fatalf("after rewriting a line %s", got)
	}
}

func TestShiftedLineWholeLines(t *testing.T) {
	e := buffer.Edit{Line: 1, Removed: 2, WholeLines: true} // lines 2-3 out
	for _, tc := range []struct{ line, to int }{{1, 1}, {2, 0}, {3, 0}, {4, 2}, {9, 7}} {
		to, kept := ShiftedLine(tc.line, e)
		if kept != (tc.to != 0) || kept && to != tc.to {
			t.Errorf("line %d: %d %v, want %d", tc.line, to, kept, tc.to)
		}
	}
}
