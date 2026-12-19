package ui

import (
	"os"
	"pagezero/internal/localhist"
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

// A stash whose untracked files exist in the tree again is not started:
// git would apply the tracked part first and then refuse.
func TestStashApplyPopRefuseBeforeGitOnUntrackedClash(t *testing.T) {
	for _, op := range []string{"apply", "pop"} {
		t.Run(op, func(t *testing.T) {
			prog := gitEnvUI(t)
			root := gitProject(t)
			main := filepath.Join(root, "main.asm")
			orig, _ := os.ReadFile(main)
			if err := os.WriteFile(main, []byte("stashed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, n := range []string{"ut.asm", "ut2.asm"} {
				if err := os.WriteFile(filepath.Join(root, n), []byte("brk\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cli(t, prog, root, "stash", "push", "-u", "-m", "away")
			h, cfg := gitWindow(t, root)
			s := h.s
			h.showGit(cfg, root)
			gp := &s.gp
			gp.setTab(gitTabStash)
			h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 1 }, "stashes")
			if err := os.WriteFile(filepath.Join(root, "ut.asm"), []byte("mine\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			s.gitStashOp(op)
			h.gitReady(func() bool { h.frame(); return strings.Contains(gp.note, "ut.asm") && h.gitIdle() }, "the note")
			if s.modal != nil || !gp.noteBad || strings.Contains(gp.note, "ut2.asm") || !strings.Contains(gp.note, "Nothing was changed") {
				t.Fatalf("modal %v, note %q", s.modal, gp.note)
			}
			if b, _ := os.ReadFile(main); string(b) != string(orig) {
				t.Fatalf("main.asm %q: the tracked part was applied", b)
			}
			if b, _ := os.ReadFile(filepath.Join(root, "ut.asm")); string(b) != "mine\n" {
				t.Fatalf("ut.asm %q", b)
			}
			if out := cli(t, prog, root, "stash", "list"); !strings.Contains(out, "away") {
				t.Fatal("the stash is gone")
			}
		})
	}
}

// Discard says when no copy of a big file can be kept.
func TestGitDiscardQuestionSaysNoCopyOfBigFile(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	big := make([]byte, localhist.MaxFileBytes+1)
	if err := os.WriteFile(filepath.Join(root, "big.d64"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "small.spr"), []byte("a\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for _, c := range []struct {
		path string
		want bool
	}{{"big.d64", true}, {"small.spr", false}} {
		var row gitRow
		for _, r := range s.gp.rows {
			if !r.header && r.e.Path == c.path {
				row = r
			}
		}
		if row.e.Path == "" {
			t.Fatalf("no row for %s", c.path)
		}
		s.gitDiscard(row)
		h.frame()
		if s.modal == nil || strings.Contains(s.modal.msg, "no copy of it is kept") != c.want {
			t.Fatalf("%s: modal %+v", c.path, s.modal)
		}
		s.cancelModal()
		h.frame()
	}
}
