package i18n

import (
	"strconv"
	"strings"
	"testing"
)

// literalKeyOK lists the messages that may spell a key out. Every other
// message names the key of a command as {key:<command id>} (or a template
// parameter), because the key differs between the keymaps and platforms.
var literalKeyOK = map[string]string{
	"status_x16_debug":       "F12 is the key of x16emu's own window",
	"emu_has_keys":           "F12 of the built-in emulator screen is fixed, not a command",
	"petscii_keys_on":        "the C64 keyboard of the PETSCII mode uses Ctrl and Alt on every OS",
	"petscii_keys_on_mac":    "the C64 keyboard of the PETSCII mode: Ctrl is the C64 CTRL key, Option is the Alt of the other systems",
	"basic_ctl_08":           "Shift+C= is a C64 key",
	"basic_ctl_09":           "Shift+C= is a C64 key",
	"vim_msg_filter_running": "Ctrl-C is Vim's own key",
	"hexgfx_chars":           "F2 of the hex view is fixed, not a command",
	"hexgfx_chars_mc":        "F2 of the hex view is fixed, not a command",
	"hexgfx_sprites":         "F2 of the hex view is fixed, not a command",
	"hexgfx_sprites_mc":      "F2 of the hex view is fixed, not a command",
	"hexgfx_bitmap":          "F2 of the hex view is fixed, not a command",
	"hexgfx_bitmap_mc":       "F2 of the hex view is fixed, not a command",
}

// literalKey returns the first key combination spelled out in s: a modifier
// with + or -, or a function key F1 to F12; "" when there is none.
func literalKey(s string) string {
	for _, m := range []string{"Ctrl+", "Ctrl-", "Alt+", "Shift+", "Cmd+", "Opt+", "Option+", "⌘"} {
		if strings.Contains(s, m) {
			return m
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] != 'F' || i > 0 && isWordByte(s[i-1]) {
			continue
		}
		j := i + 1
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j == len(s) || !isWordByte(s[j]) {
			if n, err := strconv.Atoi(s[i+1 : j]); err == nil && n >= 1 && n <= 12 && s[i+1] != '0' {
				return s[i:j]
			}
		}
	}
	return ""
}

func isWordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_'
}

func TestLiteralKey(t *testing.T) {
	for s, want := range map[string]string{
		"press F5 now": "F5", "(F12)": "F12", "Ctrl+. fixes": "Ctrl+", "Alt+F6": "Alt+",
		"F13 x": "", "FOO F1x": "", "F0": "", "RAF2": "", "no keys": "", "{key:debug}": "",
	} {
		if got := literalKey(s); got != want {
			t.Errorf("literalKey(%q) = %q, want %q", s, got, want)
		}
	}
}

// TestNoLiteralKeysInMessages keeps hard-coded key names out of the texts:
// they are wrong on the other platform or after a remap.
func TestNoLiteralKeysInMessages(t *testing.T) {
	for _, f := range localeFiles {
		msgs, err := parseMessages(f.text())
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		for id, text := range msgs {
			if k := literalKey(text); k != "" {
				if _, ok := literalKeyOK[id]; !ok {
					t.Errorf("%s: %s spells out the key %q; use {key:<command id>}", f.name, id, k)
				}
			}
		}
	}
}
