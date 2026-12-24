package ui

import (
	"errors"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/settings"
)

// R65E-B1: a refused settings edit is said in the UI's language, names the
// line or the key, and never shows the English Go text.
func TestSettingsEditErrorText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		for _, c := range []struct {
			err  error
			want string
		}{
			{&settings.EditError{Kind: settings.EditBroken, Line: 7, Err: errors.New("settings: x")}, "7"},
			{&settings.EditError{Kind: settings.EditWouldBreak, Line: 9, Err: errors.New("settings: y")}, "9"},
			{&settings.EditError{Kind: settings.EditNotSimple, Key: "editor.minimap"}, "editor.minimap"},
		} {
			for _, got := range []string{s.osErrText(c.err), s.fileEditErr(c.err)} {
				if !strings.Contains(got, c.want) || strings.Contains(got, "settings:") || strings.Contains(got, "err_") {
					t.Errorf("%s %v: %q", lang, c.err, got)
				}
			}
		}
	}
}
