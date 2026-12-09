package vice

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A language that runs inside the emulator: the interpreter is the
// cartridge, the disk is attached to unit 8 and nothing is autostarted.
func TestDisk8Args(t *testing.T) {
	dir := t.TempDir()
	disk := filepath.Join(dir, "a.d64")
	crt := filepath.Join(dir, "a.crt")
	if err := os.WriteFile(disk, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(crt, []byte("C64 CARTRIDGE   "), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Exe: os.Args[0], Disk8: disk, Cartridge: Cartridge{Path: crt}, SoundDevice: "dummy"}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	got := cfg.args(1, 0, Program{})
	i := slices.Index(got, "-8")
	if i < 0 || got[i+1] != disk {
		t.Errorf("no -8: %q", got)
	}
	if j := slices.Index(got, "-cartcrt"); j < 0 || got[j+1] != crt {
		t.Errorf("no -cartcrt: %q", got)
	}
	if slices.Contains(got, "-autostart") {
		t.Errorf("autostart in %q", got)
	}
	cfg.Disk8 = "relative.d64"
	if cfg.validate() == nil {
		t.Error("a relative disk path is accepted")
	}
}

func TestScreenText(t *testing.T) {
	mem := make([]byte, 80)
	for i, c := range []byte{4, 21, 18, 5, 24, 6, 15, 18, 20, 8, 32, 22, 53, 46, 48} { // durexforth v5.0
		mem[i] = c
	}
	for i := range "Ok" {
		mem[40+i] = []byte{79 + 0, 11}[i] // screen codes 79 and 11: not letters we match
	}
	txt := ScreenText(mem)
	if !strings.HasPrefix(txt, "durexforth v5.0") || strings.Count(txt, "\n") != 1 {
		t.Errorf("%q", txt)
	}
	if got := ScreenText([]byte{65, 66, 160, 0}); got != "ab  " {
		t.Errorf("%q", got)
	}
}
