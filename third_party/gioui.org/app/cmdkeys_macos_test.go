// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !ios

package app

import (
	"testing"

	"gioui.org/io/key"
)

// TestCmdAltPunctuationNames covers the PageZero patch for Command keys on
// macOS (pagezero-macos-cmdkeys.patch). keyDown passes
// charactersIgnoringModifiers, which drops Option (and Command), so
// Cmd+Alt+- arrives as "-", not as the en dash Option+- types. Both paths
// that deliver a Command key, the key-down loop (cmdUnhandled) and
// doCommandBySelector, name the key with convertKey; neither treats these
// characters as command keys (convertCommandKey), so the name only depends
// on the character. Each name must be the one the keymap binds.
func TestCmdAltPunctuationNames(t *testing.T) {
	for _, c := range []rune{'-', '.', ',', ';', '[', ']', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9'} {
		if _, isCmd := convertCommandKey(c); isCmd {
			t.Errorf("%q is a command key: doCommandBySelector would take it differently", c)
		}
		n, ok := convertKey(c)
		if !ok || n != key.Name(string(c)) {
			t.Errorf("%q: name %q, %v", c, n, ok)
		}
	}
}
