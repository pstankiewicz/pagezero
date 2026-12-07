package ide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The ROM here is synthetic bytes; the tests never need the real one.
func writeFakeROM(t *testing.T, path string, size int) {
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

func TestFindCharROMUnixAndBundleLayouts(t *testing.T) {
	for _, layout := range []struct{ exe, rom string }{
		{"bin/x64sc", "share/vice/C64/chargen-901225-01.bin"},
		{"Contents/MacOS/x64sc", "Contents/Resources/share/vice/C64/chargen-906143-02.bin"},
		{"x64sc.exe", "C64/chargen-901225-01.bin"},
	} {
		root := t.TempDir()
		exe := filepath.Join(root, filepath.FromSlash(layout.exe))
		writeFakeROM(t, filepath.Join(root, filepath.FromSlash(layout.rom)), CharROMSize)
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		got, err := FindCharROM(exe)
		if err != nil {
			t.Fatalf("%s: %v", layout.exe, err)
		}
		if len(got) != CharROMSize || got[5] != 5 {
			t.Fatalf("%s: bad data", layout.exe)
		}
	}
}

func TestFindCharROMRefusesWrongSizeAndMissing(t *testing.T) {
	root := t.TempDir()
	writeFakeROM(t, filepath.Join(root, "share", "vice", "C64", "chargen-901225-01.bin"), 100)
	exe := filepath.Join(root, "bin", "x64sc")
	if _, err := FindCharROM(exe); !errors.Is(err, ErrNoCharROM) {
		t.Fatalf("short file accepted: %v", err)
	}
	if _, err := FindCharROM(""); !errors.Is(err, ErrNoCharROM) {
		t.Fatalf("empty path: %v", err)
	}
}
