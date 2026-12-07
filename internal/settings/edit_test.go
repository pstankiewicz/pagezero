package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetEditorVim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := SetEditorVim(path, true); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(path)
	if err != nil || !s.Editor.Vim {
		t.Fatalf("vim not on: %+v %v", s.Editor, err)
	}
	if Default().Editor.Vim {
		t.Fatal("the Vim mode is on by default")
	}
	if err := SetEditorVim(path, false); err != nil {
		t.Fatal(err)
	}
	if s, _, _ = Load(path); s.Editor.Vim {
		t.Fatal("vim not off")
	}
}

func TestSetEditorMinimapKeepsTheRestOfTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg", "settings.toml")

	// No file: it is created.
	if err := SetEditorMinimap(path, true); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(path)
	if err != nil || !s.Editor.Minimap {
		t.Fatalf("created file: %+v %v", s, err)
	}

	// Comments, other tables and unknown keys stay; the line is replaced.
	src := "# my settings\n[ui]\nlanguage = \"pl\"\n\n[editor]\n# the strip at the right\nminimap = true\nfuture = 1\n\n[tools]\nacme = \"/x/acme\"\n"
	os.WriteFile(path, []byte(src), 0o644)
	if err := SetEditorMinimap(path, false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := strings.Replace(src, "minimap = true", "minimap = false", 1)
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}

	// A table without the key gets the line at its end, a file without the
	// table gets the table.
	os.WriteFile(path, []byte("[editor]\n# c\n\n[tools]\n"), 0o644)
	SetEditorMinimap(path, true)
	got, _ = os.ReadFile(path)
	if string(got) != "[editor]\n# c\nminimap = true\n\n[tools]\n" {
		t.Fatalf("got %q", got)
	}
	os.WriteFile(path, []byte("[ui]\nlanguage = \"en\"\n"), 0o644)
	SetEditorMinimap(path, true)
	s, _, err = Load(path)
	if err != nil || !s.Editor.Minimap || s.UI.Language != "en" {
		t.Fatalf("appended table: %+v %v", s, err)
	}
}
