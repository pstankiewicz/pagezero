package ui

import (
	"os"
	"path/filepath"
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
