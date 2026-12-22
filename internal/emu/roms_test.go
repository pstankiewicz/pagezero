package emu

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/c64emu"
	"pagezero/internal/settings"
	"pagezero/internal/vicerom"
)

func TestLoadROMsProblems(t *testing.T) {
	dir := t.TempDir()
	short := filepath.Join(dir, "kernal.bin")
	if err := os.WriteFile(short, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	// No VICE anywhere and no files: nothing to read from.
	t.Setenv("PATH", dir)
	set := settings.Default()
	set.Vice["c64"] = filepath.Join(dir, "no-such-x64sc") // not the VICE of this machine
	_, err := LoadROMs(set)
	var re *ROMError
	if !errors.As(err, &re) || re.Problem != ROMsNoSource || !errors.Is(err, c64emu.ErrROM) {
		t.Fatalf("no source: %#v", err)
	}
	// A file of the wrong size is named.
	set.Emulator.KernalROM = short
	_, err = LoadROMs(set)
	if !errors.As(err, &re) || re.Problem != ROMsBadFile || re.Kind != vicerom.Kernal || re.Path != short || !strings.Contains(re.Detail, "8192") || re.Size != 8192 {
		t.Fatalf("bad file: %#v", re)
	}
	// Three good files (synthetic) load without VICE.
	write := func(name string, n int) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, n), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	set.Emulator.KernalROM = write("k", 8192)
	set.Emulator.BasicROM = write("b", 8192)
	set.Emulator.CharROM = write("c", 4096)
	roms, err := LoadROMs(set)
	if err != nil || len(roms.Kernal) != 8192 {
		t.Fatalf("%v", err)
	}
}

func TestCapText(t *testing.T) {
	if got := capText(strings.Repeat("ą", 10), 5); got != "ąą…" {
		t.Fatalf("%q", got)
	}
	if capText("abc", 5) != "abc" {
		t.Fatal("short text changed")
	}
}
