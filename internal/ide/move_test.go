package ide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMoveStaysInsideAndNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "a", "sub"), 0o755))
	must(os.MkdirAll(filepath.Join(root, "b"), 0o755))
	must(os.WriteFile(filepath.Join(root, "a", "x.asm"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(root, "b", "x.asm"), []byte("other"), 0o644))
	must(os.WriteFile(filepath.Join(root, "y.asm"), []byte("y"), 0o644))

	if _, err := Move(root, filepath.Join(root, "a", "x.asm"), filepath.Join(root, "b")); !errors.Is(err, ErrExists) {
		t.Fatalf("overwrite: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "b", "x.asm")); string(got) != "other" {
		t.Fatalf("the target was replaced: %q", got)
	}
	p, err := Move(root, filepath.Join(root, "y.asm"), filepath.Join(root, "b"))
	if err != nil || p != filepath.Join(root, "b", "y.asm") {
		t.Fatalf("move: %q %v", p, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	// Same folder: no change. A folder into itself or below itself: refused.
	if p, err := Move(root, filepath.Join(root, "b", "y.asm"), filepath.Join(root, "b")); err != nil || p != filepath.Join(root, "b", "y.asm") {
		t.Fatalf("same folder: %q %v", p, err)
	}
	if _, err := Move(root, filepath.Join(root, "a"), filepath.Join(root, "a", "sub")); err == nil {
		t.Fatal("a folder moved into itself")
	}
	// Outside the root: refused, both ways.
	outside := t.TempDir()
	must(os.WriteFile(filepath.Join(outside, "z.asm"), []byte("z"), 0o644))
	if _, err := Move(root, filepath.Join(outside, "z.asm"), filepath.Join(root, "b")); err == nil {
		t.Fatal("moved a file from outside the project")
	}
	if _, err := Move(root, filepath.Join(root, "b", "y.asm"), outside); err == nil {
		t.Fatal("moved a file out of the project")
	}
	if _, err := Move(root, root, filepath.Join(root, "b")); err == nil {
		t.Fatal("moved the root")
	}
}
