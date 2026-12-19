package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

func TestNoDialectMessages(t *testing.T) {
	for _, c := range []struct {
		tag  string
		why  string
		want []string
	}{
		{"en", "", []string{"needs Simons' BASIC", "Tools > Tools and Emulators"}},
		{"pl", "", []string{"Program wymaga Simons' BASIC", "Narzędzia > Narzędzia i emulatory"}},
		{"en", settings.DialectWhyUnreadable, []string{"cannot be used (the file cannot be read)", "Tools > Tools and Emulators"}},
		{"pl", settings.DialectWhyEmpty, []string{"Nie można użyć obrazu Simons' BASIC (plik jest pusty)"}},
	} {
		tr, err := i18n.New(c.tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		st := ide.Status{Kind: ide.KindNoDialect, SettingsKey: "dialects.simons", SettingsPath: "/x/settings.toml",
			DialectName: "Simons' BASIC", DialectWhy: c.why}
		got := s.describe(st)
		for _, bad := range []string{"dialects.", "settings.toml", "{{"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s/%s: %q shows %q", c.tag, c.why, got, bad)
			}
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s/%s: %q does not contain %q", c.tag, c.why, got, w)
			}
		}
	}
}
