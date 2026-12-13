package ui

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// The settings dialog works from the keyboard: Down selects, Enter and Space
// act on the row, Left and Right step through the values.
func TestSettingsDialogKeyboard(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.runCommand(ide.CmdSettingsOpen)
	h.waitFor("the dialog's focus", func() bool {
		h.frame()
		return !s.setd.focus
	})
	if !s.setd.open {
		t.Fatal("not open")
	}
	vid := -1
	for i, r := range s.setd.rows {
		if r.kind == setVideo {
			vid = i
		}
	}
	for i := 0; i < 20 && s.setd.sel < vid; i++ {
		h.press(key.NameDownArrow, 0)
	}
	if s.setd.sel != vid {
		t.Fatalf("selected %d, want %d", s.setd.sel, vid)
	}
	was := s.userSettings().Emulator.NTSC()
	h.press(key.NameReturn, 0)
	if s.userSettings().Emulator.NTSC() == was {
		t.Error("Enter did not change the video standard")
	}
	h.press(key.NameSpace, 0)
	if s.userSettings().Emulator.NTSC() != was {
		t.Error("Space did not change it back")
	}
	h.press(key.NameRightArrow, 0)
	if s.userSettings().Emulator.NTSC() == was {
		t.Error("Right did not change it")
	}
	// Theme: Right then Left returns to the same theme.
	for i := 0; i < 20 && s.setd.sel > 0; i++ {
		h.press(key.NameUpArrow, 0)
	}
	for i, r := range s.setd.rows {
		if r.kind == setTheme {
			s.settingsSelect(i)
		}
	}
	before := s.settingsValue(s.setd.rows[s.setd.sel])
	h.press(key.NameRightArrow, 0)
	if s.settingsValue(s.setd.rows[s.setd.sel]) == before {
		t.Error("Right did not change the theme")
	}
	h.press(key.NameLeftArrow, 0)
	if got := s.settingsValue(s.setd.rows[s.setd.sel]); got != before {
		t.Errorf("Left gave %q, want %q", got, before)
	}
	h.press(key.NameEscape, 0)
	if s.setd.open {
		t.Error("Escape did not close")
	}
}

// A click on a row selects it; a second click acts on it.
func TestSettingsClickSelectsFirst(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.frame()
	h.frame()
	s.settingsSelect(0)
	langBefore := s.isPolish()
	s.settingsSelect(3)
	if s.isPolish() != langBefore || s.setd.sel != 3 {
		t.Error("selecting changed a value")
	}
}

// The Wrap long lines row steps text, on, off and writes [editor] word_wrap
// at once; a new tab follows it.
func TestSettingsWordWrapRow(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.runCommand(ide.CmdSettingsOpen)
	h.waitFor("the dialog's focus", func() bool {
		h.frame()
		return !s.setd.focus
	})
	row := -1
	for i, r := range s.setd.rows {
		if r.kind == setWrap {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("no Wrap long lines row")
	}
	s.settingsSelect(row)
	if got := s.settingsValue(s.setd.rows[row]); got != "plain text and Markdown only" {
		t.Fatalf("start value %q", got)
	}
	h.press(key.NameReturn, 0)
	if got := s.userSettings().Editor.WordWrap; got != "on" || !s.wrapDefault("asm") {
		t.Fatalf("after one step: %q, asm wraps %v", got, s.wrapDefault("asm"))
	}
	h.press(key.NameRightArrow, 0)
	if got := s.userSettings().Editor.WordWrap; got != "off" || s.wrapDefault("text") {
		t.Fatalf("after two steps: %q, text wraps %v", got, s.wrapDefault("text"))
	}
	h.press(key.NameSpace, 0)
	if got := s.userSettings().Editor.WordWrap; got != "text" || !s.wrapDefault("text") || s.wrapDefault("asm") {
		t.Fatalf("after three steps: %q", got)
	}
	h.press(key.NameLeftArrow, 0)
	if got := s.userSettings().Editor.WordWrap; got != "off" {
		t.Fatalf("Left from text: %q", got)
	}
}
