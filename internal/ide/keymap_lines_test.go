package ide

import (
	"testing"

	"gioui.org/io/key"
)

// Move Line Up and Down, Duplicate Line Down and Up have the same keys in
// both presets: Option+arrows on a Mac, Ctrl+Shift+arrows (move) and
// Ctrl+Shift+D and K (duplicate) elsewhere. No other binding of a preset
// shares a chord with them, and the editor's own keys (Ctrl+D, Alt+arrows,
// Alt+Shift+arrows) stay free of them.
func TestLineKeys(t *testing.T) {
	type want struct {
		name  key.Name
		mods  key.Modifiers
		local bool
	}
	for _, pc := range presetCases() {
		var w map[Command]want
		if pc.mac {
			w = map[Command]want{
				CmdEditMoveLineUp:        {key.NameUpArrow, alt, true},
				CmdEditMoveLineDown:      {key.NameDownArrow, alt, true},
				CmdEditDuplicateLineUp:   {key.NameUpArrow, alt | shift, true},
				CmdEditDuplicateLineDown: {key.NameDownArrow, alt | shift, true},
			}
		} else {
			w = map[Command]want{
				CmdEditMoveLineUp:        {key.NameUpArrow, ctrl | shift, true},
				CmdEditMoveLineDown:      {key.NameDownArrow, ctrl | shift, true},
				CmdEditDuplicateLineUp:   {"K", ctrl | shift, false},
				CmdEditDuplicateLineDown: {"D", ctrl | shift, false},
			}
		}
		seen := map[chord]Command{}
		count := map[Command]int{}
		for _, b := range pc.binds {
			c := chord{b.Name, b.Modifiers}
			if prev, dup := seen[c]; dup && prev != b.Command {
				t.Errorf("%s: %s is bound to %s and %s", pc.name, FormatKey(b.Name, b.Modifiers, pc.mac), prev, b.Command)
			}
			seen[c] = b.Command
			if x, ok := w[b.Command]; ok {
				count[b.Command]++
				if b.Name != x.name || b.Modifiers != x.mods || b.Local != x.local {
					t.Errorf("%s: %s is %+v, want %+v", pc.name, b.Command, b, x)
				}
			}
		}
		for c := range w {
			if count[c] != 1 {
				t.Errorf("%s: %s has %d bindings, want 1", pc.name, c, count[c])
			}
		}
		// The keys the editor keeps.
		for _, free := range []chord{
			{"D", ctrl}, {"D", cmd}, {key.NameUpArrow, ctrl | alt}, {key.NameUpArrow, cmd | alt},
		} {
			if c, ok := seen[free]; ok && (c == CmdEditMoveLineUp || c == CmdEditMoveLineDown || c == CmdEditDuplicateLineUp || c == CmdEditDuplicateLineDown) {
				t.Errorf("%s: %v is %s", pc.name, free, c)
			}
		}
		if pc.mac {
			for c, x := range w {
				if x.mods&ctrl != 0 {
					t.Errorf("mac %s uses Control", c)
				}
			}
		}
	}
}

// The menus show the keys.
func TestLineKeyShortcuts(t *testing.T) {
	win, _ := PresetFor(PresetVSCode, false)
	mac, _ := PresetFor(PresetJetBrains, true)
	for _, tc := range []struct {
		km   *Keymap
		c    Command
		want string
	}{
		{win, CmdEditMoveLineUp, "Ctrl+Shift+Up"},
		{win, CmdEditMoveLineDown, "Ctrl+Shift+Down"},
		{win, CmdEditDuplicateLineDown, "Ctrl+Shift+D"},
		{win, CmdEditDuplicateLineUp, "Ctrl+Shift+K"},
		{mac, CmdEditMoveLineUp, "⌥↑"},
		{mac, CmdEditDuplicateLineDown, "⌥⇧↓"},
	} {
		if got := tc.km.Shortcut(tc.c); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.c, got, tc.want)
		}
	}
	// In the Vim mode Ctrl+Shift+D keeps duplicating; Add Next Occurrence gets Alt+D.
	if got := win.ShortcutVim(CmdEditAddNextOccurrence, nil); got != "Alt+D" {
		t.Errorf("Add Next Occurrence in Vim mode: %q", got)
	}
}
