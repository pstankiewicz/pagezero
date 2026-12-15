package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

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

func TestUndoDeleteBringsBackUnsavedEdits(t *testing.T) {
	root := demoProject(t)
	p := filepath.Join(root, "readme.txt")
	ide.TrashHook = func(p string) error { return os.Rename(p, p+".trashed") }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	od, err := s.openFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s.show(od)
	h.typeText("EDITED")
	want := string(od.doc.Buf.Bytes())
	if string(s.unsavedTextsUnder(p)[p]) != want {
		t.Fatal("the unsaved text is not captured")
	}
	s.expDelete(s.expFind(p))
	s.answerModal(0) // Move to trash
	if s.docByPath(p) != nil {
		t.Fatal("the tab is still open")
	}
	if len(s.trashStack) != 0 {
		t.Fatal("TrashHook has no undo, so the stack should be empty")
	}
	// An entry with an undo that puts the file back: the unsaved text returns.
	orig, _ := os.ReadFile(p + ".trashed")
	s.trashStack = nil
	en := &trashEntry{name: "readme.txt", dir: root, reopen: []string{p}, unsaved: map[string][]byte{p: []byte(want)},
		undo: func() error { return os.WriteFile(p, orig, 0o644) }}
	s.trashStack = []*trashEntry{en}
	s.undoDelete(en)
	d := s.docByPath(p)
	if d == nil {
		t.Fatal("tab not reopened")
	}
	if string(d.doc.Buf.Bytes()) != want || !d.doc.Buf.Modified() {
		t.Fatalf("unsaved edit lost: modified=%v text=%q", d.doc.Buf.Modified(), d.doc.Buf.Bytes())
	}
}

func TestUndoDeleteListSubmenu(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	s := h.s
	n := 0
	mk := func(name string) *trashEntry {
		return &trashEntry{name: name, dir: root, undo: func() error { n++; return nil }}
	}
	a, b := mk("a.txt"), mk("b.txt")
	s.trashStack = []*trashEntry{a, b}
	items := s.undoDeleteItems()
	if len(items) != 2 || items[0].label != "b.txt" {
		t.Fatalf("items: %+v", items)
	}
	items[1].act()
	if n != 1 || len(s.trashStack) != 1 || s.trashStack[0] != b {
		t.Fatalf("undo of the older entry: n=%d stack=%d", n, len(s.trashStack))
	}
}

// A modified disk (or picture, or hex) tab is warned about, and the modal
// says the changes cannot be restored.
func TestDeleteDirtyDiskTabWarns(t *testing.T) {
	root, _ := diskFixture(t)
	ide.TrashHook = func(p string) error { return os.Rename(p, p+".trashed") }
	defer func() { ide.TrashHook = nil }()
	h := newHarness(t, root, nil)
	h.waitTree()
	s := h.s
	img := filepath.Join(root, "game.d64")
	if !s.openPath(img) {
		t.Fatalf("not opened: %s", s.status)
	}
	h.frame()
	d := s.disk.cur
	h.press(key.NameDownArrow, 0)
	s.diskRenameDisk(d)
	s.gfx.ask.submit("My Disk")
	if !d.modified() {
		t.Fatal("the disk is not modified")
	}
	if got := s.dirtyPathsUnder(img); len(got) != 1 || got[0] != img {
		t.Fatalf("dirty %v", got)
	}
	if got := s.dirtyPathsUnder(root); len(got) != 1 {
		t.Fatalf("dirty under the folder %v", got)
	}
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(img))
	if s.modal == nil || !strings.Contains(s.modal.msg, "unsaved") || !strings.Contains(s.modal.msg, s.tr.T("explorer_delete_unsaved_lost")) {
		t.Fatalf("no warning with the lost-changes line: %+v", s.modal)
	}
}

func TestDeletePermanentSaysSo(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(string) error { return ide.ErrNoTrash }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(filepath.Join(root, "readme.txt")))
	s.answerModal(0) // Delete
	if want := s.tr.TF("explorer_deleted_permanent", map[string]any{"Name": "readme.txt"}); s.status != want {
		t.Fatalf("status %q, want %q", s.status, want)
	}
}
