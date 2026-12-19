package ui

import (
	"image"
	"pagezero/internal/packcmp"
	"strings"
	"testing"
)

// The 1.5 views do not cut meaningful text with an ellipsis (A13-P7, P8, S3,
// S5): X-ray side strip and caption, Flow edge labels and strip, the packers
// rows, the Tools window details, at 600 and 1280 in both languages.
func TestViews15NoCutText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 1280} {
			size := image.Pt(w, 760)
			var drawn []string
			spy := func() { textSpy = func(x string) { drawn = append(drawn, x) } }
			var clipped []string
			textClipSpy = func(x string) { clipped = append(clipped, x) }
			stop := func() { textSpy = nil }
			check := func(what string) {
				for _, c := range clipped {
					t.Errorf("%s %d %s: text does not fit its width: %q", lang, w, what, c)
				}
				clipped = nil
			}

			h := xrayHarness(t, lang)
			h.size = size
			xrayOpen(t, h)
			h.s.xraySelect(100, 6, true)
			spy()
			h.frame()
			stop()
			check("xray")
			joined := strings.Join(drawn, " ")
			if !strings.Contains(joined, strings.Fields(h.s.tr.T("xray_note"))[0]) {
				t.Errorf("%s %d: xray caption not drawn", lang, w)
			}

			drawn = nil
			h = flowHarness(t, lang)
			h.size = size
			flowOpen(t, h)
			spy()
			h.frame()
			stop()
			check("flow")

			drawn = nil
			h = flowHarness(t, lang)
			h.size = size
			spy()
			for _, id := range []string{"spindle", "tscrunch", "d64copy", "dali", "zx0"} {
				h.s.openTools(id)
				h.frame()
				h.frame()
				check("tools " + id)
			}
			stop()
			textClipSpy = nil
		}
	}
}

// The packers rows put the reason for a warning on its own line and write
// numbers with the language's decimal separator (A13-S5).
func TestPackCompareRowsPolishDecimals(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := flowHarness(t, lang)
		row := packcmp.Row{ID: "tscrunch", Status: packcmp.OK, Size: 850, Percent: 85.5, Cycles: 10000, Frames: 0.5, Differs: true}
		got := h.s.packRowText(row).text
		sep := map[string]string{"en": "85.5", "pl": "85,5"}[lang]
		if !strings.Contains(got, sep) || !strings.Contains(got, map[string]string{"en": "0.5", "pl": "0,5"}[lang]) {
			t.Errorf("%s: %q", lang, got)
		}
		if strings.Contains(got, "(") {
			t.Errorf("%s: the note is still in the row: %q", lang, got)
		}
		if got := h.s.decimal(12.3, 1); got != map[string]string{"en": "12.3", "pl": "12,3"}[lang] {
			t.Errorf("%s: decimal %q", lang, got)
		}
	}
}
