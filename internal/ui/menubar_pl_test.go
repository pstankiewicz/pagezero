package ui

import (
	"image"
	"testing"

	"pagezero/internal/i18n"
)

// TestMenuBarFitsInPolish checks that the Polish titles, longer than the
// English ones, still fit the bar at the width the window opens with.
func TestMenuBarFitsInPolish(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(windowWidthDp, 500)}
	h.s = newState(Options{Tr: tr}, func() {})
	h.frame()
	h.frame()
	m := &h.s.menu
	if m.titles[5] != "Budowanie" {
		t.Fatalf("title 5 is %q, the test expects the Polish Build menu", m.titles[5])
	}
	if last := m.rects[len(m.rects)-1]; last.Max.X > h.size.X {
		t.Errorf("the Polish menu bar ends at %d, the window is %d wide", last.Max.X, h.size.X)
	}
}
