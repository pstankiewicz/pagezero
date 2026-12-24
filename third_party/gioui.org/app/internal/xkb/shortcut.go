// SPDX-License-Identifier: Unlicense OR MIT

package xkb

import "gioui.org/io/key"

// PageZero patch (see PAGEZERO.md): xkb_state_key_get_one_sym returns the
// symbol of the level the held Shift key selects, so Ctrl+Shift+] arrived as
// "}", Alt+Shift+1 as "!" and Alt+Shift+, as "<", and no shortcut bound to
// the unshifted name matched (letters were fine: convertKeysym upper-cases
// them). shortcutSym names such a key of a shortcut by the symbol of the
// key's level 1 (the unshifted one) in the active layout instead. It does so
// only for a key on the Shift level, never for an AltGr symbol.
//
// It applies only while Ctrl, Alt or Super is held, so typed text never
// changes (the text path uses the state's own string, not this name). The
// level 1 symbol is the layout's own, so a layout that has another printable
// ASCII character on that key keeps its own name. A level 1 symbol that is
// not printable ASCII (a dead key, a letter, a non-Latin character) and a
// current symbol that is not printable ASCII leave the name as it is. On a
// layout whose digits sit on the Shift level (French AZERTY) a digit stays a
// digit: Alt+Shift+1 is "1" there, not "&".

// shortcutSym returns the keysym that names a key of a shortcut: level0 (the
// unshifted symbol of the key) when it replaces cur, else cur.
//
// level is the xkb level (0 based) the key is on now. Only the Shift level (1)
// is renamed: a symbol of a higher level (AltGr, level 2 and up) is a key of
// its own, such as \ on AltGr+8 of a French layout, and keeps its name.
func shortcutSym(cur, level0 uint32, level uint32, mods key.Modifiers) uint32 {
	if mods&(key.ModCtrl|key.ModAlt|key.ModSuper) == 0 || level != 1 {
		return cur
	}
	if cur == level0 || !shortcutPunct(cur) || !shortcutPunct(level0) {
		return cur
	}
	if isDigit(cur) && !isDigit(level0) {
		return cur
	}
	return level0
}

// shortcutPunct reports whether s is a printable ASCII digit or punctuation
// character (not a letter, not a space).
func shortcutPunct(s uint32) bool {
	if s <= ' ' || s > '~' {
		return false
	}
	return !('a' <= s && s <= 'z' || 'A' <= s && s <= 'Z')
}

func isDigit(s uint32) bool { return '0' <= s && s <= '9' }
