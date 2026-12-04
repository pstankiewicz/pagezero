package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetEditorAsmInfo(t *testing.T) {
	if !Default().Editor.AsmInfo {
		t.Fatal("the assembler gutter columns are not on by default")
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(path, []byte("[editor]\nminimap = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetEditorAsmInfo(path, false); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(path)
	if err != nil || s.Editor.AsmInfo || !s.Editor.Minimap {
		t.Fatalf("got %+v, %v", s.Editor, err)
	}
	// A file that does not mention the key keeps the default.
	s, _, err = Parse([]byte("[editor]\nminimap = true\n"))
	if err != nil || !s.Editor.AsmInfo {
		t.Fatalf("default lost: %+v, %v", s.Editor, err)
	}
}
