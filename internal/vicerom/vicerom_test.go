package vicerom

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The ROMs here are synthetic bytes; the tests never need a real one.
func writeFake(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindInUnixBundleAndWindowsLayouts(t *testing.T) {
	for _, layout := range []struct{ exe, dir string }{
		{"bin/x64sc", "share/vice/C64"},
		{"Contents/MacOS/x64sc", "Contents/Resources/share/vice/C64"},
		{"x64sc.exe", "C64"},
	} {
		root := t.TempDir()
		exe := filepath.Join(root, filepath.FromSlash(layout.exe))
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFake(t, filepath.Join(root, filepath.FromSlash(layout.dir), "chargen-901225-01.bin"), 4096)
		writeFake(t, filepath.Join(root, filepath.FromSlash(layout.dir), "basic-901226-01.bin"), 8192)
		writeFake(t, filepath.Join(root, filepath.FromSlash(layout.dir), "kernal-901227-02.bin"), 8192)
		for _, k := range []Kind{Chargen, Basic, Kernal} {
			got, err := Find(exe, k)
			if err != nil {
				t.Fatalf("%s %v: %v", layout.exe, k, err)
			}
			if len(got) != k.Size() || got[5] != 5 {
				t.Fatalf("%s %v: bad data", layout.exe, k)
			}
		}
	}
}

func TestFindFollowsASymlinkedProgram(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "Cellar", "bin", "x64sc")
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFake(t, filepath.Join(root, "Cellar", "share", "vice", "C64", "basic-901226-01.bin"), 8192)
	link := filepath.Join(root, "bin", "x64sc")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if _, err := Find(link, Basic); err != nil {
		t.Fatal(err)
	}
}

func TestFindRefusesWrongSizeAndMissing(t *testing.T) {
	root := t.TempDir()
	writeFake(t, filepath.Join(root, "share", "vice", "C64", "basic-901226-01.bin"), 100)
	exe := filepath.Join(root, "bin", "x64sc")
	if _, err := Find(exe, Basic); !errors.Is(err, ErrNotFound) {
		t.Fatalf("short file accepted: %v", err)
	}
	if _, err := Find(exe, Kernal); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := Find("", Chargen); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty path: %v", err)
	}
	if _, err := Find(exe, Kind(9)); err == nil {
		t.Fatal("unknown kind accepted")
	}
}
