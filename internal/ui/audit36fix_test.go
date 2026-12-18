package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The patch tab of a stash that holds untracked files shows them.
func TestStashPatchTabShowsUntracked(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	if err := os.WriteFile(filepath.Join(root, "ut.asm"), []byte("brk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "stash", "push", "-u", "-m", "away")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	gp.setTab(gitTabStash)
	h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 1 }, "stashes")
	tabs := s.totalTabs()
	s.gitStashShow()
	h.gitReady(func() bool { return s.totalTabs() == tabs+1 }, "the stash patch tab")
	if txt := string(s.cur.doc.Buf.Bytes()); !strings.Contains(txt, "ut.asm") || !strings.Contains(txt, "+brk") {
		t.Fatalf("the patch misses the untracked file:\n%s", txt)
	}
}

// Discard keeps a copy of a binary file, an untracked one too.
func TestGitDiscardKeepsBinaryCopy(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	bin := filepath.Join(root, "b.spr")
	if err := os.WriteFile(bin, []byte("a\x00b\x01"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	gp := &s.gp
	var row *gitRow
	for i := range gp.rows {
		if !gp.rows[i].header && gp.rows[i].e.Path == "b.spr" {
			row = &gp.rows[i]
		}
	}
	if row == nil {
		t.Fatal("no row for the binary file")
	}
	s.gitDiscard(*row)
	h.frame()
	s.answerModal(0)
	h.gitReady(func() bool { _, err := os.Stat(bin); return err != nil && h.gitIdle() }, "the discard")
	s.histStore().Wait()
	if vs := s.histStore().Versions(s.histKey(bin)); len(vs) == 0 {
		t.Fatal("no local history copy of the discarded binary file")
	}
}

// Apply and Pop read the status again, name the untracked files of the
// stash, and a refusal names the files in the way.
func TestStashPopQuestionAndRefusal(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	main := filepath.Join(root, "main.asm")
	ut := filepath.Join(root, "ut.asm")
	if err := os.WriteFile(main, []byte("stashed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ut, []byte("brk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "stash", "push", "-u", "-m", "away")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	gp.setTab(gitTabStash)
	h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 1 }, "stashes")
	// Dirty the tree after the panel read it: gp.st is stale and clean.
	if gp.st == nil || !gp.st.Clean() {
		t.Fatal("expected a clean status on screen")
	}
	if err := os.WriteFile(main, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.gitStashOp("pop")
	h.gitReady(func() bool { h.frame(); return s.modal != nil }, "the question")
	m := s.modal.msg
	if !strings.Contains(m, "1 changed file.") || !strings.Contains(m, "1 untracked file") || !strings.Contains(m, "deletes the stash") {
		t.Fatalf("question: %q", m)
	}
	if s.modal.title != s.tr.T("git_stash_dirty_pop_title") {
		t.Fatalf("title %q", s.modal.title)
	}
	s.answerModal(0)
	h.gitReady(func() bool { h.frame(); return strings.Contains(gp.note, "main.asm") && h.gitIdle() }, "the refusal")
	if !strings.Contains(gp.note, "Pop again") {
		t.Fatalf("note %q", gp.note)
	}
	if b, _ := os.ReadFile(main); string(b) != "mine\n" {
		t.Fatalf("main.asm %q", b)
	}
	if out := cli(t, prog, root, "stash", "list"); !strings.Contains(out, "away") {
		t.Fatal("the stash is gone")
	}
}
