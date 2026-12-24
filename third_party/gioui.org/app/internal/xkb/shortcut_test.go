// SPDX-License-Identifier: Unlicense OR MIT

package xkb

import (
	"testing"

	"gioui.org/io/key"
)

func TestShortcutSym(t *testing.T) {
	const (
		ctrl  = key.ModCtrl
		alt   = key.ModAlt
		super = key.ModSuper
		shift = key.ModShift
	)
	tests := []struct {
		name      string
		cur, lvl0 rune
		mods      key.Modifiers
		want      rune
	}{
		{"ctrl shift ]", '}', ']', ctrl | shift, ']'},
		{"ctrl shift [", '{', '[', ctrl | shift, '['},
		{"ctrl shift backslash", '|', '\\', ctrl | shift, '\\'},
		{"alt shift 1", '!', '1', alt | shift, '1'},
		{"alt shift 0", ')', '0', alt | shift, '0'},
		{"alt shift comma", '<', ',', alt | shift, ','},
		{"alt shift semicolon", ':', ';', alt | shift, ';'},
		{"alt shift minus", '_', '-', alt | shift, '-'},
		{"super shift ]", '}', ']', super | shift, ']'},
		{"typing: no modifier", '}', ']', shift, '}'},
		{"typing: shift only", '!', '1', shift, '!'},
		{"unshifted unchanged", ']', ']', ctrl, ']'},
		{"letter stays", 'A', 'a', ctrl | shift, 'A'},
		{"level 0 letter stays", '!', 'a', ctrl | shift, '!'},
		{"dead key level 0 stays", '"', 0xfe51, ctrl | shift, '"'},
		{"non-ascii level 0 stays", '"', 0x6c4, ctrl | shift, '"'},
		{"non-ascii current stays", 0xfe51, '[', ctrl | alt, 0xfe51},
		{"no symbol on level 0", '}', 0, ctrl | shift, '}'},
		{"azerty digit stays", '1', '&', alt | shift, '1'},
		{"azerty digit ctrl stays", '5', '(', ctrl | shift, '5'},
		{"other layout own key", '}', '+', ctrl | shift, '+'},
	}
	for _, tc := range tests {
		got := shortcutSym(uint32(tc.cur), uint32(tc.lvl0), tc.mods)
		if got != uint32(tc.want) {
			t.Errorf("%s: shortcutSym(%q, %q, %v) = %q, want %q", tc.name, tc.cur, tc.lvl0, tc.mods, rune(got), tc.want)
		}
	}
}
