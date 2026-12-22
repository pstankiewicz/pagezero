package ui

import (
	"testing"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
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
	h.typeInSearch(" ")
	h.typeInSearch("hints")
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

// typeInSearch types into the Settings search field the way a platform does:
// the edit replaces the selection, here the caret at the end.
func (h *harness) typeInSearch(text string) {
	h.t.Helper()
	n := utf8.RuneCountInString(h.s.setd.search.Text())
	h.router.Queue(key.EditEvent{Range: key.Range{Start: n, End: n}, Text: text})
	h.frame()
	h.frame()
}

// U58-B2: the search is a text field. Left and Right move its caret and no
// setting changes; Home, End and select-all edit the text; Down hands the
// keyboard to the list, where Right changes the selected setting again.
func TestSettingsSearchIsATextField(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	s.setd.set = s.userSettings()
	h.typeText("inlay")
	if !h.router.Source().Focused(&s.setd.search) {
		t.Fatal("typing did not give the keyboard to the search field")
	}
	inlay := s.inlay
	s.setd.armed = true
	caret := func() int { a, _ := s.setd.search.Selection(); return a }
	if caret() != 5 {
		t.Fatalf("caret %d, want 5", caret())
	}
	h.press(key.NameLeftArrow, 0)
	h.press(key.NameLeftArrow, 0)
	if caret() != 3 {
		t.Fatalf("after two Left the caret is at %d, want 3", caret())
	}
	h.press(key.NameRightArrow, 0)
	if caret() != 4 {
		t.Fatalf("after Right the caret is at %d, want 4", caret())
	}
	h.press(key.NameHome, 0)
	if caret() != 0 {
		t.Fatalf("Home: caret %d", caret())
	}
	h.press(key.NameEnd, 0)
	if caret() != 5 {
		t.Fatalf("End: caret %d", caret())
	}
	if s.inlay != inlay {
		t.Fatal("a caret key changed the setting")
	}
	h.press("A", key.ModShortcut)
	h.press(key.NameDeleteBackward, 0)
	if s.setd.query != "" || s.setd.search.Text() != "" {
		t.Fatalf("select all and Backspace left %q", s.setd.search.Text())
	}
	// Typing again and Down: the list has the keyboard.
	h.typeInSearch("inlay")
	h.press(key.NameDownArrow, 0)
	if !h.router.Source().Focused(&s.setd.keyTag) || h.router.Source().Focused(&s.setd.search) {
		t.Fatal("Down did not move the keyboard to the list")
	}
	h.press(key.NameRightArrow, 0)
	if s.inlay == inlay {
		t.Fatal("Right on the list did not change the selected setting")
	}
	if s.setd.query != "inlay" {
		t.Fatalf("query %q", s.setd.query)
	}
}

// The search field owns the caret keys while it has the keyboard, so the
// window's filters leave them out.
func TestSettingsSearchOwnsItsKeys(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	h.typeText("a")
	o := s.focusedKeyOwner(layout.Context{Source: h.router.Source()})
	if o == nil || !o.ownsKey(key.NameLeftArrow, 0) || !o.ownsKey("V", key.ModShortcut) || o.ownsKey(key.NameF5, 0) {
		t.Fatalf("owner %+v", o)
	}
}
