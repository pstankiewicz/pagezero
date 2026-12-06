package ui

import (
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
)

// drawnTexts draws two frames and returns every text seen.
func drawnTexts(h *harness) map[string]bool {
	seen := map[string]bool{}
	textSpy = func(s string) { seen[s] = true }
	defer func() { textSpy = nil }()
	h.frame()
	h.frame()
	return seen
}

func mustTr(t *testing.T, tag string) *i18n.Localizer {
	t.Helper()
	tr, err := i18n.New(tag)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestLanguageSwitchRewordsOpenPanels(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	s := r.s
	s.disp.Do(ide.CmdToggleSID)
	if !s.panel.visible {
		s.disp.Do(ide.CmdToggleProblems)
	}
	s.exp.visible = true

	// A graphics editor holds its own translator.
	ed, err := gfxed.NewEditor(s.tr, gfx.NewBitmap(false))
	if err != nil {
		t.Fatal(err)
	}
	s.addGfx(ed)
	s.gfx.cur = nil
	// A pending status text, a prompt and an open menu are dropped.
	s.status = "old text"
	s.dbg.prompt.active = true
	s.menu.pop = &popup{}

	en, pl := s.tr, mustTr(t, "pl")
	keys := []string{"dbg_tab_stack", "sid_tab_player", "problems_title", "explorer_title"}
	word := func(tr *i18n.Localizer, k string) string {
		if k == "explorer_title" {
			return strings.ToUpper(tr.T(k)) // the explorer draws its title in capitals
		}
		return tr.T(k)
	}
	before := drawnTexts(r.harness)
	for _, k := range keys {
		if !before[word(en, k)] {
			t.Errorf("before: %q (%s) not drawn", word(en, k), k)
		}
	}

	s.setUILanguage("pl", false)
	after := drawnTexts(r.harness)
	for _, k := range keys {
		if !after[word(pl, k)] {
			t.Errorf("after: %q (%s) not drawn", word(pl, k), k)
		}
		if after[word(en, k)] {
			t.Errorf("after: old text %q (%s) still drawn", word(en, k), k)
		}
	}
	if s.status != "" || s.dbg.prompt.active || s.menu.pop != nil {
		t.Errorf("stale state kept: %q %v %v", s.status, s.dbg.prompt.active, s.menu.pop)
	}
}
