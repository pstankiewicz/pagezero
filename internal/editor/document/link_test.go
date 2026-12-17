package document

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func linkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
}

// Save through a link keeps the link and replaces the target.
func TestSaveKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.asm"), filepath.Join(dir, "inc.asm")
	if err := os.WriteFile(real, []byte("one\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, real, link)
	d, err := Open(link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Buf.Edit(0, 0, []byte("x"), 0); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link gone: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(real); string(b) != "xone\n" {
		t.Fatalf("target %q", b)
	}
	if fi, _ := os.Stat(real); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", fi.Mode())
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 2 {
		t.Fatalf("stray files: %v", ents)
	}
}

func TestSaveBrokenLink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "inc.asm")
	linkOrSkip(t, filepath.Join(dir, "missing.asm"), link)
	d := New()
	d.Path = link
	if err := d.Save(); !errors.Is(err, ErrBrokenLink) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.asm")); err == nil {
		t.Fatal("target was created")
	}
}

func TestSaveUnwritableFolderIsTempError(t *testing.T) {
	if os.Getuid() == 0 || filepath.Separator == '\\' {
		t.Skip("permissions not enforced")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "a.asm")
	if err := os.WriteFile(p, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, _ := Open(p)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	var te *TempError
	if err := d.Save(); !errors.As(err, &te) || te.Dir != dir {
		t.Fatalf("err %v", err)
	}
}

func TestReadOnlyFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.asm")
	if err := os.WriteFile(p, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, _ := Open(p)
	if d.ReadOnlyFile() {
		t.Fatal("writable file reported read-only")
	}
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	if !d.ReadOnlyFile() {
		t.Fatal("read-only not seen")
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o444 {
		t.Fatalf("mode lost: %v", fi.Mode())
	}
}
