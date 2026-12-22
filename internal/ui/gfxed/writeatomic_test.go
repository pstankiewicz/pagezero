package gfxed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomicKeepsLinks(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.bin")
	if err := os.WriteFile(real, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	sym := filepath.Join(dir, "sym.bin")
	hard := filepath.Join(dir, "hard.bin")
	if os.Symlink(real, sym) != nil || os.Link(real, hard) != nil {
		t.Skip("links not supported")
	}
	if err := WriteFileAtomic(sym, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(sym); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("symlink replaced by a plain file")
	}
	if b, _ := os.ReadFile(hard); string(b) != "new" {
		t.Errorf("hard link broken: %q", b)
	}
}
