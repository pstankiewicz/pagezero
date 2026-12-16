package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/ide"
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
			h.s.runCommand(ide.CmdToolsWindow)
			h.frame()
			h.frame()
			stop()
			check("tools")
			textClipSpy = nil
		}
	}
}
