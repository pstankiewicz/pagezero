package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// R65E-R4: the settings file is created empty only when it does not exist;
// any other error of the check is returned and nothing is written.
func TestSettingsOpenFileEnsure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg", "settings.toml")
	if err := ensureSettingsFile(path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
		t.Fatalf("not created empty: %q %v", data, err)
	}
	if err := os.WriteFile(path, []byte("[ui]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureSettingsFile(path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "[ui]\n" {
		t.Fatalf("an existing file was changed: %q", data)
	}
	// The parent is a file: Stat fails, but not with "does not exist".
	block := filepath.Join(dir, "block")
	if err := os.WriteFile(block, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureSettingsFile(filepath.Join(block, "settings.toml")); err == nil {
		t.Fatal("no error under a file")
	}
	if data, _ := os.ReadFile(block); string(data) != "x" {
		t.Fatalf("the blocking file changed: %q", data)
	}
}

// The dialog's "Settings file" row opens the file once the background check
// has ended; the UI thread does not touch the disk.
func TestSettingsOpenFileOpensInTheEditor(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	s.settingsOpenFile()
	h.waitFor("settings.toml open", func() bool { return s.doc != nil && s.doc.Name() == "settings.toml" })
	if s.setd.open {
		t.Error("the dialog stayed open")
	}
}
