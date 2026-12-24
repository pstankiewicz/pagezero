package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gitrepo"
)

func (h *harness) gitSettled(what string, ok func() bool) {
	h.t.Helper()
	h.gitReady(func() bool { return ok() && h.gitIdle() }, what)
}

func TestGitRenameBranchMenu(t *testing.T) {
	h, s, _, _ := ctxRig(t)
	gp := &s.gp
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	cur, other := 0, 1
	if !gp.branches[0].Current {
		cur, other = 1, 0
	}

	// A local branch: Rename is enabled for the current and the other one.
	h.gitRightRow(other)
	if it := h.ctxItem("Rename…"); !s.enabledItem(it) {
		t.Fatalf("Rename greyed: %q", it.why)
	}
	h.ctxClose()

	// The same name says that nothing changed.
	s.status = ""
	s.gitRenameBranch(gp.branches[other])
	s.gfx.ask.submit(" " + gp.branches[other].Name + " ")
	if !strings.Contains(s.status, "did not change") {
		t.Errorf("same name status %q", s.status)
	}

	// A name in use and a bad name are refused before git runs.
	s.gitRenameBranch(gp.branches[other])
	if s.gfx.ask == nil {
		t.Fatal("no prompt")
	}
	s.gfx.ask.submit("main")
	if !strings.Contains(s.status, "main") {
		t.Errorf("clash status %q", s.status)
	}
	s.gitRenameBranch(gp.branches[other])
	s.gfx.ask.submit("-D")
	if s.status == "" {
		t.Error("no message for a bad name")
	}
	s.gitRenameBranch(gp.branches[other])
	s.gfx.ask.submit("a b")

	// The other branch.
	old := gp.branches[other].Name
	s.gitRenameBranch(gp.branches[other])
	s.gfx.ask.submit("wide")
	h.gitSettled("the rename", func() bool { return branchListed(gp, "wide") && !branchListed(gp, old) })

	// The current one.
	for i, b := range gp.branches {
		if b.Current {
			cur = i
		}
	}
	s.gitRenameBranch(gp.branches[cur])
	s.gfx.ask.submit("trunk")
	h.gitSettled("renaming the current branch", func() bool { return gp.st != nil && gp.st.Branch == "trunk" })
}

func branchListed(gp *gitPanel, name string) bool {
	for _, b := range gp.branches {
		if b.Name == name {
			return true
		}
	}
	return false
}

func TestGitRenameBranchRemoteIsGreyed(t *testing.T) {
	_, s, _, _ := ctxRig(t)
	s.gp.state = gpsOK
	items := s.gitBranchMenu(gitrepo.Branch{Name: "origin/x", Remote: true})
	for _, it := range items {
		if it.label == "Rename…" {
			if s.enabledItem(it) || it.why != s.tr.T("git_rename_what") {
				t.Fatalf("remote rename: enabled %v why %q", s.enabledItem(it), it.why)
			}
			return
		}
	}
	t.Fatal("no Rename item")
}

func TestGitBranchFromBranchAndTag(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	// side gets its own commit; v1 stays at main.
	cli(t, prog, root, "stash", "drop")
	cli(t, prog, root, "switch", "side")
	if err := os.WriteFile(filepath.Join(root, "side.txt"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "side.txt")
	cli(t, prog, root, "commit", "-m", "side work")
	cli(t, prog, root, "switch", "main")
	h.refresh()
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })

	// Menu item on the other branch asks for a name; Enter switches.
	other := 0
	for i, b := range gp.branches {
		if b.Name == "side" {
			other = i
		}
	}
	h.gitRightRow(other)
	if it := h.ctxItem("New branch from here…"); !s.enabledItem(it) {
		t.Fatal("New branch from here is greyed")
	}
	h.ctxItem("New branch from here…").act()
	if s.gfx.ask == nil || !strings.Contains(s.gfx.ask.label, "side") || len(s.gfx.ask.buttons) != 1 {
		t.Fatalf("prompt %+v", s.gfx.ask)
	}
	s.gfx.ask.submit("-x")
	if strings.Contains(cli(t, prog, root, "for-each-ref", "--format=%(refname)", "refs/heads"), "-x") {
		t.Fatal("an option-like name reached git")
	}
	s.gitBranchFrom(gitrepo.StartBranch, "side")
	s.gfx.ask.submit("from-side")
	h.gitSettled("the switch", func() bool { return gp.st != nil && gp.st.Branch == "from-side" })
	if got := strings.TrimSpace(cli(t, prog, root, "log", "-1", "--format=%s")); got != "side work" {
		t.Fatalf("start point: head is %q", got)
	}

	// From a tag, with the button: made, not switched to.
	s.gitBranchFrom(gitrepo.StartTag, "v1")
	a := s.gfx.ask
	a.ed.SetText("from-tag")
	a.buttons[0].act()
	h.gitSettled("the branch", func() bool { return branchListed(gp, "from-tag") })
	if gp.st.Branch != "from-side" {
		t.Fatalf("switched to %q", gp.st.Branch)
	}
	tagHash := strings.TrimSpace(cli(t, prog, root, "rev-parse", "v1^{commit}"))
	if got := strings.TrimSpace(cli(t, prog, root, "rev-parse", "from-tag")); got != tagHash {
		t.Fatalf("from-tag at %s, tag at %s", got, tagHash)
	}
}

func TestGitCheckoutTag(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	cli(t, prog, root, "stash", "drop")
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("later\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "commit", "-am", "later")
	cli(t, prog, root, "tag", "v2")
	h.refresh()
	h.gitTabReady(gitTabTags, func() int { return len(gp.tags) })
	// v1 is at the first commit, v2 at the head: only v1 differs.
	var v1 gitrepo.Tag
	v1row := 0
	for i, tg := range gp.tags {
		if tg.Name == "v1" {
			v1, v1row = tg, i
		}
	}
	h.gitRightRow(v1row)
	it := h.ctxItem("Check out…")
	if !s.enabledItem(it) {
		t.Fatalf("greyed: %q", it.why)
	}

	// Dirty tree: git refuses, the repository stays on its branch.
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	it.act()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, v1.Name) || !strings.Contains(s.modal.msg, "detached HEAD") {
		t.Fatalf("no explanation: %+v", s.modal)
	}
	s.cancelModal()
	h.frame()
	if cli(t, prog, root, "branch", "--show-current") != "main\n" {
		t.Fatal("cancel changed the branch")
	}
	s.gitCheckoutTag(v1)
	s.status = ""
	s.modal.btns[0].act()
	h.gitSettled("the refusal", func() bool { return s.status != "" })
	if cli(t, prog, root, "branch", "--show-current") != "main\n" {
		t.Fatal("a dirty tree was checked out over")
	}
	if !strings.Contains(s.status, "main.asm") && s.status == "" {
		t.Errorf("no error shown: %q", s.status)
	}

	// Clean tree: detached at the tag.
	cli(t, prog, root, "checkout", "--", "main.asm")
	s.gitCheckoutTag(v1)
	s.modal.btns[0].act()
	h.gitSettled("the checkout", func() bool { return gp.st != nil && gp.st.Detached })
	if strings.TrimSpace(cli(t, prog, root, "branch", "--show-current")) != "" {
		t.Fatal("HEAD is not detached")
	}
}
