package ui

import (
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/extools"
	"pagezero/internal/i18n"
)

// The installer's own errors are sentences in the UI's language (audit 65B,
// R65B-P2); a tool's or curl's text is still quoted.
func TestXtErrText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, e := range []error{extools.ErrNotHTTPS, extools.ErrTooLarge, extools.ErrHashMismatch,
			extools.ErrUnsafePath, extools.ErrLink, extools.ErrNoCurl,
			fmt.Errorf("x: %w", extools.ErrHashMismatch),
			&extools.NamedError{Err: extools.ErrNoBinary, Name: "mega65.exe"},
			&extools.NamedError{Err: extools.ErrForeignFolder, Name: "/tools/m65"}} {
			got := s.xtErrText(e)
			if got == e.Error() || strings.HasPrefix(got, "xt_") || got == "" {
				t.Errorf("%s: %v -> %q", lang, e, got)
			}
		}
		if got := s.xtErrText(&extools.NamedError{Err: extools.ErrNoBinary, Name: "mega65.exe"}); !strings.Contains(got, "mega65.exe") {
			t.Errorf("%s: name missing: %q", lang, got)
		}
		if got := s.xtErrText(fmt.Errorf("curl: (6) host\nmore")); got != "curl: (6) host" {
			t.Errorf("quoted: %q", got)
		}
	}
}
