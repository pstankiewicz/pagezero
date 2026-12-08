package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestGitPanelCherryPickRevertAndSubmoduleEdit(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	lib := gitProject(t)

	cli(t, prog, root, "switch", "-q", "-c", "feature")
	if err := os.WriteFile(filepath.Join(root, "f.asm"), []byte("f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "feature file")
	cli(t, prog, root, "switch", "-q", "main")

	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	// Cherry-pick needs another branch's history; the current one is refused.
	s.disp.Do(ide.CmdGitHistory)
	h.gitReady(func() bool { return len(gp.commits) > 0 }, "the history")
	s.gitPickSelected(false)
	if s.modal != nil || !strings.Contains(gp.note, "another branch") {
		t.Fatalf("note %q", gp.note)
	}

	s.disp.Do(ide.CmdGitBranches)
	h.gitReady(func() bool { return len(gp.branches) == 2 }, "branches")
	for i, b := range gp.branches {
		if b.Name == "feature" {
			gp.bsel = i
		}
	}
	s.gitHistoryOf()
	h.gitReady(func() bool {
		return gp.histRef == "feature" && len(gp.commits) > 0 && gp.commits[0].Subject == "feature file"
	}, "the history of feature")
	gp.csel = 0
	s.gitPickSelected(true) // revert is for the current branch
	if s.modal != nil || !strings.Contains(gp.note, "current branch") {
		t.Fatalf("note %q", gp.note)
	}
	s.gitPickSelected(false)
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "feature file") {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool { _, err := os.Stat(filepath.Join(root, "f.asm")); return err == nil && h.gitIdle() }, "the cherry-pick")

	s.gitSetHistoryRef("")
	h.gitReady(func() bool {
		return gp.histRef == "" && len(gp.commits) > 0 && gp.commits[0].Subject == "feature file"
	}, "the history of main")
	gp.csel = 0
	s.gitPickSelected(true)
	h.frame()
	if s.modal == nil {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool { _, err := os.Stat(filepath.Join(root, "f.asm")); return err != nil && h.gitIdle() }, "the revert")

	// Add a submodule: address and folder are asked, then confirmed.
	url := "file://" + filepath.ToSlash(lib)
	if runtime.GOOS == "windows" {
		url = "file:///" + filepath.ToSlash(lib)
	}
	s.disp.Do(ide.CmdGitSubmodules)
	h.frame()
	s.gitSubmoduleAdd()
	if s.gfx.ask == nil {
		t.Fatal("no address prompt")
	}
	s.gfx.ask.submit("http://example.com/x") // refused
	if s.modal != nil {
		t.Fatal("a refused address went on")
	}
	s.gitSubmoduleAdd()
	s.gfx.ask.submit(url)
	if s.gfx.ask == nil {
		t.Fatal("no folder prompt")
	}
	s.gfx.ask.submit("../out") // refused
	if s.modal != nil {
		t.Fatal("a path outside went on")
	}
	s.gitSubmoduleAdd()
	s.gfx.ask.submit(url)
	s.gfx.ask.submit("lib/sid")
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "lib/sid") {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return h.gitIdle() && len(gp.mods) == 1 && gp.mods[0].Path == "lib/sid" }, "the submodule")
	if _, err := os.Stat(filepath.Join(root, "lib", "sid", "main.asm")); err != nil {
		t.Fatal("not checked out")
	}

	// Remove it again, after a question.
	gp.msel = 0
	s.gitSubmoduleRemove()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "lib/sid") {
		t.Fatal("no question")
	}
	s.answerModal(0)
	h.gitReady(func() bool { return h.gitIdle() && len(gp.mods) == 0 }, "the removal")
	if _, err := os.Stat(filepath.Join(root, "lib", "sid")); err == nil {
		t.Fatal("the folder is still there")
	}
}
