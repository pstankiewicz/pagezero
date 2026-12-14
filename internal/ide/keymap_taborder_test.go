package ide

import (
	"testing"

	"gioui.org/io/key"
)

// Next Tab and Previous Tab (in tab strip order) have Ctrl+PageDown and
// Ctrl+PageUp in every preset on Windows and Linux, Cmd+Alt+] and Cmd+Alt+[
// on a Mac.
func TestTabOrderKeys(t *testing.T) {
	for _, name := range []string{"vscode", "jetbrains"} {
		for _, mac := range []bool{true, false} {
			km, _ := PresetFor(name, mac)
			for c, want := range map[Command][2]key.Name{
				CmdTabOrderNext: {key.NamePageDown, "]"},
				CmdTabOrderPrev: {key.NamePageUp, "["},
			} {
				k, m := want[0], ctrl
				if mac {
					k, m = want[1], cmd|alt
				}
				ks := km.Keys(c)
				if len(ks) != 1 || ks[0].Name != k || ks[0].Modifiers != m {
					t.Errorf("%s mac=%v: %s keys %v, want one key %s", name, mac, c, ks, k)
				}
			}
		}
	}
}
