package ui

import (
	"image"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// B28-N3: a Settings label that does not fit the label column wraps; it is
// never cut with an ellipsis, in both languages and at every width.
func TestSettingsLabelsWrapNotCut(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, size := range []image.Point{{420, 600}, {600, 700}, {600, 400}, {800, 700}} {
			h := ringHarness(t)
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			h.s.tr = tr
			h.size = size
			h.s.runCommand(ide.CmdSettingsOpen)
			h.frame()
			h.frame()
			st := &h.s.setd
			if len(st.rows) == 0 {
				t.Fatal("no rows")
			}
			isLabel := map[string]bool{}
			for _, r := range st.rows {
				isLabel[h.s.settingsLabel(r)] = true
			}
			wrapped := false
			for i := range st.rows {
				if st.rows[i].kind == setHeader {
					continue
				}
				st.sel = i
				var clipped []string
				textClipSpy = func(x string) { clipped = append(clipped, x) }
				h.frame()
				h.frame()
				textClipSpy = nil
				for _, c := range clipped {
					if isLabel[c] {
						t.Errorf("%s %v: label cut: %q", lang, size, c)
					}
				}
				if len(st.rows) > 0 && h.s.settingsLabel(st.rows[i]) == tr.T("settings_asm_info") {
					wrapped = true
				}
			}
			if !wrapped {
				t.Logf("%s %v: the gutter label has no row", lang, size)
			}
		}
	}
}
