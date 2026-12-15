package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/ide"
)

func trashToastText(s *state) string {
	for _, tt := range s.toasts.list {
		if tt.key == "trash" {
			return tt.text
		}
	}
	return ""
}

// A few thousand nested selected nodes must resolve fast and correctly.
func TestDeleteTargetsLinear(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	e := &s.exp
	top := &node{name: "top", path: filepath.Join(root, "top"), dir: true, parent: e.root}
	e.root.kids = append(e.root.kids, top)
	e.multi = map[*node]bool{top: true}
	var leaves []*node
	const k = 4000
	for i := 0; i < k; i++ {
		c := &node{name: fmt.Sprint("f", i), path: filepath.Join(top.path, fmt.Sprint("f", i)), parent: top}
		top.kids = append(top.kids, c)
		e.multi[c] = true
		leaves = append(leaves, c)
	}
	e.dirty = true
	start := time.Now()
	got := s.expDeleteTargets(top)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("too slow: %v", d)
	}
	if len(got) != 1 || got[0] != top {
		t.Fatalf("nested selection: got %d targets", len(got))
	}
	_ = leaves
}

func TestTrashToastPartialNoUndo(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a := s.expFind(filepath.Join(root, "readme.txt"))
	s.trashToast([]*node{a}, func() error { return nil }, nil, nil, trashNote{failed: 1, first: "x", err: "boom", noUndo: 2})
	if txt := trashToastText(s); txt == "" || !contains(txt, "without Undo") || !contains(txt, "1 failed") {
		t.Fatalf("toast %q", txt)
	}
	s.toasts.list = nil
	s.trashToast([]*node{a}, nil, nil, nil, trashNote{failed: 1, first: "x", err: "boom", noUndo: 1})
	if txt := trashToastText(s); !contains(txt, "no Undo") || !contains(txt, "1 failed") {
		t.Fatalf("toast %q", txt)
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestAllFailedDeleteWarns(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(p string) error { return errors.New("boom") }
	t.Cleanup(func() { ide.TrashHook = nil })
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	s.exp.sel = a
	s.expSelectToggle(b, a)
	s.expDelete(b)
	s.answerModal(0)
	if txt := trashToastText(s); !contains(txt, "2 failed") {
		t.Fatalf("toast %q", txt)
	}
}

func TestPermanentDeleteDropsSelection(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(p string) error { return ide.ErrNoTrash }
	t.Cleanup(func() { ide.TrashHook = nil })
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	s.exp.sel = a
	s.expSelectToggle(b, a)
	s.expDelete(b)
	s.answerModal(0) // trash question
	if s.modal == nil {
		t.Fatal("no permanent-delete question")
	}
	s.answerModal(0)
	if len(s.exp.multi) != 0 {
		t.Fatalf("deleted nodes kept in multi: %d", len(s.exp.multi))
	}
	if s.exp.sel == a || s.exp.sel == b {
		t.Fatal("sel still on a deleted node")
	}
	if s.exp.sel == nil {
		t.Fatal("sel not moved")
	}
}

func TestDiskContainerMenuLabel(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	s.exp.sel = a
	s.expSelectToggle(b, a)
	if got := s.deleteMenuLabel(b); got == s.tr.T("explorer_delete") {
		t.Fatalf("label %q", got)
	}
}
