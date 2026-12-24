package ide

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

// TestMacShiftPunctuationChords checks the chords of the bookmarks and
// Restart on a Mac. The patched Gio names a punctuation key of a Command or
// Ctrl shortcut by its key code, as the unshifted US character
// (third_party/gioui.org/app/shortcutkeys.go): Cmd+Alt+Shift+] arrives as
// "]" with Shift, not as the "}" that AppKit's charactersIgnoringModifiers
// gives. These are the events the window gets for the three chords.
func TestMacShiftPunctuationChords(t *testing.T) {
	dbg := key.ModCommand | key.ModAlt | key.ModShift
	for _, preset := range []string{PresetVSCode, PresetJetBrains} {
		km, _ := PresetFor(preset, true)
		for _, c := range []struct {
			name key.Name
			want Command
		}{
			{"]", CmdGoNextBookmark},
			{"[", CmdGoPrevBookmark},
			{".", CmdRestartProgram},
		} {
			got, ok := km.Match(key.Event{Name: c.name, Modifiers: dbg, State: key.Press})
			if !ok || got != c.want {
				t.Errorf("%s: Cmd+Alt+Shift+%s runs %q (%v), want %q", preset, c.name, got, ok, c.want)
			}
		}
		// Typing the Shift characters (with Option too, as the Polish
		// layouts do for typographic quotes) runs no command: the key events
		// keep the Shift character there, and the text goes to the editor.
		for _, n := range []key.Name{"}", "{", ">", "]", "[", "."} {
			for _, m := range []key.Modifiers{key.ModShift, key.ModShift | key.ModAlt} {
				if c, ok := km.Match(key.Event{Name: n, Modifiers: m, State: key.Press}); ok {
					t.Errorf("%s: typing %v+%s runs %q", preset, m, n, c)
				}
			}
		}
		// The release of the key runs nothing.
		if _, ok := km.Match(key.Event{Name: "]", Modifiers: dbg, State: key.Release}); ok {
			t.Errorf("%s: a key release matched", preset)
		}
	}
}

// TestMacBindingsUseUnshiftedPunctuation checks that no Mac binding with
// Command or Ctrl names a Shift character ("}" and the like): the window
// never gets such a name with those modifiers, so the binding could never
// run. The chord is the unshifted key with Shift.
func TestMacBindingsUseUnshiftedPunctuation(t *testing.T) {
	const shifted = "+_}{\":|<?>~"
	for _, preset := range []string{PresetVSCode, PresetJetBrains} {
		km, _ := PresetFor(preset, true)
		for _, b := range km.Bindings() {
			if b.Modifiers&(key.ModCommand|key.ModCtrl) == 0 {
				continue
			}
			if len(b.Name) == 1 && strings.Contains(shifted, string(b.Name)) {
				t.Errorf("%s: %s is bound to %v+%s, a Shift character", preset, b.Command, b.Modifiers, b.Name)
			}
		}
	}
}
