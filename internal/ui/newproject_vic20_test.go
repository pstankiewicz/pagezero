package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// The VIC-20 template asks for the RAM expansion, and the project gets it.
func TestNewProjectVIC20Expansion(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	parent := t.TempDir()
	s.np.last = parent
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	s.np.sel = -1
	for i, tpl := range s.np.list {
		if tpl.ID == "vic20-asm" {
			s.np.sel = i
		}
	}
	if s.np.sel < 0 {
		t.Fatal("no VIC-20 template")
	}
	s.np.exp = 2 // "8k"
	h.frame()
	if got := s.expansionText("8k"); !strings.Contains(got, "8") || !strings.Contains(got, "$1201") {
		t.Fatalf("label %q", got)
	}
	if got := s.expansionText("none"); !strings.Contains(got, "$1001") {
		t.Fatalf("label %q", got)
	}
	s.np.ed.SetText("vicdemo")
	s.createProject()
	if s.np.open {
		t.Fatalf("dialog still open: %q", s.np.err)
	}
	p, err := project.Load(filepath.Join(parent, "vicdemo"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Machine != "vic20" || p.Expansion != "8k" {
		t.Fatalf("project %s %s", p.Machine, p.Expansion)
	}
}
