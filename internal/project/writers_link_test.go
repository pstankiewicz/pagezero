package project

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// linkFixture makes name (mode 0640) with a hard link name+".hard".
func linkFixture(t *testing.T, name, text string) (hard string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("links and permission bits")
	}
	if err := os.WriteFile(name, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
	hard = name + ".hard"
	if err := os.Link(name, hard); err != nil {
		t.Skip("no hard links:", err)
	}
	return hard
}

func TestEditFileKeepsHardLinkAndMode(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, FileName)
	hard := linkFixture(t, name, musicBase)
	if err := AddMusic(root, Music{File: "music/a.sid"}); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(name)
	b, _ := os.ReadFile(hard)
	if string(a) != string(b) || !strings.Contains(string(a), "music/a.sid") {
		t.Fatalf("hard link diverged:\n%s\n---\n%s", a, b)
	}
	if fi, _ := os.Stat(name); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
}

func TestEditFileKeepsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	root := t.TempDir()
	real := filepath.Join(root, "real.toml")
	if err := os.WriteFile(real, []byte(musicBase), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.toml", filepath.Join(root, FileName)); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := AddMusic(root, Music{File: "music/a.sid"}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(filepath.Join(root, FileName)); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a file")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), "music/a.sid") {
		t.Fatalf("the target was not written: %s", b)
	}
}

func TestRenamePathsInKeepsHardLinkAndMode(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "vars.toml")
	hard := linkFixture(t, name, "out = \"a\"\n")
	n, err := RenamePathsIn(root, "vars.toml", []string{"out"}, "a", "b")
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	for _, f := range []string{name, hard} {
		if b, _ := os.ReadFile(f); string(b) != "out = \"b\"\n" {
			t.Errorf("%s = %q", filepath.Base(f), b)
		}
	}
	if fi, _ := os.Stat(name); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
}

func TestRenamePathsInRefusesSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	root := t.TempDir()
	real := filepath.Join(root, "real.toml")
	if err := os.WriteFile(real, []byte("out = \"a\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.toml", filepath.Join(root, "vars.toml")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if _, err := RenamePathsIn(root, "vars.toml", []string{"out"}, "a", "b"); err == nil {
		t.Fatal("a symlink was rewritten")
	}
	if b, _ := os.ReadFile(real); string(b) != "out = \"a\"\n" {
		t.Errorf("target changed: %q", b)
	}
}

func TestRenamePathsInRefusesFolderLinkAndReadOnly(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "t.toml"), []byte("snapshot = \"old.sav\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "tests")); err != nil {
		t.Skip(err)
	}
	if n, err := RenamePathsIn(root, "tests/t.toml", []string{"snapshot"}, "old.sav", "new.sav"); n != 0 || !errors.Is(err, ErrRenameOutside) {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "t.toml")); !strings.Contains(string(b), "old.sav") {
		t.Fatalf("outside file written: %q", b)
	}
	ro := filepath.Join(root, "vars.toml")
	if err := os.WriteFile(ro, []byte("out = \"old.sav\"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	if n, err := RenamePathsIn(root, "vars.toml", []string{"out"}, "old.sav", "new.sav"); n != 0 || !errors.Is(err, ErrRenameReadOnly) {
		t.Fatalf("n=%d err=%v", n, err)
	}
}
