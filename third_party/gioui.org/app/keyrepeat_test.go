// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"testing"

	"gioui.org/io/key"
)

// TestRepeatTypesDirectly covers the PageZero patch for held keys on macOS:
// the repeats of a held letter are typed without the input method, every
// other key down still goes through it.
func TestRepeatTypesDirectly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		repeat bool
		marked bool
		text   bool
		mods   key.Modifiers
		chars  string
		want   bool
	}{
		{"held j, Vim normal mode", true, false, false, 0, "j", true},
		{"held j, text", true, false, true, 0, "j", true},
		{"held l, Vim normal mode", true, false, false, 0, "l", true},
		{"held e, Vim normal mode", true, false, false, 0, "e", true},
		{"held e, text: accent popup", true, false, true, 0, "e", false},
		{"held L, text: accent popup", true, false, true, key.ModShift, "L", false},
		{"held K with Shift", true, false, true, key.ModShift, "K", true},
		{"held digit", true, false, true, 0, "5", true},
		{"held space", true, false, true, 0, " ", true},
		{"held Option letter (Polish ą)", true, false, true, key.ModAlt, "ą", true},
		{"first press", false, false, false, 0, "j", false},
		{"repeat with marked text", true, true, false, 0, "j", false},
		{"Command repeat", true, false, false, key.ModCommand, "z", false},
		{"Ctrl repeat", true, false, false, key.ModCtrl, "\x04", false},
		{"Ctrl with a letter", true, false, false, key.ModCtrl, "d", false},
		{"dead key", true, false, true, key.ModAlt, "", false},
		{"Delete", true, false, true, 0, "\x7f", false},
		{"Return", true, false, true, 0, "\r", false},
		{"Tab", true, false, true, 0, "\t", false},
		{"Escape", true, false, false, 0, "\x1b", false},
		{"left arrow", true, false, false, 0, "", false},
		{"F5", true, false, false, 0, "", false},
		{"forward delete", true, false, false, 0, "", false},
		{"invalid UTF-8", true, false, false, 0, "\xff", false},
		{"too long", true, false, false, 0, "abcdefghij", false},
	} {
		if got := repeatTypesDirectly(tc.repeat, tc.marked, tc.text, tc.mods, tc.chars); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
