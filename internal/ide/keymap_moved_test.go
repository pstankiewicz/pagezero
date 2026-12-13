package ide

import (
	"testing"

	"gioui.org/io/key"
)

// Windows and Linux keys the desktop or AltGr takes: carets on Alt+Up and
// Down, JetBrains Format on Alt+Shift+F; a Mac keeps Cmd+Alt.
func TestDesktopKeysMoved(t *testing.T) {
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		km, _ := PresetFor(p, false)
		if ks := km.Keys(CmdEditAddCaretAbove); len(ks) != 1 || ks[0].Name != key.NameUpArrow || ks[0].Modifiers != key.ModAlt {
			t.Errorf("%s: caret above %+v", p, ks)
		}
		if got := km.Shortcut(CmdEditFormat); got != "Alt+Shift+F" {
			t.Errorf("%s: format %q", p, got)
		}
	}
	mac, _ := PresetFor(PresetJetBrains, true)
	if ks := mac.Keys(CmdEditFormat); len(ks) != 1 || ks[0].Name != "L" || ks[0].Modifiers != key.ModCommand|key.ModAlt {
		t.Errorf("mac format %+v", ks)
	}
}

func TestGitCommitStageAllPushHaveKeys(t *testing.T) {
	want := map[Command]key.Name{CmdGitCommit: "C", CmdGitStageAll: "A", CmdGitPush: "P"}
	for _, pc := range presetCases() {
		wantMods := alt | shift
		if pc.mac {
			wantMods = cmd | alt
		}
		for c, k := range want {
			found := false
			for _, b := range pc.binds {
				if b.Command == c && b.Name == k && b.Modifiers == wantMods {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: %s has no %s", pc.name, c, FormatKey(k, wantMods, pc.mac))
			}
		}
	}
}
