//go:build windows

package ide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The test moves a real file through the user's Recycle Bin, so it runs only
// when asked: PAGEZERO_TEST_RECYCLE=1.
func TestRecycleBinUndoWindows(t *testing.T) {
	if os.Getenv("PAGEZERO_TEST_RECYCLE") != "1" {
		t.Skip("set PAGEZERO_TEST_RECYCLE=1 to use the real Recycle Bin")
	}
	root := t.TempDir()
	p := filepath.Join(root, "undo me.asm")
	if err := os.WriteFile(p, []byte("nop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	undo, err := trashUndo(p)
	if err != nil || undo == nil {
		t.Fatalf("trashUndo: %v, undo nil=%v", err, undo == nil)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("the file is still there")
	}
	// A file at the original path is never replaced.
	if err := os.WriteFile(p, []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := undo(); !errors.Is(err, ErrExists) {
		t.Fatalf("undo over an existing file: %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "new\n" {
		t.Fatalf("the existing file changed: %q", b)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "nop\n" {
		t.Fatalf("restored: %q %v", b, err)
	}
	if err := undo(); !errors.Is(err, ErrNotInTrash) {
		t.Fatalf("second undo: %v", err)
	}
}
