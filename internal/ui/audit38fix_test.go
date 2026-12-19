package ui

import (
	"os"
	"os/exec"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/gitrepo"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// conflictRepo makes a conflict on main.asm for op ("merge", "rebase",
// "cherry-pick"), resolves it by hand and stages it, and adds a binary file
// that is staged too. It returns the hand-resolved text.
func conflictRepo(t *testing.T, prog, root, op string) string {
	t.Helper()
	main := filepath.Join(root, "main.asm")
	cli(t, prog, root, "checkout", "-q", "-b", "side")
	if err := os.WriteFile(main, []byte("side\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "commit", "-qam", "side")
	cli(t, prog, root, "checkout", "-q", "main")
	if err := os.WriteFile(main, []byte("mainline\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "commit", "-qam", "mainline")
	switch op {
	case "merge":
		runExpectFail(prog, root, "merge", "side")
	case "rebase":
		cli(t, prog, root, "checkout", "-q", "side")
		runExpectFail(prog, root, "rebase", "main")
	case "cherry-pick":
		runExpectFail(prog, root, "cherry-pick", "side")
	}
	const mine = "resolved by hand, a lot of work\n"
	if err := os.WriteFile(main, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.spr"), []byte("a\x00b\x01"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "main.asm", "b.spr")
	return mine
}

// runExpectFail runs git and ignores its failure (a conflict stops it).
func runExpectFail(prog, root string, args ...string) {
	_ = exec.Command(prog, append([]string{"-C", root}, args...)...).Run()
}

func TestGitAbortKeepsCopiesAndNamesTheLoss(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			prog := gitEnvUI(t)
			root := gitProject(t)
			cli(t, prog, root, "branch", "-M", "main")
			mine := conflictRepo(t, prog, root, op)
			h, cfg := gitWindow(t, root)
			s := h.s
			h.showGit(cfg, root)
			h.gitReady(func() bool { h.frame(); return s.gp.st != nil && s.gp.st.Operation == op }, "the operation")
			s.gitAbort()
			h.frame()
			if s.modal == nil {
				t.Fatal("no question")
			}
			m := s.modal.msg
			if !strings.Contains(m, "2 files with resolved or staged changes") || !strings.Contains(m, "local history") {
				t.Fatalf("question %q", m)
			}
			s.answerModal(0)
			h.gitReady(func() bool {
				h.frame()
				b, _ := os.ReadFile(filepath.Join(root, "main.asm"))
				return string(b) != mine && h.gitIdle()
			}, "the abort")
			s.histStore().Wait()
			for _, f := range []string{"main.asm", "b.spr"} {
				abs := filepath.Join(root, f)
				if vs := s.histStore().Versions(s.histKey(abs)); len(vs) == 0 {
					t.Fatalf("no local history copy of %s", f)
				}
			}
			key := s.histKey(filepath.Join(root, "main.asm"))
			found := false
			for _, v := range s.histStore().Versions(key) {
				if got, err := s.histStore().Content(key, v); err == nil && string(got) == mine {
					found = true
				}
			}
			if !found {
				t.Fatal("the hand-resolved text is not among the copies")
			}
		})
	}
}

func TestGitAbortQuestionNamesOperationInWords(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "-M", "main")
	conflictRepo(t, prog, root, "cherry-pick")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	h.gitReady(func() bool { h.frame(); return s.gp.st != nil && s.gp.st.Operation == "cherry-pick" }, "the operation")
	s.gitAbort()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "cherry-pick") {
		t.Fatalf("modal %+v", s.modal)
	}
}

func stashWindow(t *testing.T, root string) (*harness, *gitPanel) {
	t.Helper()
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	gp.setTab(gitTabStash)
	h.gitReady(func() bool { h.frame(); return len(gp.stashes) == 1 }, "stashes")
	return h, gp
}

// A stash that merges with conflicts says so, names the files and the next
// step, and never claims git refused.
func TestStashApplyPopConflictNote(t *testing.T) {
	for _, op := range []string{"apply", "pop"} {
		t.Run(op, func(t *testing.T) {
			prog := gitEnvUI(t)
			root := gitProject(t)
			main := filepath.Join(root, "main.asm")
			if err := os.WriteFile(main, []byte("stashed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cli(t, prog, root, "stash", "push", "-u", "-m", "away")
			if err := os.WriteFile(main, []byte("other\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cli(t, prog, root, "commit", "-qam", "other")
			h, gp := stashWindow(t, root)
			h.s.gitStashOp(op)
			h.gitReady(func() bool { h.frame(); return strings.Contains(gp.note, "conflict") && h.gitIdle() }, "the note")
			if h.s.modal != nil || strings.Contains(gp.note, "refused") || strings.Contains(gp.note, "Move or delete") ||
				!strings.Contains(gp.note, "main.asm") || !strings.Contains(gp.note, "Conflicts group") || !strings.Contains(gp.note, "stash is kept") {
				t.Fatalf("modal %v, note %q", h.s.modal, gp.note)
			}
			if out := cli(t, prog, root, "stash", "list"); !strings.Contains(out, "away") {
				t.Fatal("the stash is gone")
			}
		})
	}
}

// A file where the stash needs a folder is found before git starts.
func TestStashClashFileWhereFolderIsNeeded(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	if err := os.MkdirAll(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "b.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "stash", "push", "-u", "-m", "away")
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, gp := stashWindow(t, root)
	h.s.gitStashOp("apply")
	h.gitReady(func() bool { h.frame(); return strings.Contains(gp.note, "Nothing was changed") && h.gitIdle() }, "the note")
	if !strings.Contains(gp.note, " a.") && !strings.Contains(gp.note, ": a.") {
		t.Fatalf("note %q", gp.note)
	}
}

// git's own refusal for a file where a folder is needed gets the localised
// note with a next step.
func TestStashRefusalCannotCreateDirectory(t *testing.T) {
	err := stashRefusal(&gitrepo.Error{Op: "stash", Code: 1, Msg: "fatal: cannot create directory at 'a': File exists\nerror: could not restore untracked files from stash"}, "apply")
	h := newHarnessOpts(t, Options{})
	got := h.s.gitErrText(err)
	if !strings.Contains(got, "a") || !strings.Contains(got, "Apply again") || strings.Contains(got, "fatal:") {
		t.Fatalf("text %q", got)
	}
}

// A stash with too many names to check asks first, Cancel by default.
func TestStashTooLargeToCheckAsks(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	long := strings.Repeat("n", 100)
	for i := 0; i < 2800; i++ {
		if err := os.WriteFile(filepath.Join(root, long+strconv.Itoa(i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cli(t, prog, root, "stash", "push", "-u", "-m", "away")
	h, gp := stashWindow(t, root)
	h.s.gitStashOp("apply")
	h.gitReady(func() bool { h.frame(); return h.s.modal != nil }, "the question")
	m := h.s.modal
	if m.title != h.s.tr.T("git_stash_toolarge_title") || !m.btns[m.sel].cancel {
		t.Fatalf("modal %+v", m)
	}
	h.s.cancelModal()
	h.frame()
	if gp.note != "" && strings.Contains(gp.note, "applied") {
		t.Fatalf("note %q", gp.note)
	}
	if _, err := os.Stat(filepath.Join(root, long+"0")); err == nil {
		t.Fatal("applied after Cancel")
	}
}

// Edit > Undo and Redo follow the keyboard: the code editor undoes the code
// even with the Effects panel up, and the Effects editor undoes its own.
func TestEditUndoFollowsFocusWithEffectsUp(t *testing.T) {
	h, _ := saveRig(t)
	s := h.s
	od := s.cur
	if od == nil {
		t.Skip("no code tab")
	}
	if _, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	s.openMusic(musicTabSFX)
	h.frame()
	h.frame()
	f := &s.mus.sfx
	if f.bank == nil {
		t.Skip("no effects bank")
	}
	// The Effects editor has the keyboard and no history: Undo is off.
	if s.undoTarget() != undoEffects || s.canStep(false) {
		t.Fatalf("effects focus: target %d canStep %v", s.undoTarget(), s.canStep(false))
	}
	s.sfxTrack(func() { f.bank.Effects[0].Volume = 3; s.sfxChanged() })
	if !s.canStep(false) {
		t.Fatal("effects have history, Undo must be on")
	}
	// The code editor takes the keyboard back: Undo is the code's.
	s.focus = true
	h.frame()
	h.frame()
	if s.undoTarget() != undoCode {
		t.Fatalf("code focus: target %d", s.undoTarget())
	}
	before := od.doc.Buf.UndoLen()
	s.editStep(false)
	h.frame()
	if od.doc.Buf.UndoLen() != before-1 || len(f.undo) != 1 {
		t.Fatalf("code undo %d -> %d, effects undo %d", before, od.doc.Buf.UndoLen(), len(f.undo))
	}
	if s.canStep(false) == (od.doc.Buf.UndoLen() == 0) {
		t.Fatal("the Undo state is not the code's")
	}
}

// Showing a hex tab, or giving it the keyboard, takes Edit > Undo away from
// the Effects editor.
func TestEditUndoLeavesEffectsForAHexTab(t *testing.T) {
	h, root := saveRig(t)
	s := h.s
	s.openMusic(musicTabSFX)
	h.frame()
	h.frame()
	if s.mus.sfx.bank == nil {
		t.Skip("no effects bank")
	}
	if s.undoTarget() != undoEffects {
		t.Fatalf("effects focus: target %d", s.undoTarget())
	}
	bin := filepath.Join(root, "blob.bin")
	if err := os.WriteFile(bin, []byte{1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}
	if !s.openBin(bin, false) {
		t.Fatal("openBin failed")
	}
	h.frame()
	h.frame()
	if got := s.undoTarget(); got != undoCode {
		t.Fatalf("hex tab shown: target %d, want code", got)
	}
}

// The Abort question does not promise copies when the local history is off.
func TestGitAbortQuestionHistoryOffPromisesNoCopies(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "-M", "main")
	conflictRepo(t, prog, root, "merge")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	h.gitReady(func() bool { h.frame(); return s.gp.st != nil && s.gp.st.Operation == "merge" }, "the operation")
	s.lh.off = true
	s.gitAbort()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "history is off") || strings.Contains(s.modal.msg, "Their copies") {
		t.Fatalf("question %v", s.modal)
	}
}
