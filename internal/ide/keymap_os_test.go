package ide

import (
	"testing"

	"gioui.org/io/key"
)

type presetCase struct {
	name   string // preset and OS, for messages
	preset string
	mac    bool
	binds  []Binding
}

// presetCases are both presets for both kinds of OS.
func presetCases() []presetCase {
	var out []presetCase
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		for _, mac := range []bool{false, true} {
			os := "windows/linux"
			if mac {
				os = "macos"
			}
			out = append(out, presetCase{p + "/" + os, p, mac, presetBindings(p, mac)})
		}
	}
	return out
}

// macSystemKeys are keys macOS takes for itself with its default settings
// (System Settings > Keyboard > Keyboard Shortcuts, and the system's own
// Cmd keys): an app never sees them.
var macSystemKeys = []struct {
	name key.Name
	mods key.Modifiers
	what string
}{
	{key.NameF1, ctrl, "turn keyboard access on or off"},
	{key.NameF2, ctrl, "move focus to the menu bar"},
	{key.NameF3, ctrl, "move focus to the Dock"},
	{key.NameF4, ctrl, "move focus to the next window"},
	{key.NameF5, ctrl, "move focus to the window toolbar"},
	{key.NameF6, ctrl, "move focus to the floating window"},
	{key.NameF7, ctrl, "change the way Tab moves focus"},
	{key.NameF8, ctrl, "move focus to status menus"},
	{key.NameF5, cmd, "VoiceOver"},
	{key.NameF5, cmd | alt, "accessibility shortcuts"},
	{key.NameUpArrow, ctrl, "Mission Control"},
	{key.NameDownArrow, ctrl, "application windows"},
	{key.NameLeftArrow, ctrl, "move a Space left"},
	{key.NameRightArrow, ctrl, "move a Space right"},
	{key.NameSpace, cmd, "Spotlight"},
	{key.NameSpace, ctrl, "input source"},
	{key.NameTab, cmd, "app switcher"},
	{"`", cmd, "next window of the app"},
	{"H", cmd, "hide the app"},
	{"H", cmd | alt, "hide the other apps"},
	{"M", cmd, "minimize"},
	{"Q", cmd, "quit"},
	{key.NameEscape, cmd | alt, "force quit"},
	{"D", cmd | alt, "show or hide the Dock"},
	{"W", cmd | alt, "Close All"},
	{"Q", cmd | ctrl, "lock the screen"},
	{"F", cmd | ctrl, "full screen"},
	{"3", cmd | shift, "screenshot"},
	{"4", cmd | shift, "screenshot"},
	{"5", cmd | shift, "screenshot"},
	{"/", cmd | shift, "help menu search"},
}

func TestMacPresetsAvoidSystemKeysAndCtrl(t *testing.T) {
	for _, pc := range presetCases() {
		if !pc.mac {
			continue
		}
		for _, b := range pc.binds {
			for _, sk := range macSystemKeys {
				if b.Name == sk.name && b.Modifiers == sk.mods {
					t.Errorf("%s: %s is on %s, which macOS takes (%s)", pc.name, b.Command, FormatKey(b.Name, b.Modifiers, true), sk.what)
				}
			}
			// No Control key on a Mac, except Ctrl+Tab between tabs.
			if b.Modifiers.Contain(ctrl) && b.Name != key.NameTab {
				t.Errorf("%s: %s uses Control: %s", pc.name, b.Command, FormatKey(b.Name, b.Modifiers, true))
			}
		}
	}
}

// Every command that has a key on Windows and Linux has one on a Mac, and
// Build and Run, Start Debugging and Stop have one without an F-key (a Mac
// laptop needs Fn for those), shown in the menus.
func TestMacPresetsKeepEveryCommandAndRunWithoutFn(t *testing.T) {
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		win, _ := PresetFor(p, false)
		mac, _ := PresetFor(p, true)
		for _, b := range win.Bindings() {
			if len(mac.Keys(b.Command)) == 0 {
				t.Errorf("%s: %s has a key on Windows (%s) but none on macOS", p, b.Command, win.Shortcut(b.Command))
			}
		}
	}
	vs, _ := PresetFor(PresetVSCode, true)
	for c, want := range map[Command]string{
		CmdRun:   "\u2318R",
		CmdDebug: "\u21e7\u2318R",
		CmdStop:  "\u2325\u2318.",
		CmdBuild: "\u21e7\u2318B",
	} {
		if got := vs.Shortcut(c); got != want {
			t.Errorf("vscode/macos: %s shows %q, want %q", c, got, want)
		}
	}
	if got := vs.Shortcut(CmdDebug); got == "" {
		t.Error("no Debug key")
	}
	// F5 still starts debugging on a Mac, and Windows keeps Ctrl+F5.
	if c, _ := vs.Match(key.Event{Name: key.NameF5, State: key.Press}); c != CmdDebug {
		t.Errorf("F5 on macOS = %q", c)
	}
	w, _ := PresetFor(PresetVSCode, false)
	if got := w.Shortcut(CmdRun); got != "Ctrl+F5" {
		t.Errorf("vscode/windows: Run shows %q", got)
	}
}

// macFKeysTaken are F-keys macOS takes in its default settings or kept from
// older systems in the settings of upgraded Macs: F11 is Show Desktop, F10
// and F12 (and with Shift) were Expose's application windows and the
// Dashboard. A Mac binding may use them only as a second key of a command,
// never as the key a menu shows.
var macFKeysTaken = []struct {
	name key.Name
	mods key.Modifiers
}{
	{key.NameF10, 0}, {key.NameF10, shift}, {key.NameF11, 0}, {key.NameF12, 0}, {key.NameF12, shift},
}

func TestMacMenusShowNoTakenOrFnKeysForDebugging(t *testing.T) {
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		k, _ := PresetFor(p, true)
		for _, b := range k.Bindings() {
			first := k.Keys(b.Command)[0]
			for _, f := range macFKeysTaken {
				if first.Name == f.name && first.Modifiers == f.mods {
					t.Errorf("%s/macos: the menu shows %s for %s, which macOS may take", p, FormatKey(first.Name, first.Modifiers, true), b.Command)
				}
			}
		}
		// These need no Fn on a Mac laptop.
		for _, c := range []Command{CmdRun, CmdDebug, CmdStop, CmdStepOver, CmdStepInto, CmdStepOut, CmdGoDefinition, CmdGoReferences, CmdEditContextMenu} {
			ks := k.Keys(c)
			if len(ks) == 0 {
				if c == CmdRun || c == CmdDebug {
					continue // JetBrains: Shift+F10 and Shift+F9, as in IntelliJ
				}
				t.Errorf("%s/macos: %s has no key", p, c)
				continue
			}
			if n := ks[0].Name; len(n) >= 2 && n[0] == 'F' && p == PresetVSCode || len(n) >= 2 && n[0] == 'F' && c != CmdRun && c != CmdDebug {
				t.Errorf("%s/macos: %s shows %s, an F-key", p, c, FormatKey(n, ks[0].Modifiers, true))
			}
		}
		if p == PresetJetBrains {
			if got := k.Shortcut(CmdContinue); got != "\u2325\u2318R" {
				t.Errorf("jetbrains/macos: Resume shows %q", got)
			}
		}
	}
}

// Open Folder keeps clear of VS Code's Go to Symbol in File (Mod+Shift+O) and
// of AppKit's Close All (Cmd+Alt+W); Settings has a key everywhere.
func TestOpenFolderAndSettingsKeys(t *testing.T) {
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		for _, mac := range []bool{false, true} {
			k, _ := PresetFor(p, mac)
			bs := k.Keys(CmdFileOpenFolder)
			if len(bs) != 1 {
				t.Fatalf("%s mac=%v: %d keys for Open Folder", p, mac, len(bs))
			}
			b := bs[0]
			mod := ctrl
			if mac {
				mod = cmd
			}
			if b.Name == "O" && b.Modifiers == mod|shift {
				t.Errorf("%s mac=%v: Open Folder is on Mod+Shift+O", p, mac)
			}
			if b.Name == "W" && b.Modifiers == cmd|alt {
				t.Errorf("%s mac=%v: Open Folder is on Cmd+Alt+W", p, mac)
			}
			if !mac && (b.Name != "O" || b.Modifiers != alt|shift) {
				t.Errorf("%s: Open Folder is %s, want Alt+Shift+O", p, FormatKey(b.Name, b.Modifiers, mac))
			}
			if mac && (b.Name != "K" || b.Modifiers != cmd|shift) {
				t.Errorf("%s: Open Folder on a Mac is %s, want Cmd+Shift+K", p, FormatKey(b.Name, b.Modifiers, mac))
			}
			if len(k.Keys(CmdSettingsOpen)) == 0 {
				t.Errorf("%s mac=%v: Settings has no key", p, mac)
			}
		}
	}
	k, _ := PresetFor(PresetVSCode, false)
	if got := k.Shortcut(CmdSettingsOpen); got != "Ctrl+," {
		t.Errorf("Settings key %q", got)
	}
}
