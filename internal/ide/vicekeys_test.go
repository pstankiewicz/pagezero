package ide

import "testing"

// Both presets bind hot reload and the snapshot commands (the duplicate-key
// test of the presets then guards against a clash).
func TestVICEKeysInEveryPreset(t *testing.T) {
	for _, name := range []string{PresetVSCode, PresetJetBrains} {
		k, ok := Preset(name)
		if !ok {
			t.Fatal(name)
		}
		for _, c := range []Command{CmdHotReload, CmdSnapshotSave, CmdSnapshotRestore} {
			if len(k.Keys(c)) == 0 {
				t.Errorf("%s has no key for %s", name, c)
			}
		}
	}
}
