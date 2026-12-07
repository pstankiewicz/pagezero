package ide

import (
	"slices"
	"testing"

	"pagezero/internal/editor/buffer"
)

func bpLines(s *Breakpoints) []int {
	var out []int
	for _, b := range s.List() {
		out = append(out, b.Line)
	}
	return out
}

func TestToggleAndOrder(t *testing.T) {
	var s Breakpoints
	if !s.Toggle(`src\a.asm`, 10) || !s.Toggle("src/a.asm", 3) || !s.Toggle("b.asm", 1) {
		t.Fatal("toggle did not add")
	}
	if got := bpLines(&s); !slices.Equal(got, []int{1, 3, 10}) {
		t.Fatalf("lines %v", got)
	}
	if s.Toggle("src/a.asm", 3) {
		t.Fatal("second toggle should remove")
	}
	if _, ok := s.Get("src/a.asm", 10); !ok {
		t.Fatal("backslash path not normalised")
	}
}

func TestShiftFollowsEdits(t *testing.T) {
	var s Breakpoints
	for _, l := range []int{2, 5, 8} {
		s.Toggle("a.asm", l)
	}
	s.Toggle("b.asm", 5)

	// Enter in the middle of line 3: later lines move down.
	s.Shift("a.asm", buffer.Edit{Line: 2, Col: 1, Inserted: 1})
	if got := bpLines(&s); !slices.Equal(got, []int{2, 6, 9, 5}) {
		t.Fatalf("after insert %v", got)
	}
	// Enter at the start of line 2: that line and the rest move down.
	s.Shift("a.asm", buffer.Edit{Line: 1, Col: 0, Inserted: 1, LineStart: true})
	if got := bpLines(&s); !slices.Equal(got, []int{3, 7, 10, 5}) {
		t.Fatalf("after Enter at line start %v", got)
	}
	// Delete the line break after line 6: the breakpoint on 7 is joined away.
	s.Shift("a.asm", buffer.Edit{Line: 5, Col: 3, Removed: 1})
	if got := bpLines(&s); !slices.Equal(got, []int{3, 9, 5}) {
		t.Fatalf("after delete %v", got)
	}
	// Another file is never touched.
	if _, ok := s.Get("b.asm", 5); !ok {
		t.Fatal("b.asm moved")
	}
}
