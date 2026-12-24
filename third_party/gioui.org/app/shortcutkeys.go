// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"unicode/utf8"

	"gioui.org/io/key"
)

// PageZero patch (see PAGEZERO.md): on macOS, keyDown and keyUp name a key
// by [NSEvent charactersIgnoringModifiers], which ignores every modifier
// except Shift. Cmd+Alt+Shift+] therefore arrived as "}", Cmd+Shift+[ as "{"
// and Cmd+Alt+Shift+. as ">", so no shortcut bound to "]", "[" or "." with
// Shift ever matched (letters were fine: convertKey upper-cases them).
// shortcutKeyChars names the punctuation keys of a shortcut by the hardware
// key instead (the keyCode, kVK_ANSI_* in Carbon's Events.h), as the
// unshifted character of the US layout. The Polish (Polish Pro) layout has
// the same characters on these keys, so both behave the same.
//
// The mapping is (keyCode, name, Shift character):
//
//	0x18 "=" "+"   0x1B "-" "_"   0x1E "]" "}"   0x21 "[" "{"
//	0x27 "'" "\""  0x29 ";" ":"   0x2A "\\" "|"  0x2B "," "<"
//	0x2C "/" "?"   0x2F "." ">"   0x32 "`" "~"
//
// It applies only while Command or Ctrl is held, so typed text never changes
// (text goes through interpretKeyEvents and insertText, which do not use
// these names at all). A key keeps the character AppKit gave when that is a
// printable ASCII character other than the two of the table: that is a
// different layout's own key there (the "+" of a German keyboard on 0x1E),
// and it keeps the name it had before this patch. An Option glyph, a control
// character or no character at all on one of these keys is named by the
// table.
//
// Dead keys and other layouts: a key with no ASCII character is named by the
// US table, so on a German layout key 0x18 (the dead acute) is "=" and
// Cmd+acute fires Cmd+= (Zoom In); on French AZERTY 0x21 (the dead circumflex)
// is "[" and fires Cmd+[. This is harmless and is kept on purpose: a dead key
// has no character to name it by, and Command shortcuts never type text.
// Linux does the opposite (xkb names the key by its own level 1 symbol, see
// app/internal/xkb/shortcut.go) and leaves a dead key's name alone.

// shortcutPunct holds the unshifted and Shift characters of each key code.
var shortcutPunct = map[uint16][2]rune{
	0x18: {'=', '+'},  // kVK_ANSI_Equal
	0x1B: {'-', '_'},  // kVK_ANSI_Minus
	0x1E: {']', '}'},  // kVK_ANSI_RightBracket
	0x21: {'[', '{'},  // kVK_ANSI_LeftBracket
	0x27: {'\'', '"'}, // kVK_ANSI_Quote
	0x29: {';', ':'},  // kVK_ANSI_Semicolon
	0x2A: {'\\', '|'}, // kVK_ANSI_Backslash
	0x2B: {',', '<'},  // kVK_ANSI_Comma
	0x2C: {'/', '?'},  // kVK_ANSI_Slash
	0x2F: {'.', '>'},  // kVK_ANSI_Period
	0x32: {'`', '~'},  // kVK_ANSI_Grave
}

// shortcutKeyChars returns the characters that name a key of a shortcut:
// the unshifted character of a punctuation key (see shortcutPunct) while
// Command or Ctrl is held, else chars as they are.
func shortcutKeyChars(keyCode uint16, chars string, mods key.Modifiers) string {
	if !mods.Contain(key.ModCommand) && !mods.Contain(key.ModCtrl) {
		return chars
	}
	p, ok := shortcutPunct[keyCode]
	if !ok {
		return chars
	}
	r, size := utf8.DecodeRuneInString(chars)
	if size != len(chars) && chars != "" {
		// More than one character: not a key this table names.
		return chars
	}
	if chars != "" && r >= 0x20 && r < 0x7f && r != p[0] && r != p[1] {
		// Another layout's own key at this position.
		return chars
	}
	return string(p[0])
}
