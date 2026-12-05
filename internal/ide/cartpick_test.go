package ide

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/project"
)

func TestPickBuildTargetPrefersCartridge(t *testing.T) {
	root := t.TempDir()
	toml := `
[[targets]]
name = "cart"
language = "cart"
chips = [{ target = "rom" }]

[[targets]]
name = "rom"
sources = ["rom.asm"]

[[targets]]
name = "other"
sources = ["other.asm"]
`
	if err := os.WriteFile(filepath.Join(root, project.FileName), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	rom, other := filepath.Join(root, "rom.asm"), filepath.Join(root, "other.asm")
	if got := PickBuildTarget(p, rom); got != "cart" {
		t.Errorf("rom.asm builds %q", got)
	}
	if got := PickTarget(p, rom); got != "rom" {
		t.Errorf("PickTarget changed: %q", got)
	}
	if got := PickBuildTarget(p, other); got != "other" {
		t.Errorf("other.asm builds %q", got)
	}
	// The workspace opens the first source of the first target that has one.
	ws := load(root, "")
	if ws.File != rom {
		t.Errorf("file %q", ws.File)
	}
}
