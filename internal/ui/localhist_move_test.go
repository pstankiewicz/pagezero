package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/localhist"
)

func lhMoveRig(t *testing.T) (*harness, string, string) {
	t.Helper()
	h := memProject(t, "en", map[string]string{"main.asm": "a\n", "lib/util.asm": "u\n"}, "main.asm")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	root := h.s.ws.Project.Root
	util := filepath.Join(root, "lib", "util.asm")
	h.s.histKeep(util, []byte("old util\n"), localhist.ActionSave)
	h.s.histStore().Wait()
	if n := len(h.s.histStore().Versions(h.s.histKey(util))); n != 1 {
		t.Fatalf("setup: %d versions", n)
	}
	return h, root, util
}

func lhDone(h *harness) { h.s.settleBg(); h.frame() }

func lhHas(h *harness, p string) bool {
	vs := h.s.histStore().Versions(h.s.histKey(p))
	if len(vs) != 1 {
		return false
	}
	c, err := h.s.histStore().Content(h.s.histKey(p), vs[0])
	return err == nil && string(c) == "old util\n"
}

func TestLocalHistoryFollowsFileRename(t *testing.T) {
	h, root, util := lhMoveRig(t)
	to := filepath.Join(root, "lib", "tools.asm")
	if err := os.Rename(util, to); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(util, to)
	lhDone(h)
	if !lhHas(h, to) || len(h.s.histStore().Versions(h.s.histKey(util))) != 0 {
		t.Fatal("history did not follow the rename")
	}
}

func TestLocalHistoryFollowsFolderRenameAndUndoMove(t *testing.T) {
	h, root, util := lhMoveRig(t)
	lib, libs := filepath.Join(root, "lib"), filepath.Join(root, "libs")
	if err := os.Rename(lib, libs); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(lib, libs)
	lhDone(h)
	if !lhHas(h, filepath.Join(libs, "util.asm")) || lhHas(h, util) {
		t.Fatal("history did not follow the folder rename")
	}
	// Undo of a move goes back at once, without waiting for the first job.
	if err := os.Rename(libs, lib); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(libs, lib)
	lhDone(h)
	if !lhHas(h, util) {
		t.Fatal("history did not come back")
	}
}

func TestLocalHistoryMoveTakenKeepsOldAndSaysSo(t *testing.T) {
	h, root, util := lhMoveRig(t)
	to := filepath.Join(root, "lib", "tools.asm")
	h.s.histKeep(to, []byte("other\n"), localhist.ActionSave)
	h.s.histStore().Wait()
	if err := os.Rename(util, to); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(util, to)
	deadline := time.Now().Add(20 * time.Second)
	for h.s.status != h.s.tr.T("lh_move_failed") && time.Now().Before(deadline) {
		lhDone(h)
	}
	if h.s.status != h.s.tr.T("lh_move_failed") || !lhHas(h, util) {
		t.Fatalf("status %q, old kept %v", h.s.status, lhHas(h, util))
	}
}
