package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/gitrepo"
)

// R64B-B2: a branch with the same name as a tag is listed by its plain
// name, and Switch from the panel reaches the branch.
func TestGitBranchNamedLikeATag(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "feat")
	cli(t, prog, root, "tag", "feat")
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	s := h.s
	gp := &s.gp
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	if !branchListed(gp, "feat") {
		t.Fatalf("branches %+v", gp.branches)
	}
	for _, b := range gp.branches {
		if b.Name == "feat" {
			s.gitSwitch(b)
		}
	}
	h.gitSettled("the switch", func() bool { return gp.st != nil && gp.st.Branch == "feat" })
	if got := strings.TrimSpace(cli(t, prog, root, "branch", "--show-current")); got != "feat" {
		t.Fatalf("current branch %q", got)
	}
}

// gitDocFor opens the file in a tab and returns it.
func gitDocFor(t *testing.T, s *state, path string) *openDoc {
	t.Helper()
	od, err := s.openFile(path)
	if err != nil || od == nil {
		t.Fatalf("open %s: %v", path, err)
	}
	return od
}

// R64B-B1: a Switch that rewrites an open file reloads its clean tab and
// lists the files of the new branch in the explorer, without a focus change.
func TestGitSwitchReloadsOpenTabsAndExplorer(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "switch", "-q", "-c", "side")
	must(t, os.WriteFile(filepath.Join(root, "main.asm"), []byte("side branch text\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(root, "extra.asm"), []byte("nop\n"), 0o644))
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-q", "-m", "side")
	cli(t, prog, root, "switch", "-q", "main")
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	s := h.s
	gp := &s.gp
	main := filepath.Join(root, "main.asm")
	od := gitDocFor(t, s, main)
	if s.expFind(filepath.Join(root, "extra.asm")) != nil {
		t.Fatal("extra.asm listed on main")
	}
	s.gitSwitch(gitrepo.Branch{Name: "side"})
	h.gitSettled("the switch", func() bool { return gp.st != nil && gp.st.Branch == "side" })
	h.gitReady(func() bool {
		h.frame()
		return string(od.doc.Buf.Bytes()) == "side branch text\n" && s.expFind(filepath.Join(root, "extra.asm")) != nil
	}, "the tab and the explorer to follow the switch")
	if od.doc.Buf.Modified() {
		t.Fatal("the reloaded tab is modified")
	}
	if !strings.Contains(s.status, "side") {
		t.Fatalf("the reload replaced the Git note: %q", s.status)
	}
}

// R64B-B1: a merge that stops with a conflict still reloads the tab, so
// the conflict markers show; a tab with unsaved edits keeps them and asks.
func TestGitMergeConflictReloadsAndKeepsEdits(t *testing.T) {
	prog := gitEnvUI(t)
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"main.asm":      "base\n",
		"other.asm":     "other\n",
	})
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	cli(t, prog, root, "init", "-q")
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-q", "-m", "first")
	cli(t, prog, root, "switch", "-q", "-c", "side")
	must(t, os.WriteFile(filepath.Join(root, "main.asm"), []byte("side\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(root, "other.asm"), []byte("other side\n"), 0o644))
	cli(t, prog, root, "commit", "-q", "-am", "side")
	cli(t, prog, root, "switch", "-q", "main")
	must(t, os.WriteFile(filepath.Join(root, "main.asm"), []byte("main\n"), 0o644))
	cli(t, prog, root, "commit", "-q", "-am", "main")
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	s := h.s
	gp := &s.gp
	od := gitDocFor(t, s, filepath.Join(root, "main.asm"))
	other := filepath.Join(root, "other.asm")
	dirty := gitDocFor(t, s, other)
	_, err := dirty.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	for i, b := range gp.branches {
		if b.Name == "side" {
			gp.bsel = i
		}
	}
	s.gitMergeSelected()
	if s.modal == nil {
		t.Fatal("no merge question")
	}
	s.modal.btns[0].act()
	s.modal = nil
	h.gitSettled("the merge", func() bool { return gp.st != nil && gp.st.Operation == "merge" })
	h.gitReady(func() bool {
		h.frame()
		return strings.Contains(string(od.doc.Buf.Bytes()), "<<<<<<<") && s.toastByKey("ext:"+other) != nil
	}, "the conflict markers in the tab")
	if got := string(dirty.doc.Buf.Bytes()); got != "; mine\nother\n" {
		t.Fatalf("unsaved edits lost: %q", got)
	}
}
