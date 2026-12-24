// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"testing"

	"gioui.org/io/key"
)

// allMods returns every combination of Shift, Ctrl, Alt and Command.
func allMods() []key.Modifiers {
	base := []key.Modifiers{key.ModShift, key.ModCtrl, key.ModAlt, key.ModCommand}
	out := make([]key.Modifiers, 0, 16)
	for i := 0; i < 16; i++ {
		var m key.Modifiers
		for b, mod := range base {
			if i&(1<<b) != 0 {
				m |= mod
			}
		}
		out = append(out, m)
	}
	return out
}

// TestShortcutKeyCharsTable checks every key code of the table with every
// modifier combination and the characters AppKit can give for it: the
// unshifted and the Shift character, an Option glyph, a control character
// and none.
func TestShortcutKeyCharsTable(t *testing.T) {
	want := map[uint16]string{
		0x1E: "]", 0x21: "[", 0x2F: ".", 0x2B: ",", 0x1B: "-", 0x18: "=",
		0x2C: "/", 0x29: ";", 0x27: "'", 0x2A: "\\", 0x32: "`",
	}
	if len(want) != len(shortcutPunct) {
		t.Fatalf("table has %d keys, test %d", len(shortcutPunct), len(want))
	}
	for code, name := range want {
		p := shortcutPunct[code]
		for _, chars := range []string{string(p[0]), string(p[1]), "\u2018", "\u201d", "\x1d", ""} {
			for _, mods := range allMods() {
				got := shortcutKeyChars(code, chars, mods)
				exp := chars
				if mods.Contain(key.ModCommand) || mods.Contain(key.ModCtrl) {
					exp = name
				}
				if got != exp {
					t.Errorf("code %#x chars %q mods %v: %q, want %q", code, chars, mods, got, exp)
				}
			}
		}
	}
}

// TestShortcutKeyCharsLeavesOthers checks the keys the table does not name:
// letters and digits, other key codes, another layout's own character and
// a key with more than one character.
func TestShortcutKeyCharsLeavesOthers(t *testing.T) {
	cases := []struct {
		code  uint16
		chars string
	}{
		{0x04, "H"},  // kVK_ANSI_H with Shift
		{0x04, "h"},  // kVK_ANSI_H
		{0x1D, "0"},  // kVK_ANSI_0
		{0x1E, "+"},  // a German layout's "+" on the right bracket key
		{0x2F, ":"},  // a German layout's Shift+. on the period key
		{0x21, "ab"}, // more than one character
	}
	for _, c := range cases {
		for _, mods := range allMods() {
			if got := shortcutKeyChars(c.code, c.chars, mods); got != c.chars {
				t.Errorf("code %#x chars %q mods %v: %q", c.code, c.chars, mods, got)
			}
		}
	}
}
