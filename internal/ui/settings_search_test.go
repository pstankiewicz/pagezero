package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func openSettingsFocused(t *testing.T) *harness {
	t.Helper()
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	h.s.runCommand(ide.CmdSettingsOpen)
	h.waitFor("the dialog's focus", func() bool {
		h.frame()
		return !h.s.setd.focus
	})
	return h
}

// A stray Enter or Space right after the dialog opens only arms it: the
// pre-selected Language row does not flip.
func TestSettingsFirstKeyOnlyArms(t *testing.T) {
	h := openSettingsFocused(t)
	s := h.s
	lang := s.isPolish()
	h.press(key.NameReturn, 0)
	h.press(key.NameSpace, 0)
	if !s.setd.armed {
		t.Fatal("not armed")
	}
	if s.isPolish() == lang {
		// Enter armed, Space then changed it: that is the second key.
		t.Fatal("the second key did not act")
	}
	s.closeSettings()
	s.openSettings()
	h.waitFor("focus", func() bool { h.frame(); return !s.setd.focus })
	lang = s.isPolish()
	h.press(key.NameSpace, 0)
	if s.isPolish() != lang {
		t.Fatal("first Space flipped the language")
	}
	h.press(key.NameDownArrow, 0)
	if !s.setd.armed {
		t.Fatal("an arrow does not arm")
	}
}

func TestSettingsSearchFiltersRows(t *testing.T) {
	h := openSettingsFocused(t)
	s := h.s
	all := len(s.setd.rows)
	h.typeText("wrap")
	if s.setd.query != "wrap" || len(s.setd.rows) >= all {
		t.Fatalf("query %q rows %d of %d", s.setd.query, len(s.setd.rows), all)
	}
	found := false
	for _, r := range s.setd.rows {
		if r.kind == setWrap {
			found = true
		} else if r.kind != setHeader && !strings.Contains(strings.ToLower(s.settingsLabel(r)), "wrap") {
			t.Errorf("row %q does not match", s.settingsLabel(r))
		}
	}
	if !found || s.setd.rows[s.setd.sel].kind != setWrap {
		t.Fatal("wrap row missing or not selected")
	}
	h.typeText("zzzz")
	if len(s.setd.rows) != 0 {
		t.Fatalf("rows for no match: %d", len(s.setd.rows))
	}
	h.press(key.NameDeleteBackward, 0)
	h.press(key.NameEscape, 0)
	if !s.setd.open || s.setd.query != "" || len(s.setd.rows) != all {
		t.Fatalf("Esc did not clear the search: open %v query %q rows %d", s.setd.open, s.setd.query, len(s.setd.rows))
	}
	h.press(key.NameEscape, 0)
	if s.setd.open {
		t.Fatal("second Esc did not close")
	}
}

func TestSettingsSpaceStaysAKeyWithoutText(t *testing.T) {
	h := openSettingsFocused(t)
	h.s.settingsType(" ")
	if h.s.setd.query != "" {
		t.Fatalf("query %q", h.s.setd.query)
	}
	h.s.settingsType("a b")
	if h.s.setd.query != "a b" {
		t.Fatalf("query %q", h.s.setd.query)
	}
}
