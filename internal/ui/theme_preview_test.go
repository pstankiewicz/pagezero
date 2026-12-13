package ui

import (
	"image"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/theme"
)

func TestThemeMenuPreviewsAndRestores(t *testing.T) {
	defer theme.Use(nil)
	fakeSystem(t, true, true)
	h := newHarnessOpts(t, Options{})
	s := h.s
	s.applyTheme("pagezero-dark", false)
	items := s.appearanceItems()
	nord := -1
	for i, it := range items {
		if it.cmd == ide.CmdThemeNord {
			nord = i
		}
	}
	if nord < 0 {
		t.Fatal("no Nord row")
	}
	pop := newPopup(items, image.Point{})
	s.menu.pop = pop
	pop.sel = nord
	s.themePreviewFrame()
	if tok().ID != "nord" {
		t.Fatalf("highlighting Nord shows %q", tok().ID)
	}
	if s.themeCommitted.ID != "pagezero-dark" {
		t.Fatalf("the chosen theme changed to %q by a preview", s.themeCommitted.ID)
	}
	// The highlight leaves the themes (the separator row): back.
	pop.sel = -1
	s.themePreviewFrame()
	if tok().ID != "pagezero-dark" {
		t.Fatalf("after leaving: %q", tok().ID)
	}
	// Highlight again, then close the menu (Escape): back.
	pop.sel = nord
	s.themePreviewFrame()
	s.menu.pop = nil
	s.themePreviewFrame()
	if tok().ID != "pagezero-dark" {
		t.Fatalf("after closing: %q", tok().ID)
	}
	// Choosing the row commits it.
	s.menu.pop = pop
	s.themePreviewFrame()
	s.runCommand(ide.CmdThemeNord)
	s.menu.pop = nil
	s.themePreviewFrame()
	if tok().ID != "nord" || s.themeCommitted.ID != "nord" {
		t.Fatalf("commit: %q / %q", tok().ID, s.themeCommitted.ID)
	}
}
