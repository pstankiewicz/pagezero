package ui

import (
	"fmt"
	"image"
	"testing"

	"pagezero/internal/i18n"
)

// The find bar never cuts a label and never leaves the window: the options
// and buttons wrap to another row when the row is too narrow, and the layout
// does not depend on whether a search ran (B25-P1).
func TestFindBarNarrowNoCut(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, bar := range []bool{false, true} {
			h := ringHarness(t)
			forceViceBar(h, bar)
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			h.s.tr = tr
			for _, width := range []int{420, 600, 800} {
				for _, files := range []bool{false, true} {
					for _, repl := range []bool{false, true} {
						for _, searched := range []bool{false, true} {
							h.size = image.Pt(width, 700)
							h.s.closeFind()
							h.s.openFind(repl, files)
							h.s.fb.find.SetText("")
							if searched {
								h.s.fb.find.SetText("rts")
								if files {
									h.s.startFiles()
									h.waitFor("the search", func() bool { return h.s.fb.ff.run != nil && h.s.fb.ff.st.Done })
								} else {
									h.s.findChanged()
								}
							}
							h.frame()
							h.frame()
							var rects []image.Rectangle
							var names []string
							var clipped []string
							findRectSpy = func(l string, r image.Rectangle) { rects, names = append(rects, r), append(names, l) }
							textClipSpy = func(x string) { clipped = append(clipped, x) }
							h.frame()
							findRectSpy, textClipSpy = nil, nil
							what := fmt.Sprintf("%s bar=%v %d files=%v repl=%v searched=%v", lang, bar, width, files, repl, searched)
							for _, c := range clipped {
								t.Errorf("%s: text does not fit: %q", what, c)
							}
							if len(rects) < 4 {
								t.Errorf("%s: only %d buttons drawn", what, len(rects))
							}
							for i, r := range rects {
								if r.Min.X < 0 || r.Max.X > width {
									t.Errorf("%s: %q %v leaves the window", what, names[i], r)
								}
								for j := i + 1; j < len(rects); j++ {
									if r.Overlaps(rects[j]) {
										t.Errorf("%s: %q %v overlaps %q %v", what, names[i], r, names[j], rects[j])
									}
								}
							}
						}
					}
				}
			}
		}
	}
}
