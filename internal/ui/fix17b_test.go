package ui

import (
	"image"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// drawAndClips runs two frames and returns the texts drawn in the second and
// the texts the shell cut with an ellipsis.
func drawAndClips(h *harness) (drawn, clipped []string) {
	h.frame()
	textSpy = func(x string) { drawn = append(drawn, x) }
	textClipSpy = func(x string) { clipped = append(clipped, x) }
	h.frame()
	textSpy, textClipSpy = nil, nil
	return drawn, clipped
}

// With no macros the list says how to record one; "No matches" is only for
// a filter that hides rows (A17-N3).
func TestMacroListEmptyStates(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := quietHarness(t)
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		h.size = image.Pt(600, 760)
		h.s.macroManageList()
		drawn, clipped := drawAndClips(h)
		if !slices.Contains(drawn, tr.T("macro_none_yet")) || slices.Contains(drawn, tr.T("palette_no_results")) {
			t.Errorf("%s: empty list draws %q", lang, drawn)
		}
		if len(clipped) > 0 {
			t.Errorf("%s: cut text %q", lang, clipped)
		}
		// A filter over a non-empty list says "no matches".
		h.s.pal.refs = append(h.s.pal.refs, palItem{title: "alpha", enabled: true})
		h.s.pal.ed.SetText("zzz")
		drawn, _ = drawAndClips(h)
		if !slices.Contains(drawn, tr.T("palette_no_results")) || strings.Contains(strings.Join(drawn, "|"), tr.T("macro_none_yet")) {
			t.Errorf("%s: filtered list draws %q", lang, drawn)
		}
	}
}
