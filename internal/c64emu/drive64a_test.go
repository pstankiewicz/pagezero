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

// A link inside the folder is refused whatever it points at: not listed, not
// loadable, not written through by SAVE, and a file swapped for a link after
// the listing is not read.
func TestDriveFileLinksRefused(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.prg")
	if err := os.WriteFile(secret, []byte{0, 0xC0, 7}, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "real.prg"), []byte{0, 0x08, 9}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "OUT.prg")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	if err := os.Symlink(filepath.Join(dir, "real.prg"), filepath.Join(dir, "IN.prg")); err != nil {
		t.Fatal(err)
	}
	d := &Drive{Device: 8}
	if err := d.MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"OUT", "IN"} {
		if b, ok := d.load([]byte(name)); ok {
			t.Errorf("LOAD %s read through a link: % x", name, b)
		}
		if st := d.Status(); st != "62,FILE NOT FOUND,00,00" {
			t.Errorf("%s: status %s", name, st)
		}
	}
	if b, ok := d.load([]byte("$")); !ok || bytes.Contains(b, []byte("OUT")) || bytes.Contains(b, []byte("IN")) {
		t.Errorf("directory lists a link: %q", b)
	}
	if _, ok := d.load([]byte("REAL")); !ok {
		t.Error("the regular file is gone")
	}
	if got := d.save([]byte("@0:OUT"), []byte{1, 2, 3}); got == saveOK {
		t.Error("SAVE replaced a link")
	}
	if b, _ := os.ReadFile(secret); !bytes.Equal(b, []byte{0, 0xC0, 7}) {
		t.Errorf("SAVE wrote through the link: % x", b)
	}
	// Swapped after the listing.
	files, err := d.files()
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	f := files[0]
	if err := os.Remove(f.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, f.path); err != nil {
		t.Fatal(err)
	}
	if b, err := d.read(f); err == nil {
		t.Errorf("read followed a swapped link: % x", b)
	}
}
