package view

import (
	"reflect"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/search"
)

// Spans in two places are two edits: the lines between them are not part of
// either, so their marks and folds stay (Rename Symbol, a reload).
func TestReplaceSpansEditsEachSpanOnItsOwn(t *testing.T) {
	h := foldHarness(t) // main: at 0, other: at 4, tail at 10
	h.ed.Fold(4)
	var edits []buffer.Edit
	h.ed.Buf.AddOnEdit(func(e buffer.Edit) { edits = append(edits, e) })
	data := h.ed.Buf.Bytes()
	tail := h.ed.Buf.LineStart(10)
	rs := []search.Replacement{
		{Start: 0, End: 4, Text: []byte("start")},              // main -> start
		{Start: tail, End: tail + 4, Text: []byte("end\nend")}, // tail -> two lines
	}
	if n := h.ed.ReplaceSpans(rs); n != 2 {
		t.Fatalf("replaced %d", n)
	}
	want := string(search.Apply(data, rs))
	if h.text() != want {
		t.Fatalf("text\n%s\nwant\n%s", h.text(), want)
	}
	for _, e := range edits {
		if e.Line < 10 {
			t.Fatalf("an edit reached the lines between the spans: %+v", e)
		}
	}
	h.frame()
	if got := h.folded(); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("folded %v, want [4]", got)
	}
	// One undo step takes both back.
	h.ed.UndoStep()
	if h.text() != string(data) {
		t.Fatalf("undo left\n%s", h.text())
	}
}
