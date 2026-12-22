package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRegularReadsAFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := ReadRegular(p)
	if err != nil || string(b) != "hello" {
		t.Fatalf("got %q, %v", b, err)
	}
	if _, err := ReadRegular(filepath.Join(t.TempDir(), "none")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := OpenRegular(t.TempDir()); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("folder: %v", err)
	}
}

func TestReadCapped(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadCapped(p, 5); err != nil || string(b) != "hello" {
		t.Fatalf("at the cap: %q, %v", b, err)
	}
	if _, err := ReadCapped(p, 4); !errors.Is(err, ErrTooBig) {
		t.Fatalf("over the cap: %v", err)
	}
	if _, err := ReadCapped(t.TempDir(), 4); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("folder: %v", err)
	}
}
