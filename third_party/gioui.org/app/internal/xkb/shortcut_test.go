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
		level     uint32
		mods      key.Modifiers
		want      rune
	}{
		{"ctrl shift ]", '}', ']', 1, ctrl | shift, ']'},
		{"ctrl shift [", '{', '[', 1, ctrl | shift, '['},
		{"ctrl shift backslash", '|', '\\', 1, ctrl | shift, '\\'},
		{"alt shift 1", '!', '1', 1, alt | shift, '1'},
		{"alt shift 0", ')', '0', 1, alt | shift, '0'},
		{"alt shift comma", '<', ',', 1, alt | shift, ','},
		{"alt shift semicolon", ':', ';', 1, alt | shift, ';'},
		{"alt shift minus", '_', '-', 1, alt | shift, '-'},
		{"super shift ]", '}', ']', 1, super | shift, ']'},
		{"typing: no modifier", '}', ']', 1, shift, '}'},
		{"typing: shift only", '!', '1', 1, shift, '!'},
		{"unshifted unchanged", ']', ']', 1, ctrl, ']'},
		{"letter stays", 'A', 'a', 1, ctrl | shift, 'A'},
		{"level 0 letter stays", '!', 'a', 1, ctrl | shift, '!'},
		{"dead key level 0 stays", '"', 0xfe51, 1, ctrl | shift, '"'},
		{"non-ascii level 0 stays", '"', 0x6c4, 1, ctrl | shift, '"'},
		{"non-ascii current stays", 0xfe51, '[', 1, ctrl | alt, 0xfe51},
		{"no symbol on level 0", '}', 0, 1, ctrl | shift, '}'},
		{"azerty digit stays", '1', '&', 1, alt | shift, '1'},
		{"azerty digit ctrl stays", '5', '(', 1, ctrl | shift, '5'},
		{"other layout own key", '}', '+', 1, ctrl | shift, '+'},
		{"azerty altgr backslash", '\\', '_', 2, ctrl, '\\'},
		{"nordic altgr backslash", '\\', '+', 2, ctrl, '\\'},
		{"german altgr bracket", ']', '9', 2, ctrl, ']'},
		{"german altgr bracket open", '[', '(', 2, ctrl, '['},
		{"altgr shift level 3", '|', '1', 3, ctrl, '|'},
	}
	for _, tc := range tests {
		got := shortcutSym(uint32(tc.cur), uint32(tc.lvl0), tc.level, tc.mods)
		if got != uint32(tc.want) {
			t.Errorf("%s: shortcutSym(%q, %q, %v) = %q, want %q", tc.name, tc.cur, tc.lvl0, tc.mods, rune(got), tc.want)
		}
	}
}
