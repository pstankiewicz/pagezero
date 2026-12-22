package ui

import (
	"testing"

	"gioui.org/io/key"
)

// With a search typed, Space is text only: the key press and its edit event
// add a space to the query and no setting changes (audit 27 B27-P1).
func TestSettingsSearchSpaceIsText(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	s.setd.set = s.userSettings()
	inlay := s.inlay
	h.typeText("inlay")
	if s.setd.sel >= len(s.setd.rows) || s.setd.rows[s.setd.sel].kind != setInlay {
		t.Fatalf("selected row is not Inlay hints: %+v", s.setd.rows)
	}
	h.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	h.router.Queue(key.EditEvent{Text: " "})
	h.frame()
	h.frame()
	h.typeText("hints")
	if s.setd.query != "inlay hints" {
		t.Errorf("query %q", s.setd.query)
	}
	if s.inlay != inlay {
		t.Errorf("Space in the search flipped inlay hints: %v -> %v", inlay, s.inlay)
	}
}

// With a search typed, Left and Right never change the selected setting
// (audit 58 U58-B2); with no search they still do.
func TestSettingsSearchArrowsDoNotChangeTheSetting(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	s.setd.set = s.userSettings()
	h.typeText("inlay")
	inlay := s.inlay
	s.setd.armed = true
	for _, k := range []key.Name{key.NameRightArrow, key.NameLeftArrow, key.NameRightArrow} {
		h.router.Queue(key.Event{Name: k, State: key.Press})
		h.frame()
		h.frame()
	}
	if s.inlay != inlay || s.setd.query != "inlay" {
		t.Fatalf("arrows with a search typed: inlay %v -> %v, query %q", inlay, s.inlay, s.setd.query)
	}
}
