package ide

import "testing"

// No chord is bound to two commands in any preset, and on a Mac the debug
// commands that have F-keys also have keys without Fn, shown first.
func TestNoFnKeysAndNoCollisions(t *testing.T) {
	for _, name := range []string{"vscode", "jetbrains"} {
		for _, mac := range []bool{true, false} {
			binds := presetBindings(name, mac)
			seen := map[string]Command{}
			for _, b := range binds {
				id := string(b.Name) + "/" + string(rune('0'+int(b.Modifiers)))
				if o, ok := seen[id]; ok && o != b.Command {
					t.Errorf("%s mac=%v: %s and %s share %v+%s", name, mac, o, b.Command, b.Modifiers, b.Name)
				}
				seen[id] = b.Command
			}
			var km *Keymap
			km, _ = PresetFor(name, mac)
			for _, c := range []Command{CmdToggleDebugDock, CmdRunUltimate, CmdGameTestRecord, CmdLivePreview, CmdRunToRaster} {
				if len(km.Keys(c)) == 0 {
					t.Errorf("%s mac=%v: %s has no key", name, mac, c)
				}
			}
			if mac {
				for _, c := range []Command{CmdToggleBreakpoint, CmdRunToCursor} {
					if ks := km.Keys(c); len(ks) == 0 || ks[0].Modifiers&cmd == 0 {
						t.Errorf("%s mac: %s has no Cmd key first: %v", name, c, ks)
					}
				}
			}
			for _, c := range []Command{CmdPause, CmdApplyChanges, CmdSnapshotSave, CmdSnapshotRestore, CmdStepFrame, CmdRestartProgram} {
				ks := km.Keys(c)
				if name == "jetbrains" && !mac && (c == CmdPause || c == CmdStepFrame) {
					continue // no F-key either in that preset
				}
				if len(ks) == 0 {
					t.Errorf("%s mac=%v: %s has no key", name, mac, c)
					continue
				}
				if mac && ks[0].Modifiers&cmd == 0 {
					t.Errorf("%s mac: first key of %s is %v+%s, want a Cmd key", name, c, ks[0].Modifiers, ks[0].Name)
				}
			}
		}
	}
}
