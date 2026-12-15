package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func hookTrash(t *testing.T) {
	t.Helper()
	ide.TrashHook = func(p string) error { return os.Rename(p, p+".trashed") }
	t.Cleanup(func() { ide.TrashHook = nil })
}

func TestDeleteMultiSelection(t *testing.T) {
	root := demoProject(t)
	hookTrash(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	c := s.expFind(filepath.Join(root, "sprites"))
	s.exp.sel = a
	s.expSelectToggle(b, a)
	s.expSelectToggle(c, b)
	s.expDelete(c)
	if s.modal == nil || !strings.Contains(s.modal.msg, "3 items") {
		t.Fatalf("modal: %+v", s.modal)
	}
	s.answerModal(0)
	for _, f := range []string{"readme.txt", "Alpha.bas", "sprites"} {
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			t.Fatalf("%s survived", f)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "src")); err != nil {
		t.Fatal("unselected folder gone")
	}
	if !strings.Contains(s.status, "no Undo") {
		t.Fatalf("status %q", s.status)
	}
}

func TestDeleteTargetsSkipNested(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	src := s.expFind(filepath.Join(root, "src"))
	s.expToggle(src)
	h.waitFor("src loaded", func() bool { return s.expFind(filepath.Join(root, "src", "irq.asm")) != nil })
	s.exp.dirty = true
	inner := s.expFind(filepath.Join(root, "src", "irq.asm"))
	s.exp.sel = src
	s.expSelectToggle(inner, src)
	if got := s.expDeleteTargets(inner); len(got) != 1 || got[0] != src {
		t.Fatalf("targets %d multi=%d inner=%v src=%v", len(got), len(s.exp.multi), inner != nil, src != nil)
	}
}

func TestGroupUndoRetriesOnlyFailed(t *testing.T) {
	calls := [2]int{}
	fail := ide.ErrExists
	u := groupUndo([]func() error{
		func() error { calls[0]++; return nil },
		func() error { calls[1]++; return fail },
	})
	if err := u(); !errors.Is(err, ide.ErrExists) {
		t.Fatalf("err %v", err)
	}
	fail = nil
	if err := u(); err != nil {
		t.Fatal(err)
	}
	if calls[0] != 1 || calls[1] != 2 {
		t.Fatalf("calls %v", calls)
	}
}

func TestDeleteLostChangesCancelIsDefault(t *testing.T) {
	root, _ := diskFixture(t)
	hookTrash(t)
	h := newHarness(t, root, nil)
	h.waitTree()
	s := h.s
	img := filepath.Join(root, "game.d64")
	if !s.openPath(img) {
		t.Fatal(s.status)
	}
	h.frame()
	d := s.disk.cur
	s.diskRenameDisk(d)
	s.gfx.ask.submit("My Disk")
	s.expDelete(s.expFind(img))
	if s.modal == nil {
		t.Fatal("no modal")
	}
	for _, b := range s.modal.btns {
		if b.cancel != b.def {
			t.Fatalf("default is %q", b.label)
		}
	}
}

func TestUndoDeleteReopensDiskTab(t *testing.T) {
	root, _ := diskFixture(t)
	h := newHarness(t, root, nil)
	h.waitTree()
	s := h.s
	img := filepath.Join(root, "game.d64")
	if !s.openPath(img) {
		t.Fatal(s.status)
	}
	h.frame()
	if got := s.openPathsUnder(img); len(got) != 1 || got[0] != img {
		t.Fatalf("open paths %v", got)
	}
	if got := s.openPathsUnder(root); len(got) != 1 {
		t.Fatalf("open under root %v", got)
	}
	s.closePath(img)
	if len(s.openPathsUnder(img)) != 0 {
		t.Fatal("tab still open")
	}
	e := &trashEntry{name: "game.d64", dir: root, reopen: []string{img}, undo: func() error { return nil }}
	s.trashStack = []*trashEntry{e}
	s.undoDelete(e)
	if len(s.openPathsUnder(img)) != 1 {
		t.Fatal("disk tab not reopened")
	}
}

func TestUndoDeleteLabelShowsFolder(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	if got := s.undoDeleteLabel(&trashEntry{name: "a.asm", dir: filepath.Join(root, "src", "lib")}); got != "a.asm (src/lib)" {
		t.Fatal(got)
	}
	if got := s.undoDeleteLabel(&trashEntry{name: "a.asm", dir: root}); got != "a.asm" {
		t.Fatal(got)
	}
}
