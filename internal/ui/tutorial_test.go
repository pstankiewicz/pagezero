package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/tutorial"
)

func TestTutorialStartsInANewFolderOnly(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	mine := t.TempDir()
	if err := os.WriteFile(filepath.Join(mine, "precious.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.beginTutorial("basic", mine)
	if h.s.tut.run != nil || !strings.Contains(h.s.status, mine) {
		t.Errorf("a folder with files was used: %q", h.s.status)
	}
	if b, _ := os.ReadFile(filepath.Join(mine, "precious.txt")); string(b) != "keep" {
		t.Error("a file of the user changed")
	}
	if ents, _ := os.ReadDir(mine); len(ents) != 1 {
		t.Errorf("files were added to the user's folder: %d", len(ents))
	}

	dir := filepath.Join(t.TempDir(), "tut")
	h.s.beginTutorial("asm", dir)
	if h.s.tut.run == nil || !h.s.tut.visible {
		t.Fatalf("not started: %q", h.s.status)
	}
	for _, f := range []string{"pagezero.toml", "src/main.asm"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	h.frame()
	h.frame() // the panel is drawn
}

func TestTutorialGoalsFollowTheWindowEvents(t *testing.T) {
	h := memProject(t, "pl", map[string]string{"main.bas": "10 rem x\n"}, "main.bas")
	tu, err := tutorial.Load("basic", "pl")
	if err != nil {
		t.Fatal(err)
	}
	s := h.s
	s.tut.run = tutorial.Start(tu, s.tutFacts())
	s.tut.visible = true
	st := ide.Status{}
	s.tutPoll(st)
	if s.tut.run.Step != 0 {
		t.Fatal("moved with nothing done")
	}
	// Type the solution of the first step.
	s.ed.SetCaret(s.doc.Buf.Len())
	s.ed.InsertText(tu.Steps[0].Solution + "\n")
	s.tutPoll(st)
	if s.tut.run.Step != 1 {
		t.Fatalf("typed the line: step %d", s.tut.run.Step)
	}
	// A build and a run complete the next two steps.
	s.tutPoll(ide.Status{Kind: ide.KindBuilt})
	if s.tut.run.Step != 2 {
		t.Fatalf("built: step %d", s.tut.run.Step)
	}
	s.tutPoll(ide.Status{Kind: ide.KindRunning})
	if s.tut.run.Step != 3 {
		t.Fatalf("ran: step %d", s.tut.run.Step)
	}
	// The solution button types the next one.
	s.tutInsertSolution()
	s.tutPoll(st)
	if s.tut.run.Step != 4 {
		t.Fatalf("inserted solution: step %d, text %q", s.tut.run.Step, s.doc.Buf.Bytes())
	}
	h.frame()
}

func TestTutorialTextRendering(t *testing.T) {
	got := tutText("Add a line:\n\n20 print \"hi\"\n\nloop    inc $d020\n        jmp loop")
	if !strings.Contains(got, "\n\n    20 print") || !strings.Contains(got, "    loop    inc") || strings.HasPrefix(got, "    Add") {
		t.Errorf("%q", got)
	}
}
