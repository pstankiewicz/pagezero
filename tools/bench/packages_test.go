package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSized(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindPackages(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "pagezero-1-macos-universal.dmg"), 20<<20)
	writeSized(t, filepath.Join(dir, "pagezero-1-windows-amd64.zip"), 10<<20)
	writeSized(t, filepath.Join(dir, "pagezero-1-windows-amd64-setup.exe"), 11<<20)
	writeSized(t, filepath.Join(dir, "pagezero-1-linux-amd64.tar.gz"), 9<<20)
	writeSized(t, filepath.Join(dir, "SHA256SUMS"), 100)
	writeSized(t, filepath.Join(dir, "verify", "bench.deb"), 5) // not recursive

	pkgs, missing, err := findPackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 4 {
		t.Fatalf("found %d packages, want 4: %+v", len(pkgs), pkgs)
	}
	if want := []string{"AppImage", "deb"}; len(missing) != 2 || missing[0] != want[0] || missing[1] != want[1] {
		t.Errorf("missing %v, want %v", missing, want)
	}
	byName := map[string]Result{}
	for _, r := range packageResults(pkgs, 25) {
		byName[r.Name] = r
	}
	if r := byName["package dmg"]; !r.OK || r.Value != 20 || r.Note == "" {
		t.Errorf("dmg: %+v", r)
	}
	if r := byName["package zip"]; !r.OK || r.Value != 10 {
		t.Errorf("zip: %+v", r)
	}
	if skipNote(missing) == "" || skipNote(nil) != "" {
		t.Error("skipNote")
	}
}

func TestPackageOverBudget(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "pagezero-1-linux-amd64.deb"), 26<<20)
	pkgs, _, err := findPackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	res := packageResults(pkgs, 25)
	if len(res) != 1 || res[0].OK {
		t.Errorf("26 MB deb must be over a 25 MB budget: %+v", res)
	}
}

func TestFindPackagesMissingDir(t *testing.T) {
	if _, _, err := findPackages(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("no error for a missing directory")
	}
}

func TestLatestReleaseDir(t *testing.T) {
	root := t.TempDir()
	if got := latestReleaseDir(root); got != "" {
		t.Errorf("no dist: got %q", got)
	}
	base := filepath.Join(root, "dist", "release")
	for _, d := range []string{"1.0.0", "1.1.0", ".stage"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	for d, at := range map[string]time.Time{"1.0.0": now.Add(-time.Hour), "1.1.0": now, ".stage": now.Add(time.Hour)} {
		if err := os.Chtimes(filepath.Join(base, d), at, at); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := latestReleaseDir(root), filepath.Join(base, "1.1.0"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
