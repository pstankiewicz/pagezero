package source

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteBinaryKeepsHardLinkSymlinkAndMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links and permission bits")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "a.bin")
	if err := os.WriteFile(file, []byte{1, 2, 3, 4}, 0o640); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(dir, "b.bin")
	if err := os.Link(file, hard); err != nil {
		t.Skip("no hard links:", err)
	}
	soft := filepath.Join(dir, "c.bin")
	if err := os.Symlink("a.bin", soft); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := WriteBinary(soft, BinaryRef{Skip: 1, Size: 2}, []byte{9, 9}); err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 9, 9, 4}
	for _, n := range []string{file, hard, soft} {
		if got, _ := os.ReadFile(n); !bytes.Equal(got, want) {
			t.Errorf("%s = %v, want %v", filepath.Base(n), got, want)
		}
	}
	if fi, _ := os.Lstat(soft); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced")
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 3 {
		t.Errorf("leftovers in the folder: %v", ents)
	}
}
