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

// The tile/map captions wrap instead of being cut: every word of both
// captions is drawn, in lines that fit the window (B18-N2).
func TestTileCaptionsWrap(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := chromeHarness(t, "tiles", image.Pt(600, 760))
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.ed.tr = tr
		var drawn []string
		textSpy = func(s string) { drawn = append(drawn, s) }
		h.frame()
		textSpy = nil
		all := strings.Join(drawn, " ")
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		for _, d := range drawn {
			if w := h.ed.textW(gtx, h.th, d, 12); w > h.size.X {
				t.Errorf("%s: %q is %d px", lang, d, w)
			}
		}
		_, ut := h.ed.usage()
		for _, w := range strings.Fields(tr.TF("gfx_tm_tile_info", map[string]any{"Tile": h.ed.tiles.tile, "N": h.ed.tm.Tiles(), "Name": h.ed.tm.TileName(h.ed.tiles.tile), "Uses": h.ed.usesText(ut, h.ed.tiles.tile)})) {
			if !strings.Contains(all, w) {
				t.Errorf("%s: word %q of the tile caption is not drawn", lang, w)
			}
		}
	}
}
