package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// ctxRig is a repository with a second branch, a tag and a stash entry, with
// the Git panel shown and focused.
func ctxRig(t *testing.T) (*harness, *state, string, string) {
	t.Helper()
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "side")
	cli(t, prog, root, "tag", "v1")
	main := filepath.Join(root, "main.asm")
	if err := os.WriteFile(main, []byte("stashed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "stash", "push", "-m", "away")
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	return h, h.s, prog, root
}

func (h *harness) gitTabReady(tab gitTab, n func() int) {
	h.t.Helper()
	s := h.s
	s.gp.setTab(tab)
	h.gitReady(func() bool { h.frame(); return n() == 2 && len(s.gp.zones) > 0 && h.gitIdle() }, "the list")
}

// gitRightRow right-clicks the row n of the list shown.
func (h *harness) gitRightRow(n int) {
	h.t.Helper()
	p := h.s.stackAt(h.s.gp.yOff, rowZoneAt(h.t, h.s, n))
	h.rightClick(p.X, p.Y)
}

// gitLeftRow clicks the row n of the list shown.
func (h *harness) gitLeftRow(n int) {
	h.t.Helper()
	p := h.s.stackAt(h.s.gp.yOff, rowZoneAt(h.t, h.s, n))
	h.click(p.X, p.Y)
}

func (h *harness) ctxLabels() string { return strings.Join(h.popLabels(), "|") }

func (h *harness) ctxItem(label string) menuItem {
	h.t.Helper()
	if h.s.menu.pop != nil {
		for _, it := range h.s.menu.pop.items {
			if it.label == label {
				return it
			}
		}
	}
	h.t.Fatalf("no menu item %q in %v", label, h.popLabels())
	return menuItem{}
}

func (h *harness) ctxClose() {
	h.t.Helper()
	h.press(key.NameEscape, 0)
	h.frame()
	if h.s.menu.pop != nil {
		h.t.Fatal("the menu is still open")
	}
	if !h.router.Source().Focused(&h.s.gp.tag) {
		h.t.Fatal("focus did not return to the Git list")
	}
}

func TestGitBranchContextMenu(t *testing.T) {
	h, s, _, _ := ctxRig(t)
	gp := &s.gp
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	cur, other := 0, 0
	for i, b := range gp.branches {
		if b.Current {
			cur = i
		} else {
			other = i
		}
	}

	// The current branch: Switch, Merge, Rebase and Delete are greyed and say why.
	h.gitRightRow(cur)
	if gp.bsel != cur {
		t.Fatalf("right click selected %d, want %d", gp.bsel, cur)
	}
	if got, want := h.ctxLabels(), "Switch|New branch from here…|Rename…||Merge…|Rebase…|History||Delete…||Copy name"; got != want {
		t.Fatalf("items %q, want %q", got, want)
	}
	for _, l := range []string{"Switch", "Merge…", "Rebase…", "Delete…"} {
		it := h.ctxItem(l)
		if s.enabledItem(it) || it.why == "" {
			t.Errorf("%s: enabled %v, why %q", l, s.enabledItem(it), it.why)
		}
	}
	if it := h.ctxItem("Switch"); it.why != s.tr.T("git_ctx_why_current") {
		t.Errorf("switch why %q", it.why)
	}
	h.ctxClose()

	// Another branch: all run; Delete asks first, like the button.
	h.gitRightRow(other)
	if gp.bsel != other {
		t.Fatalf("right click selected %d, want %d", gp.bsel, other)
	}
	for _, l := range []string{"Switch", "New branch from here…", "Rename…", "Merge…", "Rebase…", "History", "Delete…", "Copy name"} {
		if it := h.ctxItem(l); !s.enabledItem(it) {
			t.Errorf("%s is greyed", l)
		}
	}
	h.ctxItem("Delete…").act()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "side") {
		t.Fatal("Delete did not ask")
	}
	s.cancelModal()
	h.frame()
	h.gitRightRow(other)
	h.ctxItem("Merge…").act()
	h.frame()
	if s.modal == nil || s.modal.title != s.tr.T("git_merge_title") {
		t.Fatal("Merge did not ask")
	}
	s.cancelModal()
	h.frame()
	h.gitRightRow(other)
	h.ctxItem("Switch").act()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Branch == "side" && h.gitIdle() }, "the switch")
}

func TestGitBranchMenuKey(t *testing.T) {
	h, s, _, _ := ctxRig(t)
	gp := &s.gp
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	h.gitLeftRow(1) // selects the row and focuses the list
	h.pressCmd(ide.CmdEditContextMenu)
	if s.menu.pop == nil {
		t.Fatal("the menu key opened no menu")
	}
	if !strings.Contains(h.ctxLabels(), "Copy name") {
		t.Fatalf("items %v", h.popLabels())
	}
	if gp.bsel != 1 {
		t.Fatalf("selection moved to %d", gp.bsel)
	}
	h.ctxClose()
}

func TestGitTagContextMenu(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	cli(t, prog, root, "tag", "v2")
	h.refresh()
	h.gitTabReady(gitTabTags, func() int { return len(gp.tags) })
	h.gitRightRow(1)
	if gp.tsel != 1 {
		t.Fatalf("selected %d", gp.tsel)
	}
	if got, want := h.ctxLabels(), "Show commit||Check out…|New branch from here…||Delete tag…||Copy name"; got != want {
		t.Fatalf("items %q, want %q", got, want)
	}
	tabs := s.totalTabs()
	h.ctxItem("Show commit").act()
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the tag commit tab")
	h.frame()
	h.gitRightRow(1)
	h.ctxItem("Delete tag…").act()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, gp.tags[1].Name) {
		t.Fatal("Delete tag did not ask")
	}
	s.cancelModal()
	h.frame()
	if len(gp.tags) != 2 {
		t.Fatal("cancel deleted the tag")
	}
	h.gitLeftRow(0)
	h.pressCmd(ide.CmdEditContextMenu)
	if s.menu.pop == nil {
		t.Fatal("the menu key opened no menu")
	}
	h.ctxClose()
}

func TestGitStashContextMenu(t *testing.T) {
	h, s, prog, root := ctxRig(t)
	gp := &s.gp
	if err := os.WriteFile(filepath.Join(root, "x.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "stash", "push", "-m", "second", "-u")
	h.refresh()
	h.gitTabReady(gitTabStash, func() int { return len(gp.stashes) })
	h.gitRightRow(1)
	if gp.ssel != 1 {
		t.Fatalf("selected %d", gp.ssel)
	}
	if got, want := h.ctxLabels(), "Show patch||Apply|Pop||Drop stash…"; got != want {
		t.Fatalf("items %q, want %q", got, want)
	}
	h.gitLeftRow(0)
	h.pressCmd(ide.CmdEditContextMenu)
	if s.menu.pop == nil {
		t.Fatal("the menu key opened no menu")
	}
	h.ctxClose()
	h.gitRightRow(1)
	tabs := s.totalTabs()
	h.ctxItem("Show patch").act()
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the patch tab")
	h.frame()
	h.gitRightRow(1)
	h.ctxItem("Drop stash…").act()
	h.frame()
	if s.modal == nil {
		t.Fatal("Drop did not ask")
	}
	s.cancelModal()
	h.frame()
	if len(gp.stashes) != 2 {
		t.Fatal("cancel dropped the stash")
	}
	h.gitRightRow(1)
	h.ctxItem("Apply").act()
	h.gitReady(func() bool { h.frame(); return s.modal != nil || h.gitIdle() }, "apply")
	if s.modal != nil {
		s.cancelModal()
	}
}

// A greyed item says why in the status line when it is clicked.
func TestGitMenuGreyItemSaysWhy(t *testing.T) {
	h, s, _, _ := ctxRig(t)
	gp := &s.gp
	h.gitTabReady(gitTabBranches, func() int { return len(gp.branches) })
	for i, b := range gp.branches {
		if b.Current {
			gp.bsel = i
			h.gitRightRow(i)
		}
	}
	pop := s.menu.pop
	if pop == nil {
		t.Fatal("no menu")
	}
	for i, it := range pop.items {
		if it.label == "Switch" {
			s.status = ""
			p := pop.rects[i].Min.Add(pop.rects[i].Size().Div(2))
			h.click(p.X, p.Y)
		}
	}
	if s.status != s.tr.T("git_ctx_why_current") {
		t.Fatalf("status %q", s.status)
	}
}
