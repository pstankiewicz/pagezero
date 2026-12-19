package ui

import (
	"image"
	"testing"

	"pagezero/internal/i18n"
)

// At 600 px no tool dialog cuts a label: the long ones wrap and their rows
// grow (audit 27 B27-N4).
func TestToolDialogLabelsNotCutAt600(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := ringHarness(t)
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		h.size = image.Pt(600, 700)
		for _, kind := range []string{"table", "gradient", "text", "scroller", "calc", "mux"} {
			h.s.closeTool()
			h.s.openTool(kind)
			h.frame()
			h.frame()
			if h.s.td == nil {
				t.Errorf("%s: dialog did not open", kind)
				continue
			}
			isLabel := map[string]bool{}
			for _, f := range h.s.td.fields {
				isLabel[f.key] = true
			}
			var clipped []string
			textClipSpy = func(x string) { clipped = append(clipped, x) }
			h.frame()
			textClipSpy = nil
			for _, c := range clipped {
				if isLabel[c] {
					t.Errorf("%s %s: label cut: %q", lang, kind, c)
				}
			}
		}
	}
}
