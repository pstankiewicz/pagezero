package ui

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// vimWinKeys plays Windows and Linux on any host, with the VS Code keymap,
// and records the commands that run.
func vimWinKeys(t *testing.T, vimToml string) (*harness, *[]ide.Command) {
	t.Helper()
	oldOS, oldMod := vimShiftOS, vimShortcutMod
	vimShiftOS, vimShortcutMod = true, key.ModCtrl
	t.Cleanup(func() { vimShiftOS, vimShortcutMod = oldOS, oldMod })
	h, _, _ := vimWindow(t, vimToml)
	s := h.s
	km, _ := ide.PresetFor(ide.PresetVSCode, false)
	s.keymap, s.filters = km, km.Filters()
	ran := new([]ide.Command)
	s.disp = ide.Dispatcher{}
	for _, c := range ide.AllCommands {
		s.disp.On(c, func() { *ran = append(*ran, c) })
	}
	s.setVim(true, false)
	h.frame()
	h.frame()
	if s.ed.Vim() == nil {
		t.Fatal("the Vim mode did not start")
	}
	return h, ran
}

// The shadowed commands have Alt+letter in the Vim mode, and Vim keeps its
// Ctrl keys.
func TestVimAltRunsShadowedCommands(t *testing.T) {
	h, ran := vimWinKeys(t, "")
	for n, want := range map[key.Name]ide.Command{
		"F": ide.CmdEditFind, "B": ide.CmdViewExplorer, "P": ide.CmdGoQuickOpen, "G": ide.CmdGoLine,
	} {
		*ran = (*ran)[:0]
		h.press(n, key.ModAlt)
		if len(*ran) != 1 || (*ran)[0] != want {
			t.Errorf("Alt+%s ran %v, want %s", n, *ran, want)
		}
	}
	// Alt+Z is Word Wrap in the Vim mode too; Undo is on Alt+Shift+Z.
	for _, tc := range []struct {
		mods key.Modifiers
		want ide.Command
	}{{key.ModAlt, ide.CmdViewWordWrap}, {key.ModAlt | key.ModShift, ide.CmdEditUndo}} {
		*ran = (*ran)[:0]
		h.press("Z", tc.mods)
		if len(*ran) != 1 || (*ran)[0] != tc.want {
			t.Errorf("Z %v ran %v, want %s", tc.mods, *ran, tc.want)
		}
	}
	// Without ide_keys Ctrl+P is Vim's: no command runs.
	*ran = (*ran)[:0]
	h.press("P", key.ModCtrl)
	if len(*ran) != 0 {
		t.Errorf("Ctrl+P ran %v", *ran)
	}
	// Alt+letter that is no shadowed pair does nothing (Alt+E).
	h.press("E", key.ModAlt)
	if len(*ran) != 0 {
		t.Errorf("Alt+E ran %v", *ran)
	}
}

// vim.toml ide_keys: Ctrl+P and Ctrl+F go to the IDE; the other Ctrl keys
// stay Vim's, in every mode.
func TestVimIDEKeysRoute(t *testing.T) {
	h, ran := vimWinKeys(t, "ide_keys = [\"Ctrl+P\", \"ctrl+f\", \"nonsense\"]\n")
	s := h.s
	for _, tc := range []struct {
		name key.Name
		want ide.Command
	}{{"P", ide.CmdGoQuickOpen}, {"F", ide.CmdEditFind}} {
		*ran = (*ran)[:0]
		h.press(tc.name, key.ModCtrl)
		if len(*ran) != 1 || (*ran)[0] != tc.want {
			t.Errorf("Ctrl+%s ran %v, want %s", tc.name, *ran, tc.want)
		}
	}
	// The menus show the key that works.
	if got := s.shortcut(ide.CmdGoQuickOpen); got != "Ctrl+P" {
		t.Errorf("quick open shows %q", got)
	}
	if got := s.shortcut(ide.CmdEditFindInFiles); got != "Ctrl+Shift+F" {
		t.Errorf("find in files shows %q", got)
	}
	if got := s.shortcut(ide.CmdGoLine); got != "Alt+G" {
		t.Errorf("go to line shows %q", got)
	}
	// Insert mode: the same.
	h.press("I", 0)
	*ran = (*ran)[:0]
	h.press("P", key.ModCtrl)
	if len(*ran) != 1 || (*ran)[0] != ide.CmdGoQuickOpen {
		t.Errorf("Ctrl+P in insert ran %v", *ran)
	}
	h.press(key.NameEscape, 0)
	// A key not listed is Vim's: Ctrl-A adds to the number, no command, and
	// Ctrl+Shift+F is still Find in Files.
	*ran = (*ran)[:0]
	h.press("A", key.ModCtrl)
	if len(*ran) != 0 {
		t.Errorf("Ctrl+A ran %v", *ran)
	}
	h.press("F", key.ModCtrl|key.ModShift)
	if len(*ran) != 1 || (*ran)[0] != ide.CmdEditFindInFiles {
		t.Errorf("Ctrl+Shift+F ran %v", *ran)
	}
}
