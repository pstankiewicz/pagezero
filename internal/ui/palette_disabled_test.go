package ui

import (
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// R65E-R2: the text for a disabled command comes from one template with
// named fields, in the palette and the menus alike.
func TestPaletteDisabledTextIsOneTemplate(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, _ := i18n.New(lang)
		s := newState(Options{Tr: tr}, func() {})
		var c ide.Command
		for _, x := range ide.AllCommands {
			if s.cmdDisabledReason(x) != "" {
				c = x
				break
			}
		}
		if c == "" {
			t.Fatal("no disabled command without a project")
		}
		want := tr.TF("cmd_disabled", map[string]any{"Title": s.cmdTitle(c), "Reason": s.cmdDisabledReason(c)})
		if got := s.disabledText(c); got != want {
			t.Errorf("%s menu: %q, want %q", lang, got, want)
		}
		s.openPalette(palCommands)
		for i, it := range s.pal.items {
			if !it.enabled && it.reason != "" {
				s.paletteRun(i)
				if w := tr.TF("cmd_disabled", map[string]any{"Title": it.title, "Reason": it.reason}); s.status != w {
					t.Errorf("%s palette: %q, want %q", lang, s.status, w)
				}
				break
			}
		}
	}
}
