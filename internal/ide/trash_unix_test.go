//go:build !windows

package ide

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestTrashInVolumeXDG(t *testing.T) {
	top := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(top, "proj", "a b.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst, info, err := trashInVolume(f, top, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("source still there")
	}
	if _, err := os.Stat(dst); err != nil || !strings.Contains(dst, ".Trash-") {
		t.Fatalf("dst %q: %v", dst, err)
	}
	b, err := os.ReadFile(info)
	if err != nil || !strings.Contains(string(b), "Path=proj/a%20b.txt") {
		t.Fatalf("info %q: %v", b, err)
	}
}

func TestTrashInVolumeMac(t *testing.T) {
	top := t.TempDir()
	f := filepath.Join(top, "a.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst, info, err := trashInVolume(f, top, false)
	if err != nil || info != "" {
		t.Fatalf("%v %q", err, info)
	}
	if !strings.Contains(dst, ".Trashes") {
		t.Fatalf("dst %q", dst)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal(err)
	}
}

func TestTrashFailedMapsErrors(t *testing.T) {
	if _, _, err := trashFailed("x", &os.LinkError{Err: syscall.EACCES}); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("EACCES: %v", err)
	}
	if _, _, err := trashFailed("x", &os.LinkError{Err: syscall.ENOSPC}); !errors.Is(err, ErrNoTrash) {
		t.Fatalf("ENOSPC: %v", err)
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(f, []byte("x"), 0o644)
	if m := mountPoint(f); m == "" || !strings.HasPrefix(f, m) {
		t.Fatalf("mountPoint %q", m)
	}
	// EXDEV goes to the volume trash; the real mount point of a temp dir may
	// not be writable, so only the absence of a panic and a sane error is checked.
	_, _, err := trashFailed(filepath.Join(dir, "missing"), &os.LinkError{Err: syscall.EXDEV})
	if err != nil && !errors.Is(err, ErrNoTrash) && !errors.Is(err, os.ErrPermission) {
		t.Fatalf("EXDEV: %v", err)
	}
}

func TestTrashInVolumeRefusesPlantedSymlink(t *testing.T) {
	for _, xdg := range []bool{true, false} {
		top := t.TempDir()
		elsewhere := t.TempDir()
		uid := strconv.Itoa(os.Getuid())
		link := filepath.Join(top, ".Trash-"+uid)
		if !xdg {
			if err := os.MkdirAll(filepath.Join(top, ".Trashes"), 0o755); err != nil {
				t.Fatal(err)
			}
			link = filepath.Join(top, ".Trashes", uid)
		}
		if err := os.Symlink(elsewhere, link); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(top, "a.txt")
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := trashInVolume(f, top, xdg); !errors.Is(err, ErrNoTrash) {
			t.Fatalf("xdg=%v: %v", xdg, err)
		}
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("xdg=%v: file moved", xdg)
		}
		if ents, _ := os.ReadDir(elsewhere); len(ents) != 0 {
			t.Fatalf("xdg=%v: wrote through the link", xdg)
		}
	}
}

func TestTrashInVolumeRefusesPlantedSubfolderLink(t *testing.T) {
	top := t.TempDir()
	elsewhere := t.TempDir()
	base := filepath.Join(top, ".Trash-"+strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(filepath.Join(base, "info"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(base, "files")); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(top, "a.txt")
	_ = os.WriteFile(f, []byte("x"), 0o644)
	if _, _, err := trashInVolume(f, top, true); !errors.Is(err, ErrNoTrash) {
		t.Fatal(err)
	}
}
