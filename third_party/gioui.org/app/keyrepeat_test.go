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
		mods   key.Modifiers
		chars  string
		want   bool
	}{
		{"held j", true, false, 0, "j", true},
		{"held l (no accent popup)", true, false, 0, "l", true},
		{"held e (no accent popup)", true, false, 0, "e", true},
		{"held K with Shift", true, false, key.ModShift, "K", true},
		{"held digit", true, false, 0, "5", true},
		{"held space", true, false, 0, " ", true},
		{"held Option letter (Polish ą)", true, false, key.ModAlt, "ą", true},
		{"first press", false, false, 0, "j", false},
		{"first press of an Option letter", false, false, key.ModAlt, "ą", false},
		{"repeat with marked text", true, true, 0, "j", false},
		{"Command repeat", true, false, key.ModCommand, "z", false},
		{"Ctrl repeat", true, false, key.ModCtrl, "\x04", false},
		{"Ctrl with a letter", true, false, key.ModCtrl, "d", false},
		{"dead key", true, false, key.ModAlt, "", false},
		{"Delete", true, false, 0, "\x7f", false},
		{"Return", true, false, 0, "\r", false},
		{"Tab", true, false, 0, "\t", false},
		{"Escape", true, false, 0, "\x1b", false},
		{"left arrow", true, false, 0, "", false},
		{"F5", true, false, 0, "", false},
		{"forward delete", true, false, 0, "", false},
		{"invalid UTF-8", true, false, 0, "\xff", false},
		{"too long", true, false, 0, "abcdefghij", false},
	} {
		if got := repeatTypesDirectly(tc.repeat, tc.marked, tc.mods, tc.chars); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
