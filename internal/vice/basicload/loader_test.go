package basicload

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/disk"
)

// makeD64 writes a disk image that holds the given files, in order.
func makeD64(t testing.TB, dir string, files map[string][]byte, order []string) string {
	t.Helper()
	w, err := disk.New(disk.Options{Name: "TSB"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range order {
		if err := w.Add(name, disk.PRG, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "tsb.d64")
	if err := os.WriteFile(p, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadLoader(t *testing.T) {
	dir := t.TempDir()
	loader := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x80, 0x00, 0x00, 0x00}
	other := []byte{0x01, 0x08, 0x00, 0x00}
	d64 := makeD64(t, dir, map[string][]byte{"loader": loader, "other": other}, []string{"loader", "other"})
	got, err := ReadLoader(d64)
	if err != nil || !bytes.Equal(got, loader) {
		t.Fatalf("d64: % x %v", got, err)
	}
	prg := filepath.Join(dir, "l.prg")
	if err := os.WriteFile(prg, loader, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadLoader(prg); err != nil || !bytes.Equal(got, loader) {
		t.Fatalf("prg: % x %v", got, err)
	}
	// not an image, and an empty one
	bad := filepath.Join(dir, "bad.d64")
	if err := os.WriteFile(bad, []byte("not a disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLoader(bad); err == nil {
		t.Error("a damaged image")
	}
	empty := makeD64(t, t.TempDir(), nil, nil)
	if _, err := ReadLoader(empty); err == nil {
		t.Error("a disk without a program")
	}
	if _, err := ReadLoader(filepath.Join(dir, "missing.prg")); err == nil {
		t.Error("a missing file")
	}
	for p, want := range map[string]bool{"a.prg": true, "A.D64": true, "a.crt": false, "a.bin": false, "a": false} {
		if IsLoader(p) != want {
			t.Errorf("IsLoader(%q)", p)
		}
	}
}
