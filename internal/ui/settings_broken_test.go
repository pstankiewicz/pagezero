package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// brokenSettingsRig starts a window whose settings file does not load.
func brokenSettingsRig(t *testing.T, text string) (*harness, string) {
	t.Helper()
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	path := cfg.SettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return newHarnessOpts(t, Options{Config: cfg}), path
}

const brokenSettings = "[editor]\nminimap = true\n\n[editor]\nvim = true\n"

// R65E-P1: a settings file that does not load is said at start, with the
// file, the line and an action that opens it.
func TestSettingsUnreadableAtStartIsShown(t *testing.T) {
	h, _ := brokenSettingsRig(t, brokenSettings)
	to := h.s.toastByKey(settingsBrokenToast)
	if to == nil {
		t.Fatal("no toast for an unreadable settings file")
	}
	if !strings.Contains(to.text, "settings.toml") || !strings.Contains(to.text, "4") {
		t.Errorf("toast text %q does not name the file and the line", to.text)
	}
	if !to.sticky || to.kind != toastError || len(to.acts) == 0 {
		t.Errorf("toast %+v: want a sticky error with an action", to.notice)
	}
}

// A good file shows no such toast.
func TestSettingsReadableAtStartShowsNoToast(t *testing.T) {
	h, _ := brokenSettingsRig(t, "[editor]\nminimap = true\n")
	if h.s.toastByKey(settingsBrokenToast) != nil {
		t.Fatal("a toast for a good settings file")
	}
}

// The Settings dialog shows the problem, not "Saved.", and a change made
// in it does not touch the file.
func TestSettingsDialogOnAnUnreadableFile(t *testing.T) {
	h, path := brokenSettingsRig(t, brokenSettings)
	h.s.openSettings()
	h.settleSettings()
	if !strings.Contains(h.s.setd.note, "settings.toml") {
		t.Fatalf("dialog note %q does not say the file is unreadable", h.s.setd.note)
	}
	h.s.settingsToggle(settingsRowIndex(h.s, setWarp))
	h.settleSettings()
	if note := h.s.setd.note; note == h.s.tr.T("settings_saved") || !strings.Contains(note, "settings.toml") {
		t.Errorf("note after a change %q", note)
	}
	if data, _ := os.ReadFile(path); string(data) != brokenSettings {
		t.Fatalf("the broken file was written: %q", data)
	}
}

// R67A-P1: word wrap does not change in the app while the dialog says "Not
// saved" (forward and backward), and does once the file is written.
func TestSettingsWordWrapAppliesOnlyWhenSaved(t *testing.T) {
	h, path := brokenSettingsRig(t, brokenSettings)
	h.s.openSettings()
	h.settleSettings()
	h.s.setd.sel = settingsRowIndex(h.s, setWrap)
	before := h.s.look.wordWrap
	h.s.settingsToggle(h.s.setd.sel)
	h.s.settingsStep(-1)
	h.settleSettings()
	if h.s.look.wordWrap != before {
		t.Fatalf("word wrap changed to %q although nothing was saved", h.s.look.wordWrap)
	}
	if data, _ := os.ReadFile(path); string(data) != brokenSettings {
		t.Fatalf("the broken file was written: %q", data)
	}

	h2, _ := brokenSettingsRig(t, "[editor]\nminimap = true\n")
	h2.s.openSettings()
	h2.settleSettings()
	h2.s.setd.sel = settingsRowIndex(h2.s, setWrap)
	h2.s.settingsToggle(h2.s.setd.sel)
	h2.settleSettings()
	if h2.s.look.wordWrap == "" {
		t.Error("word wrap did not change after a saved toggle")
	}
}
