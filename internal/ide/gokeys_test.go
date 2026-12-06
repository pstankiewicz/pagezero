package ide

import "testing"

// TestPresetKeysDoNotClash checks the raw binding lists: Keymap.Set would
// silently replace the earlier command of a shared key.
func TestPresetKeysDoNotClash(t *testing.T) {
	for name, binds := range map[string][]Binding{"vscode": vscodeBindings, "jetbrains": jetbrainsBindings} {
		seen := map[chord]Command{}
		for _, b := range binds {
			k := chord{b.Name, b.Modifiers}
			if c, dup := seen[k]; dup {
				t.Errorf("%s: %s and %s share %v", name, c, b.Command, k)
			}
			seen[k] = b.Command
		}
		km := newKeymap(binds)
		for _, c := range []Command{CmdGoAddress, CmdGoBasicLine, CmdGoSymbol, CmdGoLine} {
			if km.Shortcut(c) == "" {
				t.Errorf("%s: %s has no key", name, c)
			}
		}
	}
}
