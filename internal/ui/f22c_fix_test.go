package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

func TestSelectToggleOffMovesSelection(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	s.exp.sel = a
	s.expSelectToggle(b, a)
	s.expSelectToggle(b, a) // off again
	if s.exp.sel == b || s.exp.anchor == b || s.exp.multi[b] {
		t.Fatalf("deselected row still current: sel=%v multi=%d", s.exp.sel == b, len(s.exp.multi))
	}
	if !s.exp.multi[s.exp.sel] || s.exp.anchor != s.exp.sel {
		t.Fatal("sel not in multi")
	}
	if got := s.expDeleteTargets(s.exp.sel); len(got) != 1 || got[0] == b {
		t.Fatal("delete takes the deselected row")
	}
	s.expSelectToggle(s.exp.sel, nil) // last one off
	if s.exp.multi != nil {
		t.Fatal("multi not cleared")
	}
}

func TestTomlFieldLineIndexless(t *testing.T) {
	src := "name = \"x\"\n[[targets]]\nname = \"a\"\nbogus = 1\n[[targets]]\nname = \"b\"\n"
	_, err := project.Parse([]byte(src), t.TempDir())
	var ve *project.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err %v", err)
	}
	line, _ := tomlErrPos(err, src)
	if line != 4 {
		t.Fatalf("line %d", line)
	}
	if got := tomlFieldLine(src, "targets.bogus"); got != 4 {
		t.Fatalf("targets.bogus: %d", got)
	}
	if got := tomlFieldLine(src, "targets[0].bogus"); got != 4 {
		t.Fatalf("indexed: %d", got)
	}
	if got := tomlFieldLine(src, "targets.nothing"); got != 2 {
		t.Fatalf("parent: %d", got)
	}
}

func TestPartialDeleteToast(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	bad := filepath.Join(root, "Alpha.bas")
	ide.TrashHook = func(p string) error {
		if p == bad {
			return errors.New("boom")
		}
		return os.Rename(p, p+".trashed")
	}
	t.Cleanup(func() { ide.TrashHook = nil })
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(bad)
	s.exp.sel = a
	s.expSelectToggle(b, a)
	s.expDelete(b)
	s.answerModal(0)
	var text string
	for _, tt := range s.toasts.list {
		if tt.key == "trash" {
			text = tt.text
		}
	}
	if !strings.Contains(text, "1 failed") || !strings.Contains(text, "Alpha.bas") {
		t.Fatalf("toast %q", text)
	}
}

func TestNoAskStillAsksForSelection(t *testing.T) {
	root := demoProject(t)
	hookTrash(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.sess.TrashNoAsk = true
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	s.exp.sel = a
	s.expSelectToggle(b, a)
	s.expDelete(b)
	if s.modal == nil {
		t.Fatal("no question for 2 items")
	}
	s.answerModal(0)
	if len(s.exp.multi) != 0 {
		t.Fatal("deleted nodes kept in multi")
	}
}

func TestMenuLabelAndUndoLabel(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b := s.expFind(filepath.Join(root, "readme.txt")), s.expFind(filepath.Join(root, "Alpha.bas"))
	if got := s.deleteMenuLabel(a); got != "Delete" {
		t.Fatal(got)
	}
	s.exp.sel = a
	s.expSelectToggle(b, a)
	if got := s.deleteMenuLabel(b); got != "Delete 2 items" {
		t.Fatal(got)
	}
	e := &trashEntry{name: "2 items", dir: filepath.Join(root, "src"), dirs: []string{filepath.Join(root, "src"), root}}
	if got := s.undoDeleteLabel(e); got != "2 items" {
		t.Fatal(got)
	}
}

func TestPlCount(t *testing.T) {
	want := map[int]int{1: 0, 2: 1, 3: 1, 4: 1, 5: 2, 11: 2, 12: 2, 14: 2, 15: 2, 21: 2, 22: 1, 24: 1, 25: 2, 102: 1, 112: 2}
	for n, w := range want {
		if got := plCount(n); got != w {
			t.Errorf("%d: %d want %d", n, got, w)
		}
	}
	h := newHarnessOpts(t, Options{Path: demoProject(t)})
	s := h.s
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s.tr = pl
	three := make([]*node, 3)
	five := make([]*node, 5)
	if got := s.deleteLabel(three); got != "3 elementy" {
		t.Fatal(got)
	}
	if got := s.deleteLabel(five); got != "5 elementów" {
		t.Fatal(got)
	}
}
