package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestManualIsPackaged checks that the user manual goes into every package:
// the shared file list (macOS app and disk image, Windows zip and installer
// stage) and the Linux build script (tar.gz, deb, AppDir).
func TestManualIsPackaged(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	c := &config{root: root, stageDir: t.TempDir()}
	var found *srcFile
	for _, f := range c.licenseFiles() {
		if f.name == manualName {
			f := f
			found = &f
		}
	}
	if found == nil {
		t.Fatal("licenseFiles has no manual")
	}
	data, err := os.ReadFile(found.src)
	if err != nil || len(data) < 10000 {
		t.Fatalf("docs/manual.md missing or too short: %v, %d bytes", err, len(data))
	}
	for _, want := range []string{"Open Anyway", "xattr -dr com.apple.quarantine", "More info", "Run anyway", "x64sc"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("manual lacks %q", want)
		}
	}
	// The Windows installer lists the manual.
	win, err := os.ReadFile(filepath.Join(root, "tools", "release", "windows.go"))
	if err != nil || !strings.Contains(string(win), "README.txt\", manualName") {
		t.Errorf("installer file list lacks the manual: %v", err)
	}
	// A zip made from the list holds it.
	zp := filepath.Join(t.TempDir(), "p.zip")
	if err := writeZip(zp, "top", []srcFile{*found}, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(zp); !bytes.Contains(b, []byte("top/MANUAL.md")) {
		t.Error("zip has no top/MANUAL.md")
	}
	// Linux: tar.gz, deb and AppDir.
	sh, err := os.ReadFile(filepath.Join(root, "tools", "release", "linux", "build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(sh), "/build/docs/manual.md"); n < 3 {
		t.Errorf("build.sh installs the manual %d times, want 3", n)
	}
}

// TestReadmesHaveRunSteps checks the per-system READMEs.
func TestReadmesHaveRunSteps(t *testing.T) {
	for _, want := range []string{
		"Open Anyway", "Privacy & Security", "Touch ID", "xattr -dr com.apple.quarantine /Applications/PageZero.app",
		"codesign -dv", "spctl -a -vv", "macOS 13", "right-click", "After each update", "ad-hoc",
	} {
		if !strings.Contains(macReadme(), want) {
			t.Errorf("macOS README lacks %q", want)
		}
	}
	for _, want := range []string{"More info", "Run anyway", "pagezero.exe", "setup.exe", "x64sc.exe"} {
		if !strings.Contains(winReadme, want) {
			t.Errorf("Windows README lacks %q", want)
		}
	}
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	sh, _ := os.ReadFile(filepath.Join(root, "tools", "release", "linux", "build.sh"))
	for _, want := range []string{"./pagezero", "apt install ./pagezero", "AppImage", "x64sc"} {
		if !strings.Contains(string(sh), want) {
			t.Errorf("Linux README lacks %q", want)
		}
	}
}
