package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
	"pagezero/internal/project"
)

func TestNewProjectDialogCreatesAndOpens(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	parent := t.TempDir()
	s.np.last = parent
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if !s.np.open || s.np.parent != parent || len(s.np.list) != 23 {
		t.Fatalf("dialog: open %v parent %q templates %d", s.np.open, s.np.parent, len(s.np.list))
	}
	// An empty name is refused and the dialog stays.
	h.press(key.NameReturn, 0)
	h.frame()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("empty name: open %v err %q", s.np.open, s.np.err)
	}
	// Pick the third template (Down twice), a reserved name, then a good one.
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	if s.np.sel != 2 {
		t.Fatalf("selected %d", s.np.sel)
	}
	h.typeText("con")
	h.press(key.NameReturn, 0)
	h.frame()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("reserved name: open %v err %q", s.np.open, s.np.err)
	}
	s.np.ed.SetText("irqdemo")
	h.press(key.NameReturn, 0)
	h.frame()
	if s.np.open {
		t.Fatalf("dialog still open: %q", s.np.err)
	}
	dir := filepath.Join(parent, "irqdemo")
	if _, err := project.Load(dir); err != nil {
		t.Fatal(err)
	}
	h.waitFor("new project", func() bool { return s.wsLoaded && s.ws.Project != nil && s.ws.Project.Root == dir })
	if !strings.HasSuffix(filepath.ToSlash(s.doc.Path), "irqdemo/src/main.asm") {
		t.Fatalf("shown file %q", s.doc.Path)
	}
	// The parent is remembered, and a second project with the same name is refused.
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if s.np.parent != parent {
		t.Fatalf("parent %q", s.np.parent)
	}
	s.np.ed.SetText("irqdemo")
	s.createProject()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("existing folder: open %v err %q", s.np.open, s.np.err)
	}
	if _, err := os.Stat(filepath.Join(dir, "build")); err == nil {
		t.Fatal("something was built or overwritten")
	}
	// Escape closes it.
	h.press(key.NameEscape, 0)
	h.frame()
	if s.np.open {
		t.Fatal("Escape did not close the dialog")
	}
}

func TestNewProjectBrowseSetsFolder(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	other := t.TempDir()
	s.dlg.chooseFolder = func() (string, error) { return other, nil }
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	s.browseNewProject()
	h.waitFor("folder", func() bool { return s.np.parent == other })
}
