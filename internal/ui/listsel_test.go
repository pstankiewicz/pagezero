package ui

import (
	"testing"

	"gioui.org/io/key"
)

func TestClampSel(t *testing.T) {
	for _, c := range []struct{ i, n, want int }{
		{-1, 0, 0}, {0, 0, 0}, {5, 0, 0}, {-3, 4, 0}, {2, 4, 2}, {9, 4, 3},
	} {
		if got := clampSel(c.i, c.n); got != c.want {
			t.Errorf("clampSel(%d,%d) = %d, want %d", c.i, c.n, got, c.want)
		}
	}
}

// With a list a filter has emptied, no navigation key may panic or leave a
// row selected.
func TestEmptyListsSurviveNavigationKeys(t *testing.T) {
	keys := []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown,
		key.NameHome, key.NameEnd, key.NameReturn}
	lists := []struct {
		name  string
		open  func(h *harness)
		empty func(h *harness)
		sel   func(h *harness) int
		n     func(h *harness) int
	}{
		{"examples",
			func(h *harness) { h.s.openExamples() },
			func(h *harness) { h.s.exw.search.SetText("zzzzqqqq") },
			func(h *harness) int { return h.s.exw.sel },
			func(h *harness) int { return len(h.s.exw.shown) }},
		{"routines",
			func(h *harness) { h.s.openRoutines() },
			func(h *harness) { h.s.rw.search.SetText("zzzzqqqq") },
			func(h *harness) int { return h.s.rw.sel },
			func(h *harness) int { return len(h.s.rw.shown) }},
		{"encyclopedia",
			func(h *harness) { h.s.openEncyclopedia("") },
			func(h *harness) { h.s.enc.search.SetText("zzzzqqqq") },
			func(h *harness) int { return h.s.enc.sel },
			func(h *harness) int { return len(h.s.enc.shown) }},
		{"palette",
			func(h *harness) { h.s.openPalette(palCommands) },
			func(h *harness) { h.s.pal.ed.SetText("zzzzqqqq") },
			func(h *harness) int { return h.s.pal.sel },
			func(h *harness) int { return len(h.s.pal.items) }},
	}
	for _, l := range lists {
		t.Run(l.name, func(t *testing.T) {
			h := exHarness(t)
			l.open(h)
			h.frame()
			h.frame()
			l.empty(h)
			h.frame()
			h.frame()
			if n := l.n(h); n != 0 {
				t.Fatalf("the nonsense filter left %d rows", n)
			}
			for _, k := range keys {
				h.press(k, 0)
				if sel := l.sel(h); sel > 0 {
					t.Fatalf("%s: selection %d in an empty list", k, sel)
				}
			}
		})
	}
}
