package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSIDHVSCPathRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(file, []byte("# mine\n[ui]\nlanguage = \"pl\"\n\n[sid]\nhvsc_path = \"/old\"\n\n[editor]\nminimap = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`C:\Music\HVSC "new"`, "/home/u/C64Music", `\\server\share\HVSC`, "Zażółć/ścieżka", ""} {
		if err := SetSIDHVSCPath(file, want); err != nil {
			t.Fatal(err)
		}
		s, unknown, err := Load(file)
		if err != nil || len(unknown) != 0 {
			t.Fatalf("%q: %v %v", want, err, unknown)
		}
		if s.SID.HVSCPath != want {
			t.Errorf("read %q, want %q", s.SID.HVSCPath, want)
		}
		if s.UI.Language != "pl" || !s.Editor.Minimap {
			t.Errorf("other settings changed: %+v", s)
		}
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), "# mine") {
		t.Error("the comment was lost")
	}
}

func TestSIDHVSCPathCreatesTheTableAndRefusesControlCharacters(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "settings.toml")
	if err := SetSIDHVSCPath(file, "/x"); err != nil {
		t.Fatal(err)
	}
	if s, _, err := Load(file); err != nil || s.SID.HVSCPath != "/x" {
		t.Fatalf("%v %+v", err, s.SID)
	}
	if err := SetSIDHVSCPath(file, "a\nb"); err == nil {
		t.Error("a newline in the path was accepted")
	}
	if _, _, err := Parse([]byte("[sid]\nhvsc_path = \"a\\nb\"\n")); err == nil {
		t.Error("a settings file with a newline in the path was accepted")
	}
	if d := Default(); d.SID.HVSCPath != "" {
		t.Error("the default has an HVSC path")
	}
}
