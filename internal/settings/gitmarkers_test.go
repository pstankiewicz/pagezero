package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetEditorGitMarkers(t *testing.T) {
	if !Default().Editor.GitMarkers {
		t.Fatal("the git change markers are not on by default")
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(path, []byte("[editor]\nminimap = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetEditorGitMarkers(path, false); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(path)
	if err != nil || s.Editor.GitMarkers || !s.Editor.Minimap || !s.Editor.AsmInfo {
		t.Fatalf("got %+v, %v", s.Editor, err)
	}
	// A file that does not mention the key keeps the default.
	s, _, err = Parse([]byte("[editor]\nminimap = true\n[tools]\ngit = \"/usr/bin/git\"\n"))
	if err != nil || !s.Editor.GitMarkers || s.Tools.Git != "/usr/bin/git" {
		t.Fatalf("default lost: %+v, %v", s, err)
	}
	if _, _, err := Parse([]byte("[tools]\ngit = \"a\\nb\"\n")); err == nil {
		t.Error("tools.git with a newline was accepted")
	}
}
