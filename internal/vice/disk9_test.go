package vice

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// An interpreter that loads from a disk: unit 8 read only, the workspace
// disk on unit 9.
func TestDisk8RODisk9Args(t *testing.T) {
	dir := t.TempDir()
	d8, d9 := filepath.Join(dir, "lang.d64"), filepath.Join(dir, "work.d64")
	for _, f := range []string{d8, d9} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{Exe: os.Args[0], Disk8: d8, Disk8RO: true, Disk9: d9, SoundDevice: "dummy"}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	got := cfg.args(1, 0, Program{})
	i := slices.Index(got, "-attach8ro")
	if i < 0 || got[i+1] != "-8" || got[i+2] != d8 {
		t.Errorf("-attach8ro must come right before -8 <disk>: %q", got)
	}
	if i := slices.Index(got, "-9"); i < 0 || got[i+1] != d9 {
		t.Errorf("no -9: %q", got)
	}
	cfg.Disk9 = "relative.d64"
	if cfg.validate() == nil {
		t.Error("a relative disk 9 path is accepted")
	}
}

// A disk made by an IRQ loader asks for true drive emulation, before the
// user's own options, which win.
func TestTrueDriveArg(t *testing.T) {
	cfg := Config{Exe: os.Args[0], SoundDevice: "dummy", ExtraArgs: []string{"+drive8truedrive"}}
	got := cfg.args(1, 0, Program{Path: "/x/demo.d64", Kind: KindDisk})
	if slices.Contains(got, "-drive8truedrive") {
		t.Errorf("true drive without TrueDrive: %q", got)
	}
	cfg.TrueDrive = true
	got = cfg.args(1, 0, Program{Path: "/x/demo.d64", Kind: KindDisk})
	on, off := slices.Index(got, "-drive8truedrive"), slices.Index(got, "+drive8truedrive")
	if on < 0 || off < on {
		t.Errorf("-drive8truedrive must come before the user's options: %q", got)
	}
}

// No drive 8: -drive8type 0, and no disk can go with it.
func TestNoDrive8Args(t *testing.T) {
	cfg := Config{Exe: os.Args[0], NoDrive8: true, SoundDevice: "dummy"}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	got := cfg.args(1, 0, Program{})
	if i := slices.Index(got, "-drive8type"); i < 0 || got[i+1] != "0" {
		t.Errorf("no -drive8type 0: %q", got)
	}
	d8 := filepath.Join(t.TempDir(), "a.d64")
	if err := os.WriteFile(d8, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Disk8 = d8
	if cfg.validate() == nil {
		t.Error("a disk with the drive off is accepted")
	}
	cfg.NoDrive8 = false
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(cfg.args(1, 0, Program{}), "-drive8type") {
		t.Error("-drive8type without NoDrive8")
	}
}
