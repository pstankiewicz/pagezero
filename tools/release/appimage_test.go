package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePins swaps the pinned inputs for one tiny file per arch and restores
// them when the test ends. It returns the pinned content.
func fakePins(t *testing.T) []byte {
	t.Helper()
	content := []byte("pinned bytes")
	sum := sha256.Sum256(content)
	hexSum := hex.EncodeToString(sum[:])
	oldT, oldR := appimageTools, appimageRuntimes
	appimageTools = map[string]appimageInput{"x86_64": {"tool-x86_64", "https://example.invalid/tool", hexSum}}
	appimageRuntimes = map[string]appimageInput{"x86_64": {"runtime-x86_64", "https://example.invalid/rt", hexSum}}
	t.Cleanup(func() { appimageTools, appimageRuntimes = oldT, oldR })
	return content
}

func TestEnsureAppImageToolsDownloadsAndVerifies(t *testing.T) {
	content := fakePins(t)
	dir := t.TempDir()
	var urls []string
	fetch := func(url, dest string) error {
		urls = append(urls, url)
		return os.WriteFile(dest, content, 0o644)
	}
	if err := ensureAppImageTools(dir, []string{"x86_64"}, fetch); err != nil {
		t.Fatal(err)
	}
	if len(urls) != 2 {
		t.Fatalf("downloads = %v, want tool and runtime", urls)
	}
	// Second run: files are there, nothing is downloaded.
	urls = nil
	if err := ensureAppImageTools(dir, []string{"x86_64"}, fetch); err != nil || len(urls) != 0 {
		t.Fatalf("second run: err %v, downloads %v", err, urls)
	}
}

func TestEnsureAppImageToolsRefusesChecksumMismatch(t *testing.T) {
	fakePins(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tool-x86_64"), []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	fetch := func(url, dest string) error { t.Fatal("must not download over an existing file"); return nil }
	err := ensureAppImageTools(dir, []string{"x86_64"}, fetch)
	if err == nil || !strings.Contains(err.Error(), "refusing to use it") {
		t.Fatalf("err = %v, want checksum refusal", err)
	}
}

func TestEnsureAppImageToolsRefusesBadDownload(t *testing.T) {
	fakePins(t)
	dir := t.TempDir()
	fetch := func(url, dest string) error { return os.WriteFile(dest, []byte("evil"), 0o644) }
	err := ensureAppImageTools(dir, []string{"x86_64"}, fetch)
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("err = %v, want checksum failure", err)
	}
}

func TestEnsureAppImageToolsMissingFails(t *testing.T) {
	fakePins(t)
	fetch := func(url, dest string) error { return errors.New("offline") }
	err := ensureAppImageTools(t.TempDir(), []string{"x86_64"}, fetch)
	if err == nil || !strings.Contains(err.Error(), "curl -fsSL -o") || !strings.Contains(err.Error(), "https://example.invalid/tool") {
		t.Fatalf("err = %v, want the exact curl command", err)
	}
}

func TestPinsAreComplete(t *testing.T) {
	for _, a := range appimageArchs {
		for _, in := range []appimageInput{appimageTools[a], appimageRuntimes[a]} {
			if in.File == "" || len(in.SHA256) != 64 || !strings.HasPrefix(in.URL, "https://github.com/AppImage/") {
				t.Errorf("incomplete pin for %s: %+v", a, in)
			}
		}
	}
}

func TestCheckAppImagesMissingFails(t *testing.T) {
	out := t.TempDir()
	if err := checkAppImages(out, "1.5.0", "x86_64"); err == nil {
		t.Fatal("a missing AppImage must fail the Linux step")
	}
	name := appimageName("1.5.0", "x86_64")
	if err := os.WriteFile(filepath.Join(out, name), []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkAppImages(out, "1.5.0", "x86_64"); err != nil {
		t.Fatal(err)
	}
}

func TestAppImageNamesInChecksums(t *testing.T) {
	dir := t.TempDir()
	names := []string{
		appimageName("1.5.0", "x86_64"), appimageName("1.5.0", "aarch64"),
		"pagezero-1.5.0-linux-amd64.tar.gz",
	}
	if names[0] != "pagezero-1.5.0-linux-x86_64.AppImage" || names[1] != "pagezero-1.5.0-linux-aarch64.AppImage" {
		t.Fatalf("names = %v", names)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeChecksums(dir); err != nil {
		t.Fatal(err)
	}
	sums, _ := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	for _, n := range names {
		if !strings.Contains(string(sums), "  "+n+"\n") {
			t.Errorf("SHA256SUMS lacks %s:\n%s", n, sums)
		}
	}
	listed, err := verifySums(dir)
	if err != nil || len(listed) != len(names) {
		t.Fatalf("verifySums = %v, %v", listed, err)
	}
	if !hasSuffixAny(names[0], ".AppImage") {
		t.Error("AppImage not picked up by the Linux copy step")
	}
}
