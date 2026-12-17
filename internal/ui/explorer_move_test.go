package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplorerDropMovesFilesAndUndoes(t *testing.T) {
	root, _ := diskFixture(t)
	if err := os.WriteFile(filepath.Join(root, "loose.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, root, nil)
	h.waitFor("the tree", func() bool {
		return h.s.expFind(filepath.Join(root, "loose.asm")) != nil && h.s.expFind(filepath.Join(root, "data")) != nil
	})
	src := h.s.expFind(filepath.Join(root, "loose.asm"))
	dst := h.s.expFind(filepath.Join(root, "data"))
	h.s.expDropMany([]*node{src}, dst)
	if _, err := os.Stat(filepath.Join(root, "data", "loose.asm")); err != nil {
		t.Fatalf("not moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "loose.asm")); err == nil {
		t.Fatal("the source is still there")
	}
	if !strings.Contains(h.s.status, "items: 1") {
		t.Errorf("status %q", h.s.status)
	}
	h.waitFor("the move", func() bool { return len(h.s.toasts.list) > 0 })
	last := h.s.toasts.list[len(h.s.toasts.list)-1]
	if len(last.acts) == 0 {
		t.Fatal("no Move back action")
	}
	last.acts[0].act()
	if _, err := os.Stat(filepath.Join(root, "loose.asm")); err != nil {
		t.Fatalf("not moved back: %v", err)
	}
	// A name taken in the target is not replaced.
	if err := os.WriteFile(filepath.Join(root, "data", "loose.asm"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src = &node{name: "loose.asm", path: filepath.Join(root, "loose.asm"), parent: h.s.exp.root}
	h.s.expDropMany([]*node{src}, dst)
	if got, _ := os.ReadFile(filepath.Join(root, "data", "loose.asm")); string(got) != "keep\n" {
		t.Errorf("replaced: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "loose.asm")); err != nil {
		t.Error("the source went away although the move was refused")
	}
}
