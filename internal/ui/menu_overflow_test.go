package ui

import (
	"gioui.org/gpu/headless"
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

// Below 720 px the explorer collapses by itself and comes back when the
// window is wider; View > Explorer still shows it for the moment, and the
// saved setting is not touched.
func TestExplorerCollapsesInNarrowWindow(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	h.size = image.Pt(1000, 600)
	h.frame()
	h.frame()
	wide := h.s.sidebarWidthPx(h.gtxNow())
	if wide == 0 || !h.s.exp.visible {
		t.Fatalf("explorer hidden in a wide window (%d)", wide)
	}
	h.size = image.Pt(500, 600)
	h.frame()
	h.frame()
	if got := h.s.sidebarWidthPx(h.gtxNow()); got != 0 || !h.s.exp.visible {
		t.Fatalf("narrow: width %d, visible setting %v", got, h.s.exp.visible)
	}
	if expNarrowDp != 720 {
		t.Fatalf("expNarrowDp = %d, want 720", expNarrowDp)
	}
	for _, w := range []int{600, 719} {
		h.size = image.Pt(w, 600)
		h.frame()
		h.frame()
		if got := h.s.sidebarWidthPx(h.gtxNow()); got != 0 {
			t.Fatalf("%d px: explorer width %d, want collapsed", w, got)
		}
	}
	h.size = image.Pt(720, 600)
	h.frame()
	h.frame()
	if h.s.sidebarWidthPx(h.gtxNow()) == 0 {
		t.Fatal("720 px: explorer collapsed")
	}
	h.size = image.Pt(500, 600)
	h.frame()
	h.frame()
	h.s.toggleExplorer()
	if h.s.sidebarWidthPx(h.gtxNow()) == 0 || !h.s.exp.visible {
		t.Fatal("View > Explorer did not show it in a narrow window")
	}
	h.size = image.Pt(1000, 600)
	h.frame()
	h.frame()
	if h.s.sidebarWidthPx(h.gtxNow()) == 0 || h.s.exp.forced {
		t.Fatal("explorer did not come back in a wide window")
	}
}

// The More button of the bar is painted (a filled chip with the dots), not
// just laid out: the 420 px shot once looked as if it was missing.
func TestMenuBarMoreButtonDraws(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	h.size = image.Pt(420, 500)
	h.frame()
	h.frame()
	m := h.s.menu.more
	if m.Empty() {
		t.Fatal("no more button at 420 px")
	}
	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	h.frame()
	if err := w.Frame(&h.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: w.Size()})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	bg := img.RGBAAt(m.Min.X-2, m.Min.Y+m.Dy()/2) // the bar beside the button
	diff := 0
	for y := m.Min.Y + 2; y < m.Max.Y-2; y++ {
		for x := m.Min.X + 2; x < m.Max.X-2; x++ {
			if img.RGBAAt(x, y) != bg {
				diff++
			}
		}
	}
	if diff < 20 {
		t.Fatalf("the more button %v is not painted (%d pixels differ from the bar)", m, diff)
	}
}
