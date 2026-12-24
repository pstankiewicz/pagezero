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

// gitMenuItem returns the item of a menu by its label.
func gitMenuItem(t *testing.T, items []menuItem, label string) menuItem {
	t.Helper()
	for _, it := range items {
		if it.label == label {
			return it
		}
	}
	t.Fatalf("no item %q", label)
	return menuItem{}
}

// R64B-P2: a branch menu item acts on the row it was opened for, even when
// a refresh moved the selection meanwhile.
func TestGitBranchMenuKeepsItsRow(t *testing.T) {
	h, s, _, _ := ctxRig(t)
	gp := &s.gp
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	var side gitrepo.Branch
	cur := 0
	for i, b := range gp.branches {
		if b.Name == "side" {
			side = b
		}
		if b.Current {
			cur = i
		}
	}
	items := s.gitBranchMenu(side)
	gp.bsel = cur // a refresh moved the selection
	gitMenuItem(t, items, s.tr.T("git_btn_merge")).act()
	if s.modal == nil || !strings.Contains(s.modal.msg, "side") {
		t.Fatalf("merge question %+v", s.modal)
	}
	s.modal = nil
	gitMenuItem(t, items, s.tr.T("git_btn_history_of")).act()
	if gp.histRef != "side" {
		t.Fatalf("history of %q", gp.histRef)
	}
}

// R64B-P2: a stash entry is named by index and message in the Drop
// question, and Drop does not act on another entry when the list changed
// after it was read; the selection follows the entry on refresh.
func TestGitStashDropChecksTheEntry(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	gp.setTab(gitTabStash)
	h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 1 && h.gitIdle() }, "the stash list")
	away := gp.stashes[0]
	if away.Hash == "" {
		t.Fatalf("no hash: %+v", away)
	}
	items := s.gitStashMenu(away)
	// A stash made in a terminal puts a new stash@{0} on top.
	must(t, os.WriteFile(filepath.Join(root, "main.asm"), []byte("newer\n"), 0o644))
	cli(t, prog, root, "stash", "push", "-m", "newer")
	gitMenuItem(t, items, s.tr.T("git_btn_drop_stash")).act()
	if s.modal == nil || !strings.Contains(s.modal.msg, "stash@{0}: On main: away") {
		t.Fatalf("drop question %+v", s.modal)
	}
	for _, b := range s.modal.btns {
		if b.danger {
			b.act()
		}
	}
	s.modal = nil
	h.gitReady(func() bool { h.frame(); return h.gitIdle() && strings.Contains(s.status, "stash list changed") }, "the refusal")
	if got := strings.Count(cli(t, prog, root, "stash", "list"), "\n"); got != 2 {
		t.Fatalf("stash entries %d, want 2", got)
	}
	// After the refresh the selection is still on "away", now stash@{1}.
	h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 2 && h.gitIdle() }, "the new stash list")
	if gp.stashes[gp.ssel].Hash != away.Hash || gp.stashes[gp.ssel].Index != 1 {
		t.Fatalf("selection %d of %+v", gp.ssel, gp.stashes)
	}
}

// R64B-P3: with a detached HEAD, Merge and Rebase are greyed and say that no
// branch is checked out, not "select another branch".
func TestGitDetachedMergeRebaseReason(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	cli(t, prog, root, "switch", "-q", "--detach", "v1")
	h.refresh()
	if gp.st == nil || !gp.st.Detached {
		t.Fatalf("status %+v", gp.st)
	}
	items := s.gitBranchMenu(gitrepo.Branch{Name: "side"})
	for label, why := range map[string]string{
		s.tr.T("git_btn_merge"):  s.tr.T("git_merge_detached"),
		s.tr.T("git_btn_rebase"): s.tr.T("git_rebase_detached"),
	} {
		it := gitMenuItem(t, items, label)
		if !it.disabled || it.why != why {
			t.Errorf("%s: disabled %v why %q", label, it.disabled, it.why)
		}
	}
	s.gitMergeBranch(gitrepo.Branch{Name: "side"})
	if s.status != s.tr.T("git_merge_detached") {
		t.Fatalf("merge note %q", s.status)
	}
	s.gitRebaseBranch(gitrepo.Branch{Name: "side"})
	if s.status != s.tr.T("git_rebase_detached") {
		t.Fatalf("rebase note %q", s.status)
	}
}

// R64B-R1: New branch and New tag trim the typed name (a pasted name often
// ends in a space).
func TestGitNewBranchAndTagTrimTheName(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	s.gitNewBranch()
	s.gfx.ask.submit(" pasted \n")
	h.gitSettled("the new branch", func() bool { return gp.st != nil && gp.st.Branch == "pasted" })
	s.gitNewTag()
	s.gfx.ask.submit("\tv9 ")
	if s.gfx.ask == nil || len(s.gfx.ask.buttons) == 0 {
		t.Fatalf("no tag kind question; status %q", s.status)
	}
	s.gfx.ask.buttons[0].act() // lightweight
	h.gitSettled("the new tag", func() bool {
		return strings.Contains(cli(t, prog, root, "tag", "--list"), "v9\n")
	})
}

// R64B-R2: Delete branch is greyed, with the reason, while the panel is not
// ready, like the other items of the menu.
func TestGitDeleteBranchGreyedWhenNotReady(t *testing.T) {
	_, s, _, _ := ctxRig(t)
	s.gp.state = gpsError
	it := gitMenuItem(t, s.gitBranchMenu(gitrepo.Branch{Name: "side"}), s.tr.T("git_btn_delete_branch"))
	if !it.disabled || it.why != s.tr.T("git_not_ready") {
		t.Fatalf("delete: disabled %v why %q", it.disabled, it.why)
	}
	s.gp.state = gpsOK
	if it := gitMenuItem(t, s.gitBranchMenu(gitrepo.Branch{Name: "side"}), s.tr.T("git_btn_delete_branch")); it.disabled {
		t.Fatal("delete greyed when ready")
	}
	it = gitMenuItem(t, s.gitBranchMenu(gitrepo.Branch{Name: "main", Current: true}), s.tr.T("git_btn_delete_branch"))
	if !it.disabled || it.why != s.tr.T("git_delete_what") {
		t.Fatalf("delete current: disabled %v why %q", it.disabled, it.why)
	}
}
