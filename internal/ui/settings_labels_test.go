package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/settings"
)

// Every row of the settings dialog has a translated label: a raw message ID
// or tool ID such as vice_vic20 is never shown for the VICE rows.
func TestSettingsRowLabelsTranslated(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		s.openSettings()
		for _, r := range s.setd.rows {
			got := s.settingsLabel(r)
			if got == "" || strings.HasPrefix(got, "settings_") || strings.HasPrefix(got, "vice_") || got == "vice" {
				t.Errorf("%s: row %d/%q shows %q", lang, r.kind, r.id, got)
			}
		}
		// Rows that name a program keep its own name, the VICE rows name the machine.
		for _, k := range settings.ToolKeys {
			if strings.HasPrefix(k.ID, "vice") {
				got := s.settingsLabel(setRow{kind: setTool, id: k.ID})
				if !strings.HasPrefix(got, "VICE (") {
					t.Errorf("%s: %s label %q", lang, k.ID, got)
				}
			}
		}
	}
}
