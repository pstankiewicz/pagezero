package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCreateTempKeepsMode(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "a.toml")
	if err := os.WriteFile(dst, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dst, 0o640); err != nil {
		t.Fatal(err)
	}
	f, err := CreateTemp(dir, ".a-*.tmp", dst)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if !strings.HasPrefix(filepath.Base(f.Name()), ".a-") || !strings.HasSuffix(f.Name(), ".tmp") {
		t.Fatalf("name %q", f.Name())
	}
	if err := os.Rename(f.Name(), dst); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
}

func TestCreateTempNewFileMode(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "new.bin")
	ref := filepath.Join(dir, "ref")
	if err := os.WriteFile(ref, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	want, _ := os.Stat(ref)
	f, err := CreateTemp(dir, "x*", dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, _ := f.Stat()
	if runtime.GOOS != "windows" && got.Mode().Perm() != want.Mode().Perm() {
		t.Fatalf("mode %v, os.WriteFile gives %v", got.Mode().Perm(), want.Mode().Perm())
	}
}
