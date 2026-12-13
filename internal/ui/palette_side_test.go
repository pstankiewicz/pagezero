package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/io/key"
)

func TestGoToFileOpensToTheSide(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.openPalette(palFiles)
	h.frame()
	h.waitFor("the file index", func() bool { h.frame(); return len(s.pal.items) > 0 })
	for i, it := range s.pal.items {
		if it.title == "readme.txt" {
			s.pal.sel = i
		}
	}
	before := s.groupCount()
	h.press(key.NameReturn, key.ModShortcut)
	if s.groupCount() != before+1 {
		t.Fatalf("groups %d, want %d", s.groupCount(), before+1)
	}
	if s.pal.open {
		t.Error("the palette stays open")
	}
	_ = filepath.Join
}
