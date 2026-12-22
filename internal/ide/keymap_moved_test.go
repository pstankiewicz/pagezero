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
	want := map[Command]key.Name{CmdGitCommit: "C", CmdGitStageAll: "A", CmdGitPush: "P", CmdGitFetch: ",", CmdGitPull: ";"}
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

func TestSIDPlayPauseStopHaveFreeKeys(t *testing.T) {
	want := map[Command]key.Name{CmdSIDPlayPause: "M", CmdSIDStop: "S"}
	for _, pc := range presetCases() {
		wantMods := alt | shift
		if pc.mac {
			wantMods = cmd | alt
		}
		users := map[Command][]Command{}
		for _, b := range pc.binds {
			if b.Name == "M" && b.Modifiers == wantMods || b.Name == "S" && b.Modifiers == wantMods {
				users[b.Command] = nil
			}
		}
		for c, k := range want {
			if _, ok := users[c]; !ok {
				t.Errorf("%s: %s has no %s", pc.name, c, FormatKey(k, wantMods, pc.mac))
			}
		}
		if len(users) != 2 {
			t.Errorf("%s: the keys are shared: %v", pc.name, users)
		}
	}
}

func TestCloseEditorGroupHasAFreeKey(t *testing.T) {
	for _, pc := range presetCases() {
		wantMods := alt | shift
		if pc.mac {
			wantMods = cmd | alt
		}
		n := 0
		for _, b := range pc.binds {
			if b.Command == CmdViewCloseGroup {
				n++
				if b.Name != "X" || b.Modifiers != wantMods {
					t.Errorf("%s: close group on %s", pc.name, FormatKey(b.Name, b.Modifiers, pc.mac))
				}
			}
		}
		if n != 1 {
			t.Errorf("%s: close group has %d keys", pc.name, n)
		}
	}
}

func TestCalculatorHasAFreeKey(t *testing.T) {
	for _, pc := range presetCases() {
		wantMods := alt | shift
		if pc.mac {
			wantMods = cmd | alt
		}
		n := 0
		for _, b := range pc.binds {
			if b.Name == "Y" && b.Modifiers == wantMods {
				if b.Command != CmdToolCalc {
					t.Errorf("%s: %s shares the calculator key", pc.name, b.Command)
				}
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: the calculator key is bound %d times", pc.name, n)
		}
	}
}

// Conflict and reference stepping and the machine menu have a key in every
// preset, on Alt+Shift (Cmd+Alt on a Mac), used by that command alone.
func TestStepKeysAreFreeInEveryPreset(t *testing.T) {
	want := map[Command]key.Name{
		CmdGitPrevConflict: "7", CmdGitNextConflict: "8",
		CmdGoRefPrev: "9", CmdGoRefNext: "0", CmdMachineMenu: "6",
	}
	for _, pc := range presetCases() {
		wantMods := alt | shift
		if pc.mac {
			wantMods = cmd | alt
		}
		for c, k := range want {
			n := 0
			for _, b := range pc.binds {
				if b.Name != k || b.Modifiers != wantMods {
					continue
				}
				if b.Command == c {
					n++
				} else {
					t.Errorf("%s: %s is also %s", pc.name, FormatKey(k, wantMods, pc.mac), b.Command)
				}
			}
			if n != 1 {
				t.Errorf("%s: %s has %d bindings of %s", pc.name, c, n, FormatKey(k, wantMods, pc.mac))
			}
		}
	}
}

// Windows switches the input language when Alt+Shift is pressed and released
// alone. A chord with a third key does not trigger that, so Alt+Shift keys are
// fine as long as every one of them has a real key (documented in the manual).
func TestAltShiftChordsHaveAThirdKey(t *testing.T) {
	for _, pc := range presetCases() {
		for _, b := range pc.binds {
			if b.Modifiers&(alt|shift) == alt|shift && (b.Name == "" || b.Name == key.NameAlt || b.Name == key.NameShift) {
				t.Errorf("%s: %s is Alt+Shift without a third key", pc.name, b.Command)
			}
		}
	}
}

func TestRunBuiltinHasAFreeKey(t *testing.T) {
	for _, pc := range presetCases() {
		wantMods := alt | shift
		if pc.mac {
			wantMods = cmd | alt
		}
		n := 0
		for _, b := range pc.binds {
			if b.Name == "-" && b.Modifiers == wantMods {
				if b.Command != CmdRunBuiltin {
					t.Errorf("%s: %s shares the built-in run key", pc.name, b.Command)
				}
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: the built-in run key is bound %d times", pc.name, n)
		}
	}
}
