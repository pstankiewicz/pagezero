package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"weak"

	"pagezero/internal/editor/view"
)

// A file closed after the Vim mode was on is freed with its editor. With
// the Vim mode on, the frames that draw the file register more key filters
// than the frames after it closes, and Gio's input router truncated its
// per-frame arrays without clearing them: the closed editor stayed the
// Focus of a stale key.Filter (and a tag in the directional focus order)
// past the length, until a later frame happened to reuse the slot. The
// editor soak saw the 1 MB document of one cycle held into the next.
func TestVimEditorIsReleasedOnClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.asm")
	if err := os.WriteFile(path, []byte(strings.Repeat("loop\tlda #$00\n\tsta $d020\n\tbne loop\n", 200)), 0o644); err != nil {
		t.Fatal(err)
	}
	w := soakWindow(t)
	s := w.s
	wp := func() weak.Pointer[view.Editor] {
		if !s.openPath(path) {
			t.Fatalf("cannot open: %s", s.status)
		}
		return weak.Make(s.docs[len(s.docs)-1].ed)
	}()
	s.setVim(true, false)
	for range 3 {
		w.frame()
	}
	s.closeAllTabs()
	if s.modal != nil {
		t.Fatalf("an unchanged file asks %q", s.modal.title)
	}
	// The background work on the file (the assistant's analysis) ends: a
	// job still running holds its document.
	w.settle()
	runtime.GC()
	runtime.GC()
	if wp.Value() != nil {
		t.Fatal("the editor of a file closed in the Vim mode is still alive")
	}
	// The window lives on, as in the app; without this the whole window
	// could be collected and the test would prove nothing.
	runtime.KeepAlive(w)
}
