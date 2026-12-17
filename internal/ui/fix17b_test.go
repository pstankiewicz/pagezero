package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"pagezero/internal/extools"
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

// The Tools window shows the licence and the settings key on separate lines
// (A17-N4).
func TestToolsDetailsLicenceAndKeySeparate(t *testing.T) {
	h := quietHarness(t)
	tl, ok := extools.ByID("vice")
	if !ok {
		t.Skip("no vice tool")
	}
	lines := h.s.xtDetails(tl)
	for _, l := range lines {
		if strings.Contains(l, tl.Licence) && strings.Contains(l, string(tl.Setting)) {
			t.Errorf("licence and key share a line: %q", l)
		}
	}
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, string(tl.Setting)) }) {
		t.Errorf("no line with the key: %q", lines)
	}
}

// A status message that the bar cuts shows its full text in a tooltip
// (A17-N2).
func TestCutStatusMessageHasTooltip(t *testing.T) {
	h := quietHarness(t)
	h.size = image.Pt(600, 760)
	long := "Bookmark added at src/main.asm:1. The list is in View > Bookmarks, and it keeps every bookmark of the project."
	h.s.status = long
	h.s.sbar.hover = "msg"
	var drawn []string
	h.frame()
	textSpy = func(x string) { drawn = append(drawn, x) }
	h.frame()
	textSpy = nil
	// The bar draws the whole text; the tooltip draws it in wrapped lines.
	n, bar := 0, 0
	for _, d := range drawn {
		if d == long {
			bar++
		} else if len(d) > 20 && strings.Contains(long, d) {
			n++
		}
	}
	if bar < 1 || n < 1 {
		t.Fatalf("the bar drew the text %d times and a tooltip %d lines", bar, n)
	}
}

// A Settings row whose label or value is cut shows the full text in a
// tooltip (A17-N2).
func TestCutSettingsRowHasTooltip(t *testing.T) {
	h := quietHarness(t)
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	h.s.tr = tr
	h.size = image.Pt(420, 760)
	h.s.openSettings()
	h.frame()
	var tips []string
	tipSpy = func(name, _ string) { tips = append(tips, name) }
	defer func() { tipSpy = nil }()
	for i := range h.s.setd.rows {
		h.s.setd.hoverRow, h.s.setd.hoverAt = i, h.s.setd.hoverAt.Add(-time.Hour)
		h.frame()
		h.frame()
	}
	if len(tips) == 0 {
		t.Fatal("no row showed a tooltip at 420 px in Polish")
	}
}
