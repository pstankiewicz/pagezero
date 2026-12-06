package ide

import "testing"

func TestFormatHasAKeyInEveryPreset(t *testing.T) {
	for _, name := range []string{"vscode", "jetbrains"} {
		km, ok := Preset(name)
		if !ok {
			t.Fatalf("no preset %q", name)
		}
		if len(km.Keys(CmdEditFormat)) != 1 {
			t.Errorf("%s: format has %d keys", name, len(km.Keys(CmdEditFormat)))
		}
		// No other command shares the key.
		b := km.Keys(CmdEditFormat)[0]
		n := 0
		for _, o := range km.Bindings() {
			if o.Name == b.Name && o.Modifiers == b.Modifiers {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: the format key is bound %d times", name, n)
		}
	}
}
