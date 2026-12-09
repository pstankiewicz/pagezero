package ide

import (
	"testing"

	"gioui.org/io/key"
)

// The IDs of Hot Reload, which Apply Changes replaced, still work in a
// keymap.toml (and through Canonical in the Vim configuration and tutorials).
func TestHotReloadIDsAreAliases(t *testing.T) {
	k, warn, err := ParseKeymap([]byte(`
[keys]
"Ctrl+Shift+F9" = "debug.hotReload"
"Ctrl+Shift+F10" = "debug.hotReloadJump"
`))
	if err != nil || len(warn) != 0 {
		t.Fatalf("%v %v", warn, err)
	}
	if c, ok := k.Match(key.Event{Name: key.NameF9, Modifiers: key.ModCtrl | key.ModShift, State: key.Press}); !ok || c != CmdApplyChanges {
		t.Errorf("old Hot Reload binding: %q", c)
	}
	if c, ok := k.Match(key.Event{Name: key.NameF10, Modifiers: key.ModCtrl | key.ModShift, State: key.Press}); !ok || c != CmdApplyChangesJump {
		t.Errorf("old Hot Reload and Jump binding: %q", c)
	}
	if Canonical("debug.hotReload") != CmdApplyChanges || Canonical(CmdBuild) != CmdBuild {
		t.Error("Canonical")
	}
	if got := CommandAliases(); len(got) != 2 || got[0] != "debug.hotReload" {
		t.Errorf("aliases %v", got)
	}
	// Alt+F5 is Apply Changes in both presets, on every OS.
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		for _, mac := range []bool{false, true} {
			found := false
			for _, b := range presetBindings(p, mac) {
				found = found || b.Command == CmdApplyChanges && b.Name == key.NameF5 && b.Modifiers == key.ModAlt
			}
			if !found {
				t.Errorf("%s mac=%v: Alt+F5 is not Apply Changes", p, mac)
			}
		}
	}
}
