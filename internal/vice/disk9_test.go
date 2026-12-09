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
	if i := slices.Index(got, "-attach8ro"); i < 0 || got[i+1] != d8 {
		t.Errorf("no -attach8ro: %q", got)
	}
	if slices.Contains(got, "-8") {
		t.Errorf("-8 with Disk8RO: %q", got)
	}
	if i := slices.Index(got, "-9"); i < 0 || got[i+1] != d9 {
		t.Errorf("no -9: %q", got)
	}
	cfg.Disk9 = "relative.d64"
	if cfg.validate() == nil {
		t.Error("a relative disk 9 path is accepted")
	}
}
