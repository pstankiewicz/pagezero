package ide

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicateFileAndFolder(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "main.asm")
	if err := os.WriteFile(f, []byte("lda #0"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Duplicate(root, f)
	if err != nil || filepath.Base(p) != "main copy.asm" {
		t.Fatalf("got %q, %v", p, err)
	}
	p2, err := Duplicate(root, f)
	if err != nil || filepath.Base(p2) != "main copy 2.asm" {
		t.Fatalf("got %q, %v", p2, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "lda #0" {
		t.Fatalf("content %q", b)
	}
	d := filepath.Join(root, "src.v1")
	if err := os.MkdirAll(filepath.Join(d, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "sub", "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dp, err := Duplicate(root, d)
	if err != nil || filepath.Base(dp) != "src.v1 copy" {
		t.Fatalf("got %q, %v", dp, err)
	}
	if _, err := os.Stat(filepath.Join(dp, "sub", "a.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestDuplicateRefusesRootAndOutside(t *testing.T) {
	root := t.TempDir()
	if _, err := Duplicate(root, root); err == nil {
		t.Fatal("copied the root")
	}
	other := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(other, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Duplicate(root, other); err == nil {
		t.Fatal("copied a file outside the root")
	}
}
