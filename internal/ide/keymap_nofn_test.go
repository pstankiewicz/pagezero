package ide

import (
	"runtime"
	"strings"
	"testing"
)

// No chord is bound to two commands in any preset, and on a Mac the debug
// commands that have F-keys also have keys without Fn, shown first.
func TestNoFnKeysAndNoCollisions(t *testing.T) {
	for _, linux := range []bool{false, true} {
		linuxDesktopKeys = linux
		checkNoFnKeys(t)
	}
	linuxDesktopKeys = runtime.GOOS == "linux"
}

// On Linux the commands whose Alt+F-key the window managers take have a
// Ctrl+Alt letter first (never Alt+Shift, which XKB can use to switch the
// layout); Windows keeps the F-keys.
func TestLinuxAltFKeyAlternatives(t *testing.T) {
	defer func() { linuxDesktopKeys = runtime.GOOS == "linux" }()
	for _, name := range []string{"vscode", "jetbrains"} {
		linuxDesktopKeys = true
		lin, _ := PresetFor(name, false)
		linuxDesktopKeys = false
		win, _ := PresetFor(name, false)
		for _, c := range []Command{CmdApplyChanges, CmdSnapshotSave, CmdSnapshotRestore} {
			l, w := lin.Keys(c), win.Keys(c)
			if len(l) < 2 || l[0].Modifiers != ctrl|alt || l[1] != w[0] {
				t.Errorf("%s %s: linux %v windows %v", name, c, l, w)
			}
		}
		menu, refs := lin.Keys(CmdViewMenu), lin.Keys(CmdGoReferences)
		if name == PresetVSCode && (len(menu) == 0 || menu[0].Modifiers != ctrl|alt) {
			t.Errorf("vscode: Focus Menu Bar keys on Linux %v", menu)
		}
		if name == PresetJetBrains && (len(refs) == 0 || refs[0].Modifiers != ctrl|alt || len(menu) == 0 || menu[0].Modifiers&alt != 0) {
			t.Errorf("jetbrains: references %v, menu %v on Linux", refs, menu)
		}
		for _, k := range linuxWMKeys(name) {
			if k.Modifiers&shift != 0 {
				t.Errorf("%s: %s on a Shift chord %v, which a layout switch can take", name, k.Command, k.Modifiers)
			}
		}
		for _, k := range lin.Bindings() {
			if k.Modifiers&alt != 0 && k.Modifiers&shift == 0 && k.Name == "F5" && k.Command != CmdApplyChanges {
				t.Errorf("%s: unexpected %v", name, k)
			}
		}
	}
}

func checkNoFnKeys(t *testing.T) {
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
			for _, c := range []Command{CmdToggleDebugDock, CmdRunUltimate, CmdGameTestRecord, CmdLivePreview, CmdRunToRaster, CmdToggleViceSound, CmdPause, CmdStepFrame} {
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

// The Linux keys never take a chord the Vim mode hands out as an alternate key.
func TestLinuxKeysDoNotClashWithVimAlternates(t *testing.T) {
	defer func() { linuxDesktopKeys = runtime.GOOS == "linux" }()
	linuxDesktopKeys = false
	for _, name := range []string{"vscode", "jetbrains"} {
		base, _ := PresetFor(name, false)
		for _, b := range linuxWMKeys(name) {
			if c, ok := base.VimAlt(b.Name, b.Modifiers); ok {
				t.Errorf("%s: Vim uses %v+%s for %s", name, b.Modifiers, b.Name, c)
			}
			if c, ok := base.VimAlt(b.Name, alt); ok && c == b.Command {
				t.Errorf("%s: Vim Alt+%s is %s", name, b.Name, c)
			}
		}
	}
}

// Every command of the debug keys is named in the template of keymap.toml.
func TestKeymapTemplateNamesDebugCommands(t *testing.T) {
	for _, c := range []Command{CmdRestartProgram, CmdApplyChanges, CmdPause, CmdStepFrame, CmdDebugToCursor, CmdRunToRaster,
		CmdStepBack, CmdStepBackOver, CmdRunBack, CmdUndoLastStep, CmdLivePreview, CmdToggleDebugDock, CmdToggleViceSound,
		CmdSnapshotSave, CmdSnapshotRestore, CmdViewMenu, CmdAsmTestRun, CmdGameTestRecord, CmdProblemsTestsOnly, CmdMachineMenu} {
		if !strings.Contains(KeymapTemplate, string(c)) {
			t.Errorf("%s is not in the keymap template", c)
		}
	}
}

// The key the menus show for a command is its first key, so on Linux it is the
// Ctrl+Alt letter, and the keymap template tells where those keys come from.
func TestLinuxMenusShowCtrlAltKeys(t *testing.T) {
	defer func() { linuxDesktopKeys = runtime.GOOS == "linux" }()
	linuxDesktopKeys = true
	km, _ := PresetFor(PresetVSCode, false)
	for c, want := range map[Command]string{CmdApplyChanges: "Ctrl+Alt+U", CmdSnapshotSave: "Ctrl+Alt+H", CmdViewMenu: "Ctrl+Alt+M"} {
		ks := km.Keys(c)
		if len(ks) == 0 || FormatKey(ks[0].Name, ks[0].Modifiers, false) != want {
			t.Errorf("%s: keys %v, want first %s", c, ks, want)
		}
	}
	if !strings.Contains(KeymapTemplate, "Ctrl+Alt+U") {
		t.Error("the keymap template does not mention the Linux keys")
	}
}
