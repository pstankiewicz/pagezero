package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPicturesRefusesHome(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	if err := os.WriteFile(filepath.Join(h, "a.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := scanPictures(h); len(got) != 0 {
		t.Errorf("home was scanned: %v", got)
	}
	proj := filepath.Join(h, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "b.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := scanPictures(proj); len(got) != 1 || got[0] != "b.png" {
		t.Errorf("project: %v", got)
	}
}
