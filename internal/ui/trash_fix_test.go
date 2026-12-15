package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestDeleteCancelledByShellIsSilent(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(string) error { return ide.ErrCancelled }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(filepath.Join(root, "readme.txt")))
	if s.modal != nil {
		t.Fatal("a second question was asked after the user said No")
	}
	if _, err := os.Stat(filepath.Join(root, "readme.txt")); err != nil {
		t.Fatal("file gone")
	}
}

func TestUndoDeleteKeepsEntryOnRetryableFailure(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	fail := ide.ErrExists
	e := &trashEntry{name: "x", dir: root, undo: func() error { return fail }}
	s.trashStack = []*trashEntry{e}
	s.undoDelete(e)
	if len(s.trashStack) != 1 {
		t.Fatal("entry dropped after ErrExists")
	}
	fail = ide.ErrNotInTrash
	s.undoDelete(e)
	if len(s.trashStack) != 0 {
		t.Fatal("entry kept although the item is not in the trash")
	}
	if errors.Is(fail, ide.ErrExists) {
		t.Fatal("unreachable")
	}
}

func TestDeleteDirtyTabWarns(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(p string) error { return os.Rename(p, p+".trashed") }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	p := filepath.Join(root, "readme.txt")
	od, err := s.openFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s.show(od)
	h.typeText("edit")
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(p))
	if s.modal == nil || !strings.Contains(s.modal.msg, "unsaved") {
		t.Fatalf("no unsaved-changes warning: %+v", s.modal)
	}
	for _, b := range s.modal.btns {
		if b.label == s.tr.T("btn_trash_no_ask") {
			t.Fatal("no-ask button offered with unsaved edits")
		}
	}
}
