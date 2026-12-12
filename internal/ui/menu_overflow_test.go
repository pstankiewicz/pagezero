package ui

import (
	"image"
	"testing"
)

// TestMenuBarOverflow checks that a narrow window moves the titles that do
// not fit into the "more" menu: the titles left in the bar stay whole and do
// not overlap, and every hidden title is reachable from the button.
func TestMenuBarOverflow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, width := range []int{1280, 600, 420} {
			h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
			h.size = image.Pt(width, 700)
			h.frame()
			h.frame()
			m := &h.s.menu
			var shown, hidden int
			prev := 0
			for i, r := range m.rects {
				if r.Empty() {
					hidden++
					continue
				}
				shown++
				if r.Min.X < prev {
					t.Errorf("%s %d: title %d overlaps the one before it", lang, width, i)
				}
				if r.Max.X > width {
					t.Errorf("%s %d: title %d is cut at %d", lang, width, i, r.Max.X)
				}
				prev = r.Max.X
			}
			if hidden == 0 {
				if !m.more.Empty() {
					t.Errorf("%s %d: a more button without hidden titles", lang, width)
				}
				continue
			}
			if width >= 1280 {
				t.Errorf("%s %d: titles hidden in a wide window", lang, width)
			}
			if shown == 0 {
				t.Errorf("%s %d: no title left in the bar", lang, width)
			}
			if m.more.Empty() || m.more.Min.X < prev || m.more.Max.X > width {
				t.Errorf("%s %d: the more button %v overlaps the titles (end %d)", lang, width, m.more, prev)
			}
			h.click(center(m.more).X, center(m.more).Y)
			if m.pop == nil || len(m.pop.items) != hidden {
				t.Fatalf("%s %d: the more menu did not open with %d titles", lang, width, hidden)
			}
			for _, it := range m.pop.items {
				if it.sub == nil || it.label == "" {
					t.Errorf("%s %d: bad row %q in the more menu", lang, width, it.label)
				}
			}
		}
	}
}
