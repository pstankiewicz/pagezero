package ui

import (
	"os"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplorerInlineNewFolderAndCancel(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.exp.sel = s.exp.root
	s.expNew(true)
	if s.exp.edit == nil || s.exp.edit.ph == nil {
		t.Fatal("no placeholder row")
	}
	s.exp.flatten()
	if s.exp.indexOf(s.exp.edit.ph) < 0 {
		t.Fatal("the field has no row in the tree")
	}
	s.exp.edit.ed.SetText("assets2")
	s.expCommitEdit()
	if st, err := os.Stat(filepath.Join(root, "assets2")); err != nil || !st.IsDir() {
		t.Fatal("folder not created")
	}
	if s.exp.edit != nil {
		t.Fatal("field still open")
	}
	// Escape-style cancel creates nothing; an empty name cancels too.
	s.exp.sel = s.exp.root
	s.expNew(false)
	s.expCommitEdit()
	if s.exp.edit != nil {
		t.Fatal("empty name kept the field")
	}
	s.expNew(false)
	s.expEndEdit()
	s.exp.flatten()
	for _, r := range s.exp.rows {
		if r.n.name == "" && r.n != s.exp.root {
			t.Fatal("placeholder row left behind")
		}
	}
}

func TestExplorerDuplicateAndCollapse(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	n := s.expFind(filepath.Join(root, "readme.txt"))
	s.expDuplicate(n)
	if _, err := os.Stat(filepath.Join(root, "readme copy.txt")); err != nil {
		t.Fatal("no copy")
	}
	for _, k := range s.exp.root.kids {
		if k.dir {
			k.open = true
		}
	}
	s.expCollapseAll()
	for _, k := range s.exp.root.kids {
		if k.open {
			t.Fatalf("%s still open", k.name)
		}
	}
	if !s.exp.root.open {
		t.Fatal("root collapsed")
	}
}

func TestExplorerHeaderButtons(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.frame()
	s := h.s
	s.exp.sel = s.exp.root
	x0 := s.exp.width - 4 - 4*22
	y := menuBarDp + toolbarDp + 13
	h.click(x0+11, y) // New File
	if s.exp.edit == nil || s.exp.edit.folder {
		t.Fatal("New File button did not open the field")
	}
	s.expEndEdit()
	h.frame()
	h.click(x0+22+11, y) // New Folder
	if s.exp.edit == nil || !s.exp.edit.folder {
		t.Fatal("New Folder button did not open the field")
	}
	s.expEndEdit()
	h.frame()
	for _, k := range s.exp.root.kids {
		if k.dir {
			k.open = true
		}
	}
	h.click(x0+44+11, y) // Collapse All
	for _, k := range s.exp.root.kids {
		if k.open {
			t.Fatalf("%s still open", k.name)
		}
	}
}

func TestFileErrTextIsTranslated(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	_, e1 := ide.CreateFile(root, root, "")
	_, e2 := ide.CreateFile(root, root, "a/b")
	_, e3 := ide.CreateFile(root, root, "con")
	_, e4 := ide.Move(root, filepath.Join(root, "readme.txt"), filepath.Join(root, "readme.txt"))
	_, e5 := ide.CreateFile(root, root, "readme.txt")
	for i, e := range []error{e1, e2, e3, e4, e5} {
		if e == nil {
			t.Fatalf("case %d: no error", i)
		}
		en := s.fileErrText(e)
		if en == s.tr.T("fileerr_other") {
			t.Errorf("case %d: not mapped (%v)", i, e)
		}
		s.tr = pl
		if got := s.fileErrText(e); got == en {
			t.Errorf("case %d: Polish text equals English %q", i, got)
		}
		s.tr, _ = i18n.New("en")
	}
}

func TestMoveAndRevealErrorsAreTranslated(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s.tr = pl
	src := &node{path: filepath.Join(root, "src"), name: "src", dir: true}
	lib := &node{path: filepath.Join(root, "src", "lib"), name: "lib", dir: true}
	s.expMoveMany([]*node{src}, lib)
	want := pl.TF("explorer_error", map[string]any{"Err": s.fileErrText(ide.ErrIntoItself)})
	if s.status != want || strings.Contains(s.status, "itself") {
		t.Fatalf("move status %q", s.status)
	}
	s.revealPath(filepath.Join(root, "no", "such"))
	if want := pl.TF("explorer_error", map[string]any{"Err": pl.T("fileerr_reveal")}); s.status != want {
		t.Fatalf("reveal status %q", s.status)
	}
}

// A refused name shows its reason under the field, and the reason goes away
// when the text changes.
func TestExplorerEditErrorShownAtTheField(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.exp.sel = s.exp.root
	s.expNew(false)
	x := s.exp.edit
	x.ed.SetText("readme.txt") // exists
	s.expCommitEdit()
	if s.exp.edit != x || x.err == "" || x.err != s.fileErrText(ide.ErrExists) {
		t.Fatalf("err %q", x.err)
	}
	h.frame()
	h.frame()
	if x.errBox.Empty() {
		t.Fatal("no line under the field")
	}
	x.ed.SetText("fresh.txt")
	h.frame()
	if x.err != "" {
		t.Fatalf("error stayed after the text changed: %q", x.err)
	}
}
