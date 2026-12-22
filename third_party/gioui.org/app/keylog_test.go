// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

func TestKeyLogCharsRedactsPlainTyping(t *testing.T) {
	for _, c := range []struct {
		s    string
		mods key.Modifiers
		want string
	}{
		{"a", 0, "<char>"},
		{"S3cret!", key.ModShift, "<char>"},
		{"-", key.ModCommand | key.ModAlt, `"-"`},
		{"s", key.ModCommand, `"s"`},
		{"c", key.ModCtrl, `"c"`},
		{"x", key.ModAlt, `"x"`},
		{"\uf700", 0, `"\uf700"`},
		{"\r", 0, `"\r"`},
		{"", 0, ""},
	} {
		if got := keyLogChars(c.s, c.mods); got != c.want {
			t.Errorf("keyLogChars(%q, %v) = %s, want %s", c.s, c.mods, got, c.want)
		}
	}
}

func TestKeyLogOffByDefaultAndBounded(t *testing.T) {
	var got []string
	keyLog.w = func(s string) { got = append(got, s) }
	keyLog.once.Do(func() {})
	keyLog.on = false
	keyLogf("x %d", 1)
	if len(got) != 0 {
		t.Fatal("logged while off")
	}
	keyLog.on, keyLog.n = true, 0
	for i := 0; i < keyLogMax+50; i++ {
		keyLogf("key %d", i)
	}
	if len(got) != keyLogMax || !strings.Contains(got[len(got)-1], "limit reached") {
		t.Fatalf("%d lines, last %q", len(got), got[len(got)-1])
	}
	keyLog.on = false
}
