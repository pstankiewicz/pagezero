package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"
)

// gotoFile opens Go to File, waits for the index and types text.
func gotoFile(h *harness, text string) []string {
	h.t.Helper()
	s := h.s
	if s.pal.open {
		h.press(key.NameEscape, 0)
	}
	h.press("P", key.ModShortcut)
	if !s.pal.open || s.pal.mode != palFiles {
		h.t.Fatal("Go to File not open")
	}
	h.waitFor("index", func() bool {
		if s.pal.idx == nil {
			return false
		}
		_, done, _ := s.pal.idx.Files()
		return done
	})
	h.typeText(text)
	var out []string
	for _, it := range s.pal.items {
		out = append(out, it.title)
	}
	return out
}

// R65E-B2: the index follows the open folder.
func TestGoToFileIndexFollowsTheOpenFolder(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	if got := gotoFile(h, "util"); len(got) == 0 {
		t.Fatal("util not found in the first project")
	}
	h.press(key.NameEscape, 0)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "zzother.asm"), []byte("rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.openFolderPath(other)
	h.waitFor("the new root", func() bool { return h.s.exp.rootPath() == other && h.s.exp.root.loaded })
	if got := gotoFile(h, "zzother"); len(got) == 0 || got[0] != "zzother.asm" {
		t.Fatalf("zzother: %v", got)
	}
	h.press(key.NameEscape, 0)
	if got := gotoFile(h, "util"); len(got) != 0 {
		t.Fatalf("the old project is still listed: %v", got)
	}
	if h.s.pal.idx.Root != other {
		t.Fatalf("index root %q", h.s.pal.idx.Root)
	}
}

// R65E-B2: a file created after the index was built is found once the
// explorer has seen the change (a create in the explorer, or a refresh).
func TestGoToFileIndexSeesNewFiles(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	gotoFile(h, "util")
	h.press(key.NameEscape, 0)
	if err := os.WriteFile(filepath.Join(root, "newfile.asm"), []byte("rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.exp.lastRefresh = time.Time{}
	h.s.expRefresh()
	if got := gotoFile(h, "newfile"); len(got) == 0 || got[0] != "newfile.asm" {
		t.Fatalf("newfile after a refresh: %v", got)
	}
	h.press(key.NameEscape, 0)
	if err := os.WriteFile(filepath.Join(root, "src", "second.asm"), []byte("rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.expReload(filepath.Join(root, "src"))
	if got := gotoFile(h, "second"); len(got) == 0 || got[0] != "src/second.asm" {
		t.Fatalf("second after a create: %v", got)
	}
}
