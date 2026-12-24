// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !ios

package app

import (
	"testing"

	"gioui.org/io/key"
)

// TestShortcutKeyCharsNames checks the key names the window gets for the
// shortcuts of the bookmarks and Restart on a Mac (Cmd+Alt+Shift with ], [
// and .), and that typing the Shift characters without Command or Ctrl keeps
// them: the text itself goes through the input method, not these names.
func TestShortcutKeyCharsNames(t *testing.T) {
	dbg := key.ModCommand | key.ModAlt | key.ModShift
	for _, c := range []struct {
		code  uint16
		chars string
		want  key.Name
	}{
		{0x1E, "}", "]"},
		{0x21, "{", "["},
		{0x2F, ">", "."},
	} {
		s := shortcutKeyChars(c.code, c.chars, dbg)
		var names []key.Name
		for _, r := range s {
			if n, ok := convertKey(r); ok {
				names = append(names, n)
			}
		}
		if len(names) != 1 || names[0] != c.want {
			t.Errorf("Cmd+Alt+Shift %q: names %v, want %q", c.chars, names, c.want)
		}
		for _, typing := range []key.Modifiers{key.ModShift, key.ModShift | key.ModAlt, 0} {
			if got := shortcutKeyChars(c.code, c.chars, typing); got != c.chars {
				t.Errorf("typing %q with %v: %q", c.chars, typing, got)
			}
		}
	}
}
