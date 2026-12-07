package settings

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func touchExe(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestStandardDirsDarwin(t *testing.T) {
	root := t.TempDir()
	touchExe(t, filepath.Join(root, "Applications/vice-arm64-gtk3-3.9/bin/x64sc"))
	touchExe(t, filepath.Join(root, "Applications/vice-arm64-gtk3-3.10/bin/x64sc"))
	touchExe(t, filepath.Join(root, "Applications/VICE.app/Contents/MacOS/x64sc"))
	got := standardDirs(root, "darwin")
	want := []string{
		filepath.Join(root, "opt/homebrew/bin"),
		filepath.Join(root, "usr/local/bin"),
		filepath.Join(root, "opt/local/bin"),
		filepath.Join(root, "Applications/vice-arm64-gtk3-3.10/bin"),
		filepath.Join(root, "Applications/vice-arm64-gtk3-3.9/bin"),
		filepath.Join(root, "Applications/VICE.app/Contents/MacOS"),
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("dir %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestStandardDirsWindowsNone(t *testing.T) {
	if d := standardDirs("", "windows"); len(d) != 0 {
		t.Errorf("windows got %v", d)
	}
}

func TestResolveFallsBackToStandardDirs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission model")
	}
	fake := t.TempDir()
	touchExe(t, filepath.Join(fake, "x64sc-fake"))
	old := extraDirs
	extraDirs = func() []string { return []string{filepath.Join(fake, "nope"), fake} }
	defer func() { extraDirs = old }()
	t.Setenv("PATH", t.TempDir())

	got, err := Resolve("", "x64sc-fake")
	if err != nil || got != filepath.Join(fake, "x64sc-fake") {
		t.Fatalf("got %q, %v", got, err)
	}
	// PATH still wins.
	pathDir := t.TempDir()
	touchExe(t, filepath.Join(pathDir, "x64sc-fake"))
	t.Setenv("PATH", pathDir)
	got, err = Resolve("", "x64sc-fake")
	if err != nil || got != filepath.Join(pathDir, "x64sc-fake") {
		t.Fatalf("PATH first: got %q, %v", got, err)
	}
	// Not executable: skipped.
	if err := os.WriteFile(filepath.Join(fake, "plain"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve("", "plain"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-executable found: %v", err)
	}
	// Directory with that name: skipped.
	if err := os.Mkdir(filepath.Join(fake, "adir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve("", "adir"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("directory found: %v", err)
	}
}
