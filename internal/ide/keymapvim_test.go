package ide

import "testing"

// TestShortcutVim: on Windows and Linux the Vim mode shows the key that works
// there; on a Mac, and for keys Vim leaves alone, nothing changes.
func TestShortcutVim(t *testing.T) {
	km, _ := PresetFor(PresetVSCode, false)
	if got := km.ShortcutVim(CmdEditCopy); got != "Ctrl+Shift+C" {
		t.Errorf("copy in Vim mode: %q", got)
	}
	if got := km.ShortcutVim(CmdEditFind); got != "" {
		t.Errorf("find is shadowed by Find in Files: %q", got)
	}
	if got := km.ShortcutVim(CmdFileSave); got != km.Shortcut(CmdFileSave) {
		t.Errorf("save stays Ctrl+S: %q", got)
	}
	mac, _ := PresetFor(PresetVSCode, true)
	if got := mac.ShortcutVim(CmdEditFind); got != mac.Shortcut(CmdEditFind) {
		t.Errorf("Mac find: %q", got)
	}
	if len(km.VimShadowed()) == 0 {
		t.Error("no shadowed keys for a Windows keymap")
	}
}
