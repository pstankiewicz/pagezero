package ui

import (
	"path/filepath"
	"runtime"
	"strings"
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

func TestPaletteFileHintNamesTheSideKey(t *testing.T) {
	h := newHarnessOpts(t, Options{Path: demoProject(t)})
	s := h.s
	s.openPalette(palFiles)
	want := "Ctrl+Enter"
	if runtime.GOOS == "darwin" {
		want = "⌘⏎"
	}
	if got := s.palHintText(); !strings.Contains(got, want) {
		t.Fatalf("hint %q lacks %q", got, want)
	}
	s.openPalette(palCommands)
	if strings.Contains(s.palHintText(), "Enter") || strings.Contains(s.palHintText(), "⏎") {
		t.Fatalf("command mode names the side key: %q", s.palHintText())
	}
}
