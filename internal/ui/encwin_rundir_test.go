package ui

import (
	"os"
	"testing"
)

func TestEncyclopediaRunDirRemovedOnClose(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	dir := t.TempDir()
	s.enc.runDir = dir
	s.enc.open = true
	s.closeEncyclopedia()
	if _, err := os.Stat(dir); err == nil || s.enc.runDir != "" {
		t.Fatalf("run dir kept: %q %v", s.enc.runDir, err)
	}
	dir2 := t.TempDir()
	s.enc.runDir = dir2
	s.cleanEncRunDir()
	if _, err := os.Stat(dir2); err == nil {
		t.Fatal("not cleaned")
	}
}
