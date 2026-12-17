package ui

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/macro"
)

func marksRig(t *testing.T) (*harness, string) {
	t.Helper()
	h := bmProject(t, "en")
	h.bm().Set("lib/util.asm", 2, "loop")
	h.bm().Toggle("main.asm", 3)
	h.s.ctl.Breakpoints.Toggle("lib/util.asm", 2)
	return h, h.s.ws.Project.Root
}

func TestBookmarksFollowFileRename(t *testing.T) {
	h, root := marksRig(t)
	from, to := filepath.Join(root, "lib", "util.asm"), filepath.Join(root, "lib", "tools.asm")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(from, to)
	b, ok := h.bm().Get("lib/tools.asm", 2)
	if !ok || b.Name != "loop" || h.bm().Has("lib/util.asm", 2) || !h.bm().Has("main.asm", 3) {
		t.Fatalf("%+v", h.bm().List())
	}
	if _, ok := h.s.ctl.Breakpoints.Get("lib/tools.asm", 2); !ok {
		t.Fatalf("breakpoint stayed: %+v", h.s.ctl.Breakpoints.List())
	}
	// The jump from another file works and the session keeps the new path.
	h.s.openFileLine("main.asm", 3, 0)
	h.frame()
	h.s.runCommand(ide.CmdGoNextBookmark)
	h.frame()
	if filepath.Base(h.s.doc.Path) != "tools.asm" {
		t.Fatalf("jump went to %s (status %q)", h.s.doc.Path, h.s.status)
	}
	ex := h.bm().Export()
	if len(ex) != 2 || ex[0].File != "lib/tools.asm" {
		t.Fatalf("%+v", ex)
	}
}

func TestBookmarksFollowFolderRename(t *testing.T) {
	h, root := marksRig(t)
	from, to := filepath.Join(root, "lib"), filepath.Join(root, "libs")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(from, to)
	if !h.bm().Has("libs/util.asm", 2) || h.bm().Has("lib/util.asm", 2) || h.bm().Len() != 2 {
		t.Fatalf("%+v", h.bm().List())
	}
	if _, ok := h.s.ctl.Breakpoints.Get("libs/util.asm", 2); !ok {
		t.Fatal("breakpoint stayed")
	}
}

func TestBookmarksFollowMoveAndUndoMove(t *testing.T) {
	h, root := marksRig(t)
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	from, to := filepath.Join(root, "lib", "util.asm"), filepath.Join(root, "src", "util.asm")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(from, to)
	done := []movedPair{{from, to}}
	if !h.bm().Has("src/util.asm", 2) || h.bm().Has("lib/util.asm", 2) {
		t.Fatalf("move: %+v", h.bm().List())
	}
	h.s.undoMove(done)
	if !h.bm().Has("lib/util.asm", 2) || h.bm().Has("src/util.asm", 2) {
		t.Fatalf("undo: %+v (status %q)", h.bm().List(), h.s.status)
	}
	if _, ok := h.s.ctl.Breakpoints.Get("lib/util.asm", 2); !ok {
		t.Fatal("breakpoint did not come back")
	}
}

func TestUserNamesAreNotTranslatedOnLanguageSwitch(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "a\n",
	})
	h, _ := scriptWindow(t, root, nil)
	h.waitFor("the load", func() bool { h.frame(); return h.s.mac.loaded })
	h.s.macroKeep("One", []macro.Step{{Kind: macro.KindKey, Key: "End"}})
	h.s.macroAskRename("One")
	h.s.setUILanguage("pl", false)
	if got := h.s.gfx.ask.label; got != "Nowa nazwa makra One" {
		t.Fatalf("ask %q", got)
	}
	if h.s.mac.saved[0].Name != "One" {
		t.Fatalf("macro renamed: %+v", h.s.mac.saved)
	}
}
