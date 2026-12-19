package foreignproj

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAddFileRefusesFolderLinkOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links")
	}
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "lib")); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Result{}
	if _, ok := r.addFile(root, "", "", "lib/secret.txt", false); ok {
		t.Fatal("file behind a folder link accepted")
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "lib/secret.txt") || !strings.Contains(r.Warnings[0], "outside") {
		t.Fatalf("warnings %q", r.Warnings)
	}
	if _, ok := r.addFile(root, "", "", "ok.asm", false); !ok {
		t.Fatal("plain file refused")
	}
}

func TestSafeRelRefusesDeviceNames(t *testing.T) {
	for _, bad := range []string{"CON", "nul.asm", "src/Aux.txt", "a/COM1.s", "lpt1", "prn.bas"} {
		if _, err := SafeRel(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got, err := SafeRel("src/console.asm"); err != nil || got != "src/console.asm" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestWriteFailureLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "proj")
	r := &Result{Name: "p", Targets: []Target{{Name: "main", Sources: []string{"a.asm"}}},
		Files: []File{{Dst: "a.asm", Data: []byte("nop\n")}, {Dst: "sub/b.asm", Data: []byte("rts\n")}}}
	// pagezero.toml is a folder, so the step after the sources fails
	if err := os.MkdirAll(filepath.Join(dir, "pagezero.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(r, dir); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(filepath.Join(dir, "a.asm")); err == nil {
		t.Fatal("a.asm left behind")
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); err == nil {
		t.Fatal("sub left behind")
	}
	// a clean target that fails is removed whole
	dir2 := filepath.Join(base, "p2")
	r.Files = append(r.Files, File{Dst: "sub/b.asm/c.asm", Data: []byte("x")})
	if err := Write(r, dir2); err == nil {
		t.Fatal("no error 2")
	}
	if _, err := os.Stat(dir2); err == nil {
		t.Fatal("folder left behind")
	}
}
