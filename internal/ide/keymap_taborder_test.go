package ide

import (
	"testing"

	"gioui.org/io/key"
)

// Next Tab and Previous Tab (in tab strip order) have Ctrl+PageDown and
// Ctrl+PageUp in every preset; a Mac leads with Cmd+Alt+Right and Left.
func TestTabOrderKeys(t *testing.T) {
	for _, name := range []string{"vscode", "jetbrains"} {
		for _, mac := range []bool{true, false} {
			km, _ := PresetFor(name, mac)
			for c, want := range map[Command][2]key.Name{
				CmdTabOrderNext: {key.NamePageDown, key.NameRightArrow},
				CmdTabOrderPrev: {key.NamePageUp, key.NameLeftArrow},
			} {
				ks := km.Keys(c)
				has := false
				for _, k := range ks {
					has = has || k.Name == want[0] && k.Modifiers == ctrl
				}
				if !has {
					t.Errorf("%s mac=%v: %s lacks Ctrl+%s: %v", name, mac, c, want[0], ks)
				}
				if mac && (len(ks) == 0 || ks[0].Name != want[1] || ks[0].Modifiers != cmd|alt) {
					t.Errorf("%s mac: %s should lead with Cmd+Alt+%s: %v", name, c, want[1], ks)
				}
			}
		}
	}
}
