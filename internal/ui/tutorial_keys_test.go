package ui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/tutorial"
)

// tutorialTexts calls fn for every text a tutorial shows to the user: titles,
// step texts and goal texts of every tutorial in both languages.
func tutorialTexts(t *testing.T, fn func(where, text string)) {
	t.Helper()
	for _, id := range tutorial.IDs() {
		for _, lang := range []string{"en", "pl"} {
			tu, err := tutorial.Load(id, lang)
			if err != nil {
				t.Fatalf("%s/%s: %v", id, lang, err)
			}
			for i, st := range tu.Steps {
				where := id + "/" + lang + " step " + strconv.Itoa(i+1)
				fn(where, st.Title)
				fn(where, st.Text)
				fn(where, st.Goal.Text)
			}
		}
	}
}

var (
	literalKey = regexp.MustCompile(`\b(Ctrl|Cmd|Shift|Alt|Option)\+|\bF([1-9]|1[0-2])\b`)
	keyHolder  = regexp.MustCompile(`\{key:([A-Za-z.]+)\}`)
)

// A key that is a command of the keymap must not be written out in a
// tutorial: it differs between macOS, Windows and the keymap presets.
func TestTutorialTextsHaveNoLiteralKeys(t *testing.T) {
	tutorialTexts(t, func(where, text string) {
		if m := literalKey.FindString(text); m != "" {
			t.Errorf("%s: literal key %q, use {key:<command>}", where, m)
		}
	})
}

// Every {key:...} names a command that has a key in both presets on every OS.
func TestTutorialKeyPlaceholdersResolve(t *testing.T) {
	used := 0
	for _, mac := range []bool{true, false} {
		for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
			km, ok := ide.PresetFor(preset, mac)
			if !ok {
				t.Fatal(preset)
			}
			tutorialTexts(t, func(where, text string) {
				for _, m := range keyHolder.FindAllStringSubmatch(text, -1) {
					used++
					if km.Shortcut(ide.Command(m[1])) == "" {
						t.Errorf("%s: {key:%s} has no key in %s (mac=%v)", where, m[1], preset, mac)
					}
				}
				out := expandKeys(text, func(id string) (string, bool) {
					k := km.Shortcut(ide.Command(id))
					return k, k != ""
				})
				if strings.Contains(out, "{key:") {
					t.Errorf("%s: unresolved placeholder in %q", where, out)
				}
			})
		}
	}
	if used == 0 {
		t.Fatal("no placeholders found")
	}
}

func TestExpandKeys(t *testing.T) {
	look := func(id string) (string, bool) { return "K" + id, id != "x" }
	for in, want := range map[string]string{
		"a {key:run} b {key:stop}.": "a Krun b Kstop.",
		"{key:x} {key:run":          "{key:x} {key:run",
		"{key:{key:run}":            "{key:Krun",
		"none":                      "none",
	} {
		if got := expandKeys(in, look); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
