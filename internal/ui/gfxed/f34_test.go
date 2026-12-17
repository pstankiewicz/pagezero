package gfxed

import (
	"image"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/i18n"
)

// The hint under the sheet of a text screen with no character set wraps in
// the panel, in both languages, and loses no word (B18-P4).
func TestScreenNoFontHintWraps(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := chromeHarness(t, "screen", image.Pt(600, 760))
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.ed.tr = tr
		hint := tr.T("gfx_no_font")
		var got []string
		textSpy = func(s string) {
			if strings.Contains(hint, s) && len(s) >= 6 {
				got = append(got, s)
			}
		}
		h.frame()
		textSpy = nil
		if strings.Join(got, " ") != hint {
			t.Errorf("%s: hint drawn as %q, want %q", lang, got, hint)
		}
		sr := h.ed.layout.sheet
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		for _, l := range got {
			if w := h.ed.textW(gtx, h.th, l, ctlSp); sr.Min.X+w > h.size.X {
				t.Errorf("%s: line %q is cut at the window edge", lang, l)
			}
		}
	}
}
