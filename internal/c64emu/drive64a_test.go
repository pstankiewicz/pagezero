package c64emu

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// R64A-P1: a name the host cannot store as it is (a slash, a device name,
// spaces or dots at the ends) is saved under the host name SAVE makes, and
// LOAD of the same name reads it back.
func TestDriveFolderSaveLoadRoundTripOfHostNames(t *testing.T) {
	for _, name := range []string{"HI/LO", "CON", "NAME ", " NAME", "A.B.", `X\Y`} {
		dir := t.TempDir()
		d := &Drive{Device: 8}
		if err := d.MountFolder(dir); err != nil {
			t.Fatal(err)
		}
		prg := []byte{0x00, 0xC0, 1, 2, 3}
		if code := d.save([]byte(name), prg); code != saveOK {
			t.Fatalf("SAVE %q: %d %s", name, code, d.Status())
		}
		got, ok := d.load([]byte(name))
		if !ok || !bytes.Equal(got, prg) {
			t.Errorf("LOAD %q after SAVE: %v %s", name, ok, d.Status())
		}
		ents, _ := os.ReadDir(dir)
		if len(ents) != 1 {
			t.Errorf("%q: %d files in the folder", name, len(ents))
		}
	}
}

// R64A-R4: LOAD re-checks the mounted folder; one swapped for a link to
// elsewhere is not read through.
func TestDriveLoadRefusesSwappedFolder(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "proj")
	elsewhere := filepath.Join(base, "elsewhere")
	for _, p := range []string{dir, elsewhere} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(elsewhere, "secret.prg"), []byte{0, 0xC0, 7}, 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Drive{Device: 8}
	if err := d.MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, dir); err != nil {
		t.Skip("no symbolic links:", err)
	}
	if b, ok := d.load([]byte("SECRET")); ok {
		t.Fatalf("LOAD read through a swapped folder: % x", b)
	}
	if st := d.Status(); st != "74,DRIVE NOT READY,00,00" {
		t.Errorf("status %s", st)
	}
	if b, ok := d.load([]byte("$")); ok && bytes.Contains(b, []byte("SECRET")) {
		t.Fatal("the directory lists the folder behind the link")
	}
}

// R64A-R6: a file too large for memory answers FILE TOO LARGE, not a disk
// error.
func TestDriveLoadTooLarge(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.prg"), make([]byte, maxFileSize+1), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Drive{Device: 8}
	if err := d.MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.load([]byte("BIG")); ok {
		t.Fatal("loaded an oversized file")
	}
	if st := d.Status(); st != "52,FILE TOO LARGE,00,00" {
		t.Errorf("status %s", st)
	}
}
