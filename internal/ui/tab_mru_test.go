package ui

import (
	"pagezero/internal/ide"
	"path/filepath"
	"testing"
	"time"
)

func tabPath(s *state) string { return s.fgroup().cur().od.doc.Path }

// Ctrl+Tab goes to the previously shown tab, not the next one by position;
// quick presses go further back.
func TestCtrlTabWalksRecentTabs(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	a, b, c := filepath.Join(root, "src", "main.asm"), filepath.Join(root, "src", "irq.asm"), filepath.Join(root, "readme.txt")
	for _, p := range []string{a, b, c} {
		s.openPath(p)
	}
	// Order of use: c, b, a. Show a again, then b: recent is b, a, c.
	g := s.fgroup()
	idx := func(p string) int {
		for i, t := range g.tabs {
			if t.od != nil && t.od.doc.Path == p {
				return i
			}
		}
		t.Fatalf("no tab %s", p)
		return -1
	}
	s.activate(g, idx(a))
	s.activate(g, idx(b))
	s.stepMRU(1)
	if tabPath(s) != a {
		t.Fatalf("first step went to %s, want %s", tabPath(s), a)
	}
	// Quick second press goes deeper: c.
	s.stepMRU(1)
	if tabPath(s) != c {
		t.Fatalf("second step went to %s, want %s", tabPath(s), c)
	}
	// After the walk window, a press toggles between the last two shown.
	g.mruAt = time.Now().Add(-2 * mruWalkWindow)
	s.stepMRU(1)
	if tabPath(s) != b {
		t.Fatalf("after the walk: %s, want %s", tabPath(s), b)
	}
	g.mruAt = time.Now().Add(-2 * mruWalkWindow)
	s.stepMRU(1)
	if tabPath(s) != c {
		t.Fatalf("toggle back: %s, want %s", tabPath(s), c)
	}
}

// Next Tab and Previous Tab walk the strip in order and wrap around.
func TestNextPreviousTabInStripOrder(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	for _, p := range []string{filepath.Join(root, "src", "main.asm"), filepath.Join(root, "src", "irq.asm"), filepath.Join(root, "readme.txt")} {
		s.openPath(p)
	}
	g := s.fgroup()
	n := len(g.tabs)
	if n < 3 {
		t.Fatalf("%d tabs", n)
	}
	s.activate(g, 0)
	s.runCommand(ide.CmdTabOrderNext)
	if g.active != 1 {
		t.Fatalf("next: %d", g.active)
	}
	s.runCommand(ide.CmdTabOrderPrev)
	s.runCommand(ide.CmdTabOrderPrev)
	if g.active != n-1 {
		t.Fatalf("previous from the first tab: %d, want %d", g.active, n-1)
	}
	s.runCommand(ide.CmdTabOrderNext)
	if g.active != 0 {
		t.Fatalf("next from the last tab: %d", g.active)
	}
}
