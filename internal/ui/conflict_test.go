package ui

import (
	"strings"
	"testing"

	"pagezero/internal/ide"
)

const conflictSrc = "start\n<<<<<<< HEAD\nlda #1\n=======\nlda #2\n>>>>>>> topic\nmid\n<<<<<<< HEAD\nx\n=======\ny\n>>>>>>> topic\nend\n"

func TestConflictLens(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": conflictSrc}, "main.asm")
	h.frame()
	s := h.s
	if n := s.conflictCount(); n != 2 {
		t.Fatalf("%d conflicts, want 2", n)
	}
	if s.ed.Lens == nil {
		t.Fatal("the view has no lens")
	}
	if got := s.ed.Lens(1); len(got) != 3 || got[0] != "Accept Current" {
		t.Errorf("chips on the marker line: %v", got)
	}
	if got := s.ed.Lens(2); got != nil {
		t.Errorf("chips inside a block: %v", got)
	}

	// Next and previous wrap around.
	s.ed.SetCaret(0)
	s.disp.Do(ide.CmdGitNextConflict)
	if l, _ := s.ed.Caret(); l != 1 {
		t.Fatalf("next: line %d", l)
	}
	s.disp.Do(ide.CmdGitNextConflict)
	if l, _ := s.ed.Caret(); l != 7 {
		t.Fatalf("next: line %d", l)
	}
	s.disp.Do(ide.CmdGitNextConflict)
	if l, _ := s.ed.Caret(); l != 1 {
		t.Fatalf("wrap: line %d", l)
	}
	s.disp.Do(ide.CmdGitPrevConflict)
	if l, _ := s.ed.Caret(); l != 7 {
		t.Fatalf("previous wraps: line %d", l)
	}

	// A chip click resolves its block; undo brings it back in one step.
	s.conflictLens(s.cur, s.ed, 7, 2)
	if got := string(s.doc.Buf.Bytes()); !strings.Contains(got, "mid\nx\ny\nend\n") || strings.Count(got, "<<<<<<<") != 1 {
		t.Fatalf("after Accept Both:\n%s", got)
	}
	if n := s.conflictCount(); n != 1 {
		t.Fatalf("%d conflicts left", n)
	}
	s.ed.SetCaret(s.doc.Buf.LineStart(2))
	s.disp.Do(ide.CmdGitAcceptIncoming)
	if got := string(s.doc.Buf.Bytes()); got != "start\nlda #2\nmid\nx\ny\nend\n" {
		t.Fatalf("after Accept Incoming:\n%s", got)
	}
	if s.conflictCount() != 0 {
		t.Fatal("conflicts left")
	}
	s.doc.Buf.Undo()
	if n := s.conflictCount(); n != 1 {
		t.Fatalf("undo: %d conflicts", n)
	}
}
