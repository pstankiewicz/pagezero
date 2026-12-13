package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/ide"
)

func tabMenuHarness(t *testing.T) *harness {
	t.Helper()
	h := findHarness(t, map[string]string{"b.asm": "rts\n", "c.asm": "rts\n", "d.asm": "rts\n"})
	root := h.s.exp.rootPath()
	for _, n := range []string{"b.asm", "c.asm", "d.asm"} {
		if !h.s.openPath(filepath.Join(root, n)) {
			t.Fatalf("cannot open %s", n)
		}
		h.frame()
	}
	return h
}

func tabItem(items []menuItem, label string) *menuItem {
	for i := range items {
		if items[i].label == label {
			return &items[i]
		}
	}
	return nil
}

// The tab menu closes the tabs to the right and the tabs that are saved, and
// offers Copy Path and Reveal.
func TestTabMenuCloseRightSavedAndPath(t *testing.T) {
	h := tabMenuHarness(t)
	s := h.s
	g := s.fgroup()
	if len(g.tabs) != 4 {
		t.Fatalf("%d tabs", len(g.tabs))
	}
	items := s.tabMenuItems(g, 3)
	if it := tabItem(items, "Close to the Right"); it == nil || !it.disabled {
		t.Fatalf("Close to the Right on the last tab: %+v", it)
	}
	for _, l := range []string{"Copy Path", "Reveal in File Manager"} {
		if it := tabItem(items, l); it == nil || it.disabled {
			t.Fatalf("%s: %+v", l, it)
		}
	}
	// Close to the right of the second tab leaves two.
	keep := g.tabs[:2:2]
	items = s.tabMenuItems(g, 1)
	it := tabItem(items, "Close to the Right")
	if it.disabled {
		t.Fatal("Close to the Right is greyed")
	}
	it.act()
	if len(g.tabs) != 2 || g.tabs[0] != keep[0] || g.tabs[1] != keep[1] {
		t.Fatalf("%d tabs after Close to the Right", len(g.tabs))
	}
	// Close Saved keeps a tab with unsaved changes.
	dirty := g.tabs[1]
	if _, err := dirty.od.doc.Buf.Edit(0, 0, []byte("x"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	items = s.tabMenuItems(g, 0)
	tabItem(items, "Close Saved").act()
	if len(g.tabs) != 1 || g.tabs[0] != dirty || s.modal != nil {
		t.Fatalf("%d tabs, modal %v", len(g.tabs), s.modal != nil)
	}
	if it := tabItem(s.tabMenuItems(g, 0), "Close Saved"); !it.disabled {
		t.Fatal("Close Saved is not greyed with nothing saved")
	}
	_ = ide.CmdViewSplitRight
}
