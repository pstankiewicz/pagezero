package ide

import (
	"testing"

	"gioui.org/io/key"
)

// TestShortcutVim: on Windows and Linux the Vim mode shows the key that works
// there; on a Mac, and for keys Vim leaves alone, nothing changes.
func TestShortcutVim(t *testing.T) {
	km, _ := PresetFor(PresetVSCode, false)
	if got := km.ShortcutVim(CmdEditCopy, nil); got != "Ctrl+Shift+C" {
		t.Errorf("copy in Vim mode: %q", got)
	}
	// Find, Explorer, Quick Open and Go to Line lose Ctrl+letter to Vim and
	// their Ctrl+Shift+letter runs another command: Alt+letter.
	for c, want := range map[Command]string{
		CmdEditFind: "Alt+F", CmdViewExplorer: "Alt+B", CmdGoQuickOpen: "Alt+P", CmdGoLine: "Alt+G",
	} {
		if got := km.ShortcutVim(c, nil); got != want {
			t.Errorf("%s in Vim mode: %q, want %q", c, got, want)
		}
	}
	if got := km.ShortcutVim(CmdFileSave, nil); got != km.Shortcut(CmdFileSave) {
		t.Errorf("save stays Ctrl+S: %q", got)
	}
	mac, _ := PresetFor(PresetVSCode, true)
	if got := mac.ShortcutVim(CmdEditFind, nil); got != mac.Shortcut(CmdEditFind) {
		t.Errorf("Mac find: %q", got)
	}
	if len(km.VimShadowed()) == 0 {
		t.Error("no shadowed keys for a Windows keymap")
	}
}

// ide_keys: a Ctrl key Vim hands over shows as itself; a Local binding
// (undo) is the editor's and is not handed over. Alt+Z is Word Wrap, so Undo
// is on Alt+Shift+Z.
func TestShortcutVimPass(t *testing.T) {
	km, _ := PresetFor(PresetVSCode, false)
	pass := func(n key.Name) bool { return n == "P" || n == "Z" }
	if got := km.ShortcutVim(CmdGoQuickOpen, pass); got != "Ctrl+P" {
		t.Errorf("quick open: %q", got)
	}
	if got := km.ShortcutVim(CmdEditFind, pass); got != "Alt+F" {
		t.Errorf("find: %q", got)
	}
	if got := km.ShortcutVim(CmdEditUndo, pass); got != "Alt+Shift+Z" {
		t.Errorf("undo (local): %q", got)
	}
	if got := km.ShortcutVim(CmdViewWordWrap, pass); got != "Alt+Z" {
		t.Errorf("word wrap: %q", got)
	}
}

func TestVimAlt(t *testing.T) {
	km, _ := PresetFor(PresetVSCode, false)
	for _, tc := range []struct {
		name key.Name
		mods key.Modifiers
		want Command
		ok   bool
	}{
		{"G", key.ModAlt, CmdGoLine, true},
		{"P", key.ModAlt, CmdGoQuickOpen, true},
		{"C", key.ModAlt, "", false}, // Ctrl+Shift+C is not another command's
		{"F", key.ModAlt | key.ModShift, "", false},
		{"S", key.ModAlt, "", false},
	} {
		got, ok := km.VimAlt(tc.name, tc.mods)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s %v: %q %v", tc.name, tc.mods, got, ok)
		}
	}
	// Alt+Z is Word Wrap: Undo, shadowed too, is on Alt+Shift+Z.
	if _, ok := km.VimAlt("Z", key.ModAlt); ok {
		t.Error("Alt+Z is Word Wrap, not Undo")
	}
	if got, ok := km.VimAlt("Z", key.ModAlt|key.ModShift); !ok || got != CmdEditUndo {
		t.Errorf("Alt+Shift+Z: %q %v", got, ok)
	}
	if n, want := len(km.VimAltFilters()), len(km.VimShadowed()); n != want {
		t.Errorf("%d filters for %d shadowed keys", n, want)
	}
	// A key of its own with Alt is not taken; Alt+Shift is used instead, and
	// with both taken the command has no Vim Alt key.
	km.Set(Binding{Command: CmdBuild, Name: "G", Modifiers: key.ModAlt})
	if _, ok := km.VimAlt("G", key.ModAlt); ok {
		t.Error("Alt+G has a binding of its own")
	}
	if got, ok := km.VimAlt("G", key.ModAlt|key.ModShift); !ok || got != CmdGoLine {
		t.Errorf("Alt+Shift+G: %q %v", got, ok)
	}
	km.Set(Binding{Command: CmdRun, Name: "G", Modifiers: key.ModAlt | key.ModShift})
	if _, ok := km.VimAlt("G", key.ModAlt|key.ModShift); ok {
		t.Error("Alt+Shift+G has a binding of its own")
	}
	if got := km.ShortcutVim(CmdGoLine, nil); got != "" {
		t.Errorf("go to line with both Alt keys taken: %q", got)
	}
	mac, _ := PresetFor(PresetVSCode, true)
	if _, ok := mac.VimAlt("F", key.ModAlt); ok {
		t.Error("macOS has no Vim Alt keys")
	}
}
