package ui

import (
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// No command in the main states (no project, a project, a debug session) is
// greyed out with the generic "not available now": each says what is missing.
func TestNoCommandUsesTheGenericReason(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		states := map[string]*harness{
			"empty":   newHarness(t, "", nil),
			"project": projectWindow(t, map[string]string{"pagezero.toml": machineToml, "a.asm": "\trts\n"}, "a.asm"),
		}
		dbg := projectWindow(t, map[string]string{"pagezero.toml": machineToml, "a.asm": "\trts\n"}, "a.asm")
		dbg.s.dbg = newDebugUI()
		dbg.s.dbgStatus.Active = true
		states["debugging"] = dbg
		for name, h := range states {
			s := h.s
			if lang != "en" {
				tr, err := i18n.New(lang)
				if err != nil {
					t.Fatal(err)
				}
				s.tr = tr
			}
			generic := s.tr.T("palette_why_generic")
			for _, c := range ide.AllCommands {
				if on, _ := s.cmdState(c); on {
					continue
				}
				if r := s.cmdDisabledReason(c); r == "" || r == generic {
					t.Errorf("%s/%s: %s has the reason %q", lang, name, c, r)
				}
			}
		}
	}
}

// No two commands share a title in a language, so the menu and the palette
// never show two rows that read the same.
func TestCommandTitlesAreUnique(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := newHarness(t, "", nil)
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		seen := map[string]ide.Command{}
		for _, c := range ide.AllCommands {
			title := h.s.cmdTitle(c)
			if prev, ok := seen[title]; ok {
				t.Errorf("%s: %s and %s are both %q", lang, prev, c, title)
			}
			seen[title] = c
		}
	}
}
