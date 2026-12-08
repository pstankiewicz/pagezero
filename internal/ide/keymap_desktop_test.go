package ide

import (
	"testing"

	"gioui.org/io/key"
)

// desktopKeys are keys Windows, the Linux input methods (IBus, GTK) and the
// Linux desktops (GNOME, KDE, Xfce) take for themselves in their default
// settings: an app on Windows or Linux never sees them, or sees them only on
// some desktops.
var desktopKeys = []struct {
	name key.Name
	mods key.Modifiers
	what string
}{
	{"U", ctrl | shift, "IBus and GTK: type a Unicode code point"},
	{"E", ctrl | shift, "IBus: emoji input"},
	{key.NameSpace, ctrl, "IBus and Windows: switch the input method"},
	{key.NameSpace, ctrl | shift, "Windows: previous input method"},
	{key.NameEscape, ctrl | shift, "Windows: Task Manager"},
	{key.NameDeleteForward, ctrl | alt, "Windows and Linux: security screen, log out"},
	{key.NameDeleteBackward, ctrl | alt, "X11: kill the server (when enabled)"},
	{"T", ctrl | alt, "Ubuntu, Xfce: open a terminal"},
	{"L", ctrl | alt, "Ubuntu, Xfce: lock the screen"},
	{"D", ctrl | alt, "GNOME, Xfce: show the desktop"},
	{key.NameLeftArrow, ctrl | alt, "GNOME, KDE, Xfce: workspace to the left"},
	{key.NameRightArrow, ctrl | alt, "GNOME, KDE, Xfce: workspace to the right"},
	{key.NameUpArrow, ctrl | alt, "GNOME (older), KDE: workspace up, overview"},
	{key.NameDownArrow, ctrl | alt, "GNOME (older), KDE: workspace down"},
	{key.NameTab, alt, "window switcher"},
	{key.NameF1, alt, "GNOME: activities, KDE: application menu"},
	{key.NameF2, alt, "GNOME, KDE: run a command"},
}

// desktopExceptions are bindings that were there before the list and that
// work on the desktops where the key is free: Add Caret Above and Below on
// Ctrl+Alt+Up and Down are VS Code's own keys and are local editor
// bindings; Format on Ctrl+Alt+L is Reformat Code of the JetBrains preset.
// New commands must not be added here.
var desktopExceptions = map[Command]bool{
	CmdEditAddCaretAbove: true,
	CmdEditAddCaretBelow: true,
	CmdEditFormat:        true,
}

func TestWindowsLinuxPresetsAvoidDesktopKeys(t *testing.T) {
	for _, pc := range presetCases() {
		if pc.mac {
			continue
		}
		for _, b := range pc.binds {
			if desktopExceptions[b.Command] {
				continue
			}
			for _, dk := range desktopKeys {
				if b.Name == dk.name && b.Modifiers == dk.mods {
					t.Errorf("%s: %s is on %s, which the desktop takes (%s)", pc.name, b.Command, FormatKey(b.Name, b.Modifiers, false), dk.what)
				}
			}
		}
	}
}

// Run 6502 Tests has a key in both presets: Cmd+U on a Mac, Ctrl+Shift+I on
// Windows and Linux, which the Vim mode leaves to the IDE.
func TestRunTestsKey(t *testing.T) {
	for _, p := range []string{PresetVSCode, PresetJetBrains} {
		for _, c := range []struct {
			mac  bool
			name key.Name
			mods key.Modifiers
		}{{true, "U", cmd}, {false, "I", ctrl | shift}} {
			km, _ := PresetFor(p, c.mac)
			ks := km.Keys(CmdAsmTestRun)
			if len(ks) != 1 || ks[0].Name != c.name || ks[0].Modifiers != c.mods {
				t.Errorf("%s mac=%v: %+v", p, c.mac, ks)
			}
			if !c.mac {
				if got, ok := km.VimShift(c.name, c.mods); !ok || got != CmdAsmTestRun {
					t.Errorf("%s: in Vim mode Ctrl+Shift+I runs %q", p, got)
				}
			}
		}
	}
}
