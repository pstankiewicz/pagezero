package ide

import (
	"testing"

	"gioui.org/io/key"
)

// Both presets have a key for the editor's context menu and for F1, and the
// JetBrains one does not take Shift+F10, which runs the program there.
func TestContextMenuAndHelpKeys(t *testing.T) {
	for name, want := range map[string]struct {
		mods key.Modifiers
		run  Command
	}{
		PresetVSCode:    {key.ModShift, ""},
		PresetJetBrains: {key.ModShift | key.ModShortcut, CmdRun}, // Ctrl, or Cmd on a Mac
	} {
		km, ok := Preset(name)
		if !ok {
			t.Fatalf("no preset %s", name)
		}
		if c, _ := km.Match(key.Event{Name: key.NameF10, Modifiers: want.mods, State: key.Press}); c != CmdEditContextMenu {
			t.Errorf("%s: %v+F10 is %q, want the context menu", name, want.mods, c)
		}
		if c, _ := km.Match(key.Event{Name: key.NameF1, State: key.Press}); c != CmdHelpSymbol {
			t.Errorf("%s: F1 is %q", name, c)
		}
		if want.run != "" {
			if c, _ := km.Match(key.Event{Name: key.NameF10, Modifiers: key.ModShift, State: key.Press}); c != want.run {
				t.Errorf("%s: Shift+F10 is %q, want %q", name, c, want.run)
			}
		}
	}
}
