package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	h.settleSettings()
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
	h.settleSettings()
	was := s.userSettings().Emulator.NTSC()
	h.press(key.NameReturn, 0)
	h.settleSettings()
	if s.userSettings().Emulator.NTSC() == was {
		t.Error("Enter did not change the video standard")
	}
	h.press(key.NameSpace, 0)
	h.settleSettings()
	if s.userSettings().Emulator.NTSC() != was {
		t.Error("Space did not change it back")
	}
	h.press(key.NameRightArrow, 0)
	h.settleSettings()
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

// A click on a row only selects it, also when the row is already selected; a
// double click acts on it.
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
	h.settleSettings()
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
	h.settleSettings()
	if got := s.userSettings().Editor.WordWrap; got != "on" || !s.wrapDefault("asm") {
		t.Fatalf("after one step: %q, asm wraps %v", got, s.wrapDefault("asm"))
	}
	h.press(key.NameRightArrow, 0)
	h.settleSettings()
	if got := s.userSettings().Editor.WordWrap; got != "off" || s.wrapDefault("text") {
		t.Fatalf("after two steps: %q, text wraps %v", got, s.wrapDefault("text"))
	}
	h.press(key.NameSpace, 0)
	h.settleSettings()
	if got := s.userSettings().Editor.WordWrap; got != "text" || !s.wrapDefault("text") || s.wrapDefault("asm") {
		t.Fatalf("after three steps: %q", got)
	}
	h.press(key.NameLeftArrow, 0)
	h.settleSettings()
	if got := s.userSettings().Editor.WordWrap; got != "off" {
		t.Fatalf("Left from text: %q", got)
	}
}

// settingsRowOf returns the index of the row of a kind.
func settingsRowOf(t *testing.T, s *state, kind int) int {
	t.Helper()
	for i, r := range s.setd.rows {
		if r.kind == kind {
			return i
		}
	}
	t.Fatalf("no row of kind %d", kind)
	return -1
}

// The rows come in categories; the selection skips the titles, going down
// and up, and Up from the first row stays on it.
func TestSettingsCategoriesSkippedBySelection(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	st := &s.setd
	heads := 0
	for _, r := range st.rows {
		if r.kind == setHeader {
			heads++
		}
	}
	if heads < 4 || st.rows[0].kind != setHeader {
		t.Fatalf("%d category titles, first row kind %d", heads, st.rows[0].kind)
	}
	if st.rows[st.sel].kind == setHeader {
		t.Fatal("starts on a title")
	}
	for i := 0; i < len(st.rows)+2; i++ {
		s.settingsSelect(st.sel + 1)
		if st.rows[st.sel].kind == setHeader {
			t.Fatalf("down landed on title %d", st.sel)
		}
	}
	if st.sel != len(st.rows)-1 {
		t.Errorf("down ended at %d of %d", st.sel, len(st.rows))
	}
	for i := 0; i < len(st.rows)+2; i++ {
		s.settingsSelect(st.sel - 1)
		if st.rows[st.sel].kind == setHeader {
			t.Fatalf("up landed on title %d", st.sel)
		}
	}
	if st.sel != 1 {
		t.Errorf("up ended at %d", st.sel)
	}
	// Every title and row has a label and the values are not raw IDs.
	for _, r := range st.rows {
		if s.settingsLabel(r) == "" || strings.HasPrefix(s.settingsLabel(r), "settings_") || strings.HasPrefix(s.settingsValue(r), "settings_") {
			t.Errorf("row kind %d: %q %q", r.kind, s.settingsLabel(r), s.settingsValue(r))
		}
	}
}

// The editor and emulator rows flip the setting and the live state.
func TestSettingsEditorAndEmulatorRows(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	s.setd.set = s.userSettings()
	inlay, minimap := s.inlay, s.minimap
	s.settingsToggle(settingsRowOf(t, s, setInlay))
	s.settingsToggle(settingsRowOf(t, s, setMinimap))
	s.settingsToggle(settingsRowOf(t, s, setVim))
	s.settingsToggle(settingsRowOf(t, s, setReuse))
	s.settingsToggle(settingsRowOf(t, s, setConfirmExit))
	h.settleSettings()
	set := s.userSettings()
	if s.inlay == inlay || set.Editor.InlayHints != s.inlay {
		t.Errorf("inlay %v, file %v", s.inlay, set.Editor.InlayHints)
	}
	if s.minimap == minimap || set.Editor.Minimap != s.minimap {
		t.Errorf("minimap %v, file %v", s.minimap, set.Editor.Minimap)
	}
	if !s.vim.on || !set.Editor.Vim {
		t.Errorf("vim %v, file %v", s.vim.on, set.Editor.Vim)
	}
	if set.Emulator.Reuse || !set.Emulator.ConfirmOnExit {
		t.Errorf("emulator %+v", set.Emulator)
	}
	if got := s.settingsValue(s.setd.rows[settingsRowOf(t, s, setVim)]); got != "on" {
		t.Errorf("Vim row shows %q", got)
	}
}

// "Open settings.toml" closes the dialog and shows the file in a tab.
func TestSettingsOpenFileRow(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	s.settingsSelect(settingsRowOf(t, s, setOpenFile))
	s.settingsActivate()
	// The file is checked on a goroutine (R65E-R4); the dialog closes then.
	h.waitFor("the dialog to close", func() bool { return !s.setd.open })
	want := filepath.Clean(s.cfg.SettingsPath())
	found := false
	for _, od := range s.docs {
		found = found || filepath.Clean(od.doc.Path) == want
	}
	if !found {
		t.Errorf("settings file %s is not open", want)
	}
}

// At 640 px of height the dialog still scrolls to the selected row.
func TestSettingsScrollsAtSmallHeight(t *testing.T) {
	h := newHarness(t, "", nil)
	h.size = image.Pt(900, 640)
	s := h.s
	s.openSettings()
	h.frame()
	h.frame()
	s.settingsSelect(len(s.setd.rows) - 1)
	h.frame()
	h.frame()
	st := &s.setd
	if st.top == 0 || st.sel < st.top || st.sel >= st.top+st.settingsRoom() {
		t.Errorf("top %d sel %d room %d", st.top, st.sel, st.settingsRoom())
	}
}

func TestSettingsClickOnlySelectsDoubleClickActs(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.frame()
	h.frame()
	row := settingsRowOf(t, s, setTheme)
	before := s.settingsValue(s.setd.rows[row])
	t0 := time.Now()
	s.settingsClick(row, t0)
	// A slow second click selects again and changes nothing.
	s.settingsClick(row, t0.Add(2*time.Second))
	if s.setd.sel != row || s.settingsValue(s.setd.rows[row]) != before {
		t.Fatal("single clicks changed the value")
	}
	s.settingsClick(row, t0.Add(2*time.Second+100*time.Millisecond))
	if s.settingsValue(s.setd.rows[row]) == before {
		t.Error("double click did not act")
	}
}
