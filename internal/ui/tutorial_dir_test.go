package ui

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/tutorial"
)

func TestTutorialTarget(t *testing.T) {
	root := t.TempDir()
	if got := tutorialTarget(root, "x"); got != root {
		t.Fatalf("empty folder: got %q", got)
	}
	nu := filepath.Join(root, "new")
	if got := tutorialTarget(nu, "x"); got != nu {
		t.Fatalf("missing folder: got %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("k"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "pagezero-tutorial-x")
	if got := tutorialTarget(root, "x"); got != want {
		t.Fatalf("non-empty: got %q want %q", got, want)
	}
	if err := os.MkdirAll(want, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(want, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, w2 := tutorialTarget(root, "x"), want+"-2"; got != w2 {
		t.Fatalf("taken: got %q want %q", got, w2)
	}
	if got := tutorialTarget("", "x"); got != "" {
		t.Fatalf("empty name: got %q", got)
	}
}

func firstTutorial(t *testing.T, h *harness) tutorial.Info {
	t.Helper()
	list := tutorial.List(h.s.tr.Language().String())
	if len(list) == 0 {
		t.Fatal("no tutorials")
	}
	return list[0]
}

func TestChooseTutorialEmptyFolderUsedDirectly(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	in := firstTutorial(t, h)
	dir := t.TempDir()
	s.dlg.chooseFolder = func() (string, error) { return dir, nil }
	s.chooseTutorial(in)
	h.waitFor("tutorial", func() bool { return s.tut.run != nil })
	if s.tut.dir != dir {
		t.Fatalf("dir = %q, want %q", s.tut.dir, dir)
	}
	if len(mustReadDir(t, dir)) == 0 {
		t.Fatal("nothing written to the chosen folder")
	}
}

func TestChooseTutorialNonEmptyFolderGetsSubfolder(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	in := firstTutorial(t, h)
	dir := t.TempDir()
	keep := filepath.Join(dir, "mine.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.dlg.chooseFolder = func() (string, error) { return dir, nil }
	s.chooseTutorial(in)
	h.waitFor("tutorial", func() bool { return s.tut.run != nil })
	want := filepath.Join(dir, "pagezero-tutorial-"+in.ID)
	if s.tut.dir != want {
		t.Fatalf("dir = %q, want %q", s.tut.dir, want)
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "mine" {
		t.Fatalf("existing file touched: %q %v", b, err)
	}
	if len(mustReadDir(t, want)) == 0 {
		t.Fatal("subfolder is empty")
	}
	if len(mustReadDir(t, dir)) != 2 {
		t.Fatalf("unexpected entries in the chosen folder: %v", mustReadDir(t, dir))
	}
}

func TestChooseTutorialCancelCreatesNothing(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	in := firstTutorial(t, h)
	dir := t.TempDir()
	s.dlg.chooseFolder = func() (string, error) { return "", nil }
	s.chooseTutorial(in)
	h.waitFor("dialog done", func() bool { return !s.dlg.busy })
	h.frame()
	if s.tut.run != nil || s.gfx.ask != nil {
		t.Fatal("cancel started a tutorial or opened the prompt")
	}
	if n := len(mustReadDir(t, dir)); n != 0 {
		t.Fatalf("%d entries created", n)
	}
}

func TestChooseTutorialWithoutDialogAsks(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	in := firstTutorial(t, h)
	s.dlg.chooseFolder = nil
	s.chooseTutorial(in)
	if s.gfx.ask == nil {
		t.Fatal("no prompt without a dialog")
	}
}

func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ents
}
