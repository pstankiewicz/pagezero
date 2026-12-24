package view

import (
	"reflect"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/fold"
)

// deleteLine takes line l out as a whole, the way Vim dd and a full-line
// selection plus Delete do.
func (h *harness) deleteLine(l int) {
	h.t.Helper()
	if _, err := h.ed.Buf.Edit(h.ed.Buf.LineStart(l), h.ed.Buf.LineStart(l+1), nil, buffer.Other); err != nil {
		h.t.Fatal(err)
	}
}

func TestWholeLineDeleteKeepsTheFoldBelow(t *testing.T) {
	h := foldHarness(t)
	h.ed.Fold(4) // other: 4-6
	h.deleteLine(3)
	h.frame()
	if got := h.folded(); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("folded %v, want [3]\n%s", got, h.text())
	}
	// Undo puts the line back and the fold moves down with its header.
	h.ed.Buf.Undo()
	h.frame()
	if got := h.folded(); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("folded after undo %v, want [4]", got)
	}
}

func TestWholeLineDeleteManualFold(t *testing.T) {
	for _, tc := range []struct {
		name       string
		line       int
		start, end int // end -1: gone
	}{
		{"line above the header", 4, 4, 8},
		{"line in the body", 6, 5, 8},
		{"last line of the body", 9, 5, 8},
		{"the header", 5, 0, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := foldHarness(t)
			h.ed.CreateFold(5, 9)
			h.ed.Unfold(5)
			h.deleteLine(tc.line)
			m := h.ed.folds.manual
			if tc.end < 0 {
				if len(m) != 0 {
					t.Fatalf("manual folds %v", m)
				}
				return
			}
			if len(m) != 1 || m[0].Start != tc.start || m[0].End != tc.end {
				t.Fatalf("manual folds %v, want %d-%d", m, tc.start, tc.end)
			}
		})
	}
}

func TestWholeLineDeleteMovesTheStickyScopeBelow(t *testing.T) {
	h := foldHarness(t)
	h.ed.sticky.have = true
	h.ed.sticky.scopes = []fold.Scope{{Start: 4, End: 6, Name: "other", Parent: -1}}
	h.deleteLine(3)
	if got := h.ed.sticky.scopes[0]; got.Start != 3 || got.End != 5 {
		t.Fatalf("scope %+v, want 3-5", got)
	}
}
