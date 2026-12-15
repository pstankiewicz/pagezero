package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func toastActLabels(s *state, key string) []toastAct {
	for _, t := range s.toasts.list {
		if t.key == key {
			return t.acts
		}
	}
	return nil
}

func TestTrashNoAskCanBeTurnedBackOn(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(string) error { return nil }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(filepath.Join(root, "readme.txt")))
	acts := toastActLabels(s, "trash")
	if len(acts) != 1 || acts[0].label != s.tr.T("explorer_trash_ask_again") {
		t.Fatalf("acts %+v", acts)
	}
	acts[0].act()
	if s.sess.TrashNoAsk {
		t.Fatal("still not asking")
	}
}

func TestSettingsTrashRow(t *testing.T) {
	h := newHarnessOpts(t, Options{Path: demoProject(t)})
	s := h.s
	s.openSettings()
	idx := -1
	for i, r := range s.setd.rows {
		if r.kind == setTrashAsk {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("no trash row")
	}
	if s.settingsValue(s.setd.rows[idx]) != s.tr.T("settings_on") {
		t.Fatal("asks by default")
	}
	s.settingsToggle(idx)
	if !s.sess.TrashNoAsk || s.settingsValue(s.setd.rows[idx]) != s.tr.T("settings_off") {
		t.Fatal("not switched off")
	}
	s.settingsToggle(idx)
	if s.sess.TrashNoAsk {
		t.Fatal("not switched on again")
	}
}

func TestTrashUndoRestoresFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Recycle Bin has no restore here")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "share"))
	if err := os.MkdirAll(filepath.Join(home, ".Trash"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	p := filepath.Join(root, "readme.txt")
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(p))
	if _, err := os.Stat(p); err == nil {
		t.Fatal("file still there")
	}
	acts := toastActLabels(s, "trash")
	if len(acts) != 2 || acts[0].label != s.tr.T("explorer_trash_undo") {
		t.Fatalf("acts %+v", acts)
	}
	acts[0].act()
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("not restored: %v", err)
	}
	_ = ide.ErrNoTrash
}

func TestDeleteOfLockedFileDoesNotOfferPermanentDelete(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(string) error { return ide.ErrInUse }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.expDelete(s.expFind(filepath.Join(root, "readme.txt")))
	s.answerModal(0)
	if s.modal != nil {
		t.Fatal("a locked file must not lead to a delete-permanently question")
	}
	if !strings.Contains(s.status, s.tr.T("fileerr_in_use")) {
		t.Fatalf("status %q", s.status)
	}
	if _, err := os.Stat(filepath.Join(root, "readme.txt")); err != nil {
		t.Fatal("file gone")
	}
}

func TestTrashUndoReopensClosedTab(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Recycle Bin has no restore here")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "share"))
	if err := os.MkdirAll(filepath.Join(home, ".Trash"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	p := filepath.Join(root, "readme.txt")
	od, err := s.openFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s.show(od)
	s.sess.TrashNoAsk = true
	s.expDelete(s.expFind(p))
	if s.docByPath(p) != nil {
		t.Fatal("the tab is still open")
	}
	acts := toastActLabels(s, "trash")
	if len(acts) == 0 {
		t.Fatal("no undo")
	}
	acts[0].act()
	if s.docByPath(p) == nil {
		t.Fatal("Undo did not bring the tab back")
	}
}

func TestDocReloadedIsNotUndoable(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	p := filepath.Join(root, "readme.txt")
	od, err := s.openFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s.show(od)
	if err := os.WriteFile(p, []byte("new text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.docReloaded(p)
	if _, ok := od.doc.Buf.Undo(); ok {
		t.Fatal("the reload can be undone")
	}
	if od.doc.Buf.Modified() || !strings.Contains(string(od.doc.Buf.Bytes()), "new text") {
		t.Fatal("reload did not take")
	}
}

func TestUndoDeleteCommandBringsBackTheLastTwo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Recycle Bin has no restore here")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "share"))
	if err := os.MkdirAll(filepath.Join(home, ".Trash"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.sess.TrashNoAsk = true
	a, b := filepath.Join(root, "readme.txt"), filepath.Join(root, "main.asm")
	if _, err := os.Stat(b); err != nil {
		t.Skip("no main.asm in the demo project")
	}
	if on, _ := s.cmdState(ide.CmdEditUndoDelete); on {
		t.Fatal("Undo Delete is on with nothing deleted")
	}
	s.expDelete(s.expFind(a))
	s.expDelete(s.expFind(b)) // the second toast replaces the first: its Undo button is gone
	if on, _ := s.cmdState(ide.CmdEditUndoDelete); !on {
		t.Fatal("Undo Delete is off")
	}
	s.runCommand(ide.CmdEditUndoDelete)
	if _, err := os.Stat(b); err != nil {
		t.Fatalf("the last delete is not undone: %v", err)
	}
	s.runCommand(ide.CmdEditUndoDelete)
	if _, err := os.Stat(a); err != nil {
		t.Fatalf("the first delete is not undone: %v", err)
	}
	if on, _ := s.cmdState(ide.CmdEditUndoDelete); on {
		t.Fatal("Undo Delete is still on")
	}
}
