package ui

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
)

// B41-P1: in a low Tools window, Shift+Tab onto "Use this path" scrolls the
// body so the focused button is not clipped.
func TestToolsShiftTabScrollsUsePathIntoView(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := ringHarness(t)
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		h.size = image.Pt(420, 300)
		s := h.s
		s.openTools("")
		for range 6 {
			h.frame()
		}
		x := &s.xt
		if x.bodyTop != 0 {
			t.Fatalf("%s: bodyTop %d at the start", lang, x.bodyTop)
		}
		// Wrap round: Shift+Tab walks back over the foot buttons.
		for range 12 {
			if x.ring.cur == 2 && gtxFocusedPark(h) {
				break
			}
			h.press(key.NameTab, key.ModShift)
			for range 3 {
				h.frame()
			}
		}
		if x.ring.cur != 2 {
			t.Fatalf("%s: ring on stop %d, want 2 (n=%d)", lang, x.ring.cur, x.ring.n)
		}
		if x.bodyTop == 0 {
			t.Errorf("%s: Use this path has the focus but the body did not scroll", lang)
		}
	}
}

func gtxFocusedPark(h *harness) bool { return h.s.xt.bodyFocus == 3 }
