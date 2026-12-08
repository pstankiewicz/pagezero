// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"unicode"
	"unicode/utf8"

	"gioui.org/io/key"
)

// PageZero patch (see PAGEZERO.md): on macOS, the press-and-hold input method
// (ApplePressAndHoldEnabled, on by default) swallows the auto-repeated key
// downs of a held letter inside interpretKeyEvents: no insertText follows, so
// a held "j" typed one character, and in a Vim mode moved the cursor once.
// repeatTypesDirectly decides when a key down bypasses the input method and
// its characters are typed as they are. Held letters thus always repeat; the
// accent popup of press-and-hold is not shown.

// maxRepeatText caps the characters of one repeated key down.
const maxRepeatText = 8

// repeatTypesDirectly reports whether a key down types its characters
// directly instead of going through the input method: only an auto-repeat,
// with no marked text (a composition, a dead key), without Command or Ctrl,
// whose characters are all printable. The first press of a key always goes
// through the input method, and so does every key that does not type text
// (arrows, Delete, Return, Tab and the function keys, which macOS reports as
// control characters or in the private use area).
func repeatTypesDirectly(repeat, marked bool, mods key.Modifiers, chars string) bool {
	if !repeat || marked || chars == "" || len(chars) > maxRepeatText {
		return false
	}
	if mods.Contain(key.ModCommand) || mods.Contain(key.ModCtrl) {
		return false
	}
	for _, r := range chars {
		if r == utf8.RuneError || !unicode.IsPrint(r) || unicode.Is(unicode.Co, r) {
			return false
		}
	}
	return true
}
