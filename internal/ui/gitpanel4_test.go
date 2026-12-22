package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gitrepo"
	"pagezero/internal/ide"
)

// Nothing staged: the button says Commit All and the commit stages the
// tracked changes, not the untracked files.
func TestGitPanelCommitAll(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("; changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "new.asm"), []byte("; new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !s.gitCommitAll() {
		t.Fatalf("no Commit All: %+v", gp.st)
	}
	s.gitCommit() // no message yet
	if !gp.noteBad || len(cli(t, prog, root, "log", "--format=%s")) == 0 {
		t.Fatalf("note %q", gp.note)
	}
	gp.msg.SetText("all of it")
	s.gitCommit()
	h.gitReady(func() bool { return gp.msg.Text() == "" && h.gitIdle() }, "the commit")
	if got := cli(t, prog, root, "log", "--format=%s", "-n", "1"); got != "all of it\n" {
		t.Fatalf("log %q", got)
	}
	if got := cli(t, prog, root, "show", "--name-only", "--format=", "HEAD"); got != "main.asm\n" {
		t.Fatalf("committed %q", got)
	}
	h.refresh()
	if len(gp.st.Untracked) != 1 || s.gitCommitAll() {
		t.Fatalf("state after: %+v", gp.st)
	}
	// Only untracked files: nothing to commit.
	gp.msg.SetText("again")
	s.gitCommit()
	if !gp.noteBad || gp.note != s.tr.T("git_commit_nothing") {
		t.Fatalf("note %q", gp.note)
	}
}

// An open file with unsaved changes is saved before the commit, after one
// question whose default is Save and Commit.
func TestGitPanelCommitSavesOpenFiles(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	if !s.openPath(filepath.Join(root, "main.asm")) {
		t.Fatal("main.asm did not open")
	}
	s.ed.SetCaret(0)
	s.ed.InsertText("; edited\n")
	if !s.doc.Buf.Modified() {
		t.Fatal("the buffer is not modified")
	}
	if err := os.WriteFile(filepath.Join(root, "other.asm"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "other.asm") // something is staged: a plain commit
	h.refresh()
	gp.msg.SetText("with save")
	s.gitCommit()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "main.asm") {
		t.Fatal("no question about the unsaved file")
	}
	if s.modal.btns[s.modal.sel].label != s.tr.T("git_btn_save_commit") {
		t.Fatalf("default button %q", s.modal.btns[s.modal.sel].label)
	}
	// Cancel keeps everything as it was.
	s.answerModal(2)
	if !s.doc.Buf.Modified() || cli(t, prog, root, "log", "--format=%s", "-n", "1") != "first\n" {
		t.Fatal("cancel committed or saved")
	}
	s.gitCommit()
	h.frame()
	s.answerModal(0)
	h.gitReady(func() bool { return gp.msg.Text() == "" && h.gitIdle() }, "the commit")
	b, err := os.ReadFile(filepath.Join(root, "main.asm"))
	if err != nil || !strings.HasPrefix(string(b), "; edited\n") {
		t.Fatalf("file %q %v", b, err)
	}
	if s.doc.Buf.Modified() {
		t.Fatal("the buffer is still modified")
	}
}

// divergedRepo makes a clone whose branch and remote each have one commit.
// The commits touch the same file when conflict is set.
func divergedRepo(t *testing.T, prog string, conflict bool) string {
	t.Helper()
	root := gitProject(t)
	bare := t.TempDir()
	cli(t, prog, bare, "init", "-q", "--bare")
	cli(t, prog, root, "remote", "add", "origin", "file://"+filepath.ToSlash(bare))
	cli(t, prog, root, "push", "-q", "-u", "origin", "main")
	other := filepath.Join(t.TempDir(), "other")
	cli(t, prog, t.TempDir(), "clone", "-q", "file://"+filepath.ToSlash(bare), other)
	name := "x.asm"
	if conflict {
		name = "main.asm"
	}
	if err := os.WriteFile(filepath.Join(other, name), []byte("remote\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, other, "add", "-A")
	cli(t, prog, other, "commit", "-qm", "remote side")
	cli(t, prog, other, "push", "-q")
	name = "y.asm"
	if conflict {
		name = "main.asm"
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "local side")
	return root
}

func TestGitPanelDivergedPullOffersMergeAndRebase(t *testing.T) {
	for _, rebase := range []bool{false, true} {
		prog := gitEnvUI(t)
		root := divergedRepo(t, prog, false)
		h, cfg := gitWindow(t, root)
		s := h.s
		h.showGit(cfg, root)
		gp := &s.gp
		s.gitFetch()
		h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 1 && h.gitIdle() }, "fetch")
		// The header says "ahead 1, behind 1": the banner is there at once.
		if gp.st.Ahead < 1 || !gp.showDiverged() {
			t.Fatalf("no banner for ahead %d, behind %d", gp.st.Ahead, gp.st.Behind)
		}
		s.gitPull()
		h.gitReady(func() bool { return gp.noteBad && h.gitIdle() }, "the refusal")
		if !gp.diverged || !gp.showDiverged() || gp.note != s.tr.T("git_err_diverged") {
			t.Fatalf("diverged %v note %q", gp.diverged, gp.note)
		}
		if rebase {
			s.gitPullRebase()
		} else {
			s.gitPullMerge()
		}
		h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 0 && gp.st.Ahead >= 1 && h.gitIdle() }, "the pull")
		if gp.diverged || gp.showDiverged() {
			t.Fatal("banner after the pull")
		}
		merges := cli(t, prog, root, "log", "--merges", "--format=%s")
		if rebase == (merges != "") {
			t.Fatalf("rebase=%v merges %q", rebase, merges)
		}
		for _, f := range []string{"x.asm", "y.asm"} {
			if _, err := os.Stat(filepath.Join(root, f)); err != nil {
				t.Fatalf("rebase=%v: %v", rebase, err)
			}
		}
	}
}

func TestGitPanelDivergedPullConflictsSayWhatToDo(t *testing.T) {
	for _, rebase := range []bool{false, true} {
		prog := gitEnvUI(t)
		root := divergedRepo(t, prog, true)
		h, cfg := gitWindow(t, root)
		s := h.s
		h.showGit(cfg, root)
		gp := &s.gp
		s.gitFetch()
		h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 1 && h.gitIdle() }, "fetch")
		s.gitPull()
		h.gitReady(func() bool { return gp.diverged && h.gitIdle() }, "the refusal")
		if rebase {
			s.gitPullRebase()
		} else {
			s.gitPullMerge()
		}
		h.gitReady(func() bool { return gp.st != nil && gp.st.Operation != "" && h.gitIdle() }, "the conflict")
		if !gp.noteBad || !strings.Contains(gp.note, "conflicts in 1 file") {
			t.Fatalf("rebase=%v note %q", rebase, gp.note)
		}
		if gp.showDiverged() || len(gp.st.Conflicted) != 1 {
			t.Fatalf("banner %v, conflicts %d", gp.showDiverged(), len(gp.st.Conflicted))
		}
		// Abort puts everything back.
		s.disp.Do(ide.CmdGitAbort)
		h.frame()
		s.answerModal(0)
		h.gitReady(func() bool { return gp.st != nil && gp.st.Operation == "" && h.gitIdle() }, "the abort")
	}
}

func TestGitPanelRejectedPushOffersMergeAndRebase(t *testing.T) {
	for _, rebase := range []bool{false, true} {
		prog := gitEnvUI(t)
		root := divergedRepo(t, prog, false)
		h, cfg := gitWindow(t, root)
		s := h.s
		h.showGit(cfg, root)
		gp := &s.gp
		s.gitPush()
		h.gitReady(func() bool { return gp.noteBad && gp.st != nil && gp.st.Behind == 1 && h.gitIdle() }, "the refusal")
		if !gp.diverged || !gp.showDiverged() || gp.note != s.tr.T("git_err_push_behind") {
			t.Fatalf("diverged %v behind %v note %q", gp.diverged, gp.st != nil && gp.st.Behind > 0, gp.note)
		}
		if rebase {
			s.gitPullRebase()
		} else {
			s.gitPullMerge()
		}
		h.gitReady(func() bool { return gp.st != nil && gp.st.Behind == 0 && gp.st.Ahead >= 1 && h.gitIdle() }, "the pull")
		s.gitPush()
		h.gitReady(func() bool { return gp.st != nil && gp.st.Ahead == 0 && h.gitIdle() }, "the push")
		if gp.diverged || gp.noteBad {
			t.Fatalf("diverged %v note %q", gp.diverged, gp.note)
		}
	}
}

// Only unsaved edits (git sees no change): the question comes before the
// "nothing is staged" exit, and after the save the commit stages the file.
func TestGitPanelCommitOfOnlyUnsavedEdits(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	// Nothing changed anywhere: the plain refusal.
	gp.msg.SetText("nothing")
	s.gitCommit()
	if !gp.noteBad || gp.note != s.tr.T("git_commit_nothing") || s.modal != nil {
		t.Fatalf("note %q modal %v", gp.note, s.modal)
	}

	if !s.openPath(filepath.Join(root, "main.asm")) {
		t.Fatal("main.asm did not open")
	}
	s.ed.SetCaret(0)
	s.ed.InsertText("; edited\n")
	h.refresh()
	if len(gp.st.Unstaged) != 0 || len(gp.st.Staged) != 0 {
		t.Fatalf("git sees a change: %+v", gp.st)
	}
	gp.msg.SetText("unsaved only")
	s.gitCommit()
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "main.asm") {
		t.Fatalf("no question about the unsaved file (note %q)", gp.note)
	}
	s.answerModal(0)
	h.gitReady(func() bool { return gp.msg.Text() == "" && h.gitIdle() }, "the commit")
	if got := cli(t, prog, root, "show", "--name-only", "--format=%s", "HEAD"); got != "unsaved only\n\nmain.asm\n" {
		t.Fatalf("committed %q", got)
	}
}

// A commit that leaves the branch ahead offers Push; the header follows.
func TestGitPanelCommitOffersPush(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	bare := t.TempDir()
	cli(t, prog, bare, "init", "-q", "--bare")
	cli(t, prog, root, "remote", "add", "origin", "file://"+filepath.ToSlash(bare))
	cli(t, prog, root, "push", "-q", "-u", "origin", "main")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("; changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	gp.msg.SetText("ahead")
	s.gitCommit()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Ahead == 1 && h.gitIdle() }, "the header ahead 1")
	if !strings.Contains(s.gitBranchInfo(), "ahead 1") {
		t.Fatalf("info %q", s.gitBranchInfo())
	}
	var push func()
	for _, tt := range s.toasts.list {
		for _, a := range tt.acts {
			if a.label == s.tr.T("git_btn_push") {
				push = a.act
			}
		}
	}
	if push == nil {
		t.Fatal("no Push action in a toast")
	}
	push()
	h.gitReady(func() bool { return gp.st != nil && gp.st.Ahead == 0 && h.gitIdle() }, "the header after the push")
}

func TestGitPanelDeleteGreyForCurrentAndRemote(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "topic")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	s.disp.Do(ide.CmdGitBranches)
	h.gitReady(func() bool { h.frame(); return len(gp.branches) == 2 && !gp.dirty && h.gitIdle() }, "the branches")
	for i, b := range gp.branches {
		gp.bsel = i
		if want := !b.Current && !b.Remote; s.gitCanDeleteBranch() != want {
			t.Fatalf("%s: deletable %v", b.Name, !want)
		}
	}
	gp.branches = append(gp.branches, gitrepo.Branch{Name: "origin/x", Remote: true})
	gp.bsel = len(gp.branches) - 1
	if s.gitCanDeleteBranch() {
		t.Fatal("a remote branch is deletable")
	}
}

func TestGitHistorySplitShowsFilesAndDiff(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("nop\nrts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "extra.asm"), []byte("brk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-m", "second")
	h.refresh()
	gp := &s.gp
	s.disp.Do(ide.CmdGitHistory)
	h.gitReady(func() bool { return len(gp.commits) == 2 }, "the history")
	h.frame()
	h.gitReady(func() bool { return gp.hd.d != nil && h.gitIdle() }, "the commit files")
	hd := &gp.hd
	if len(hd.d.Files) != 2 || hd.sel != 1 || hd.hash != gp.commits[0].Hash {
		t.Fatalf("detail files %d sel %d", len(hd.d.Files), hd.sel)
	}
	if j, _ := gp.w.Busy(); j != nil {
		t.Error("the panel shows busy for the detail read")
	}
	h.frame() // draws the three columns
	if hd.filesX <= 0 || hd.diffX <= hd.filesX {
		t.Errorf("columns %d %d", hd.filesX, hd.diffX)
	}
	// Tab walks the entries; entry 0 is the message, a file shows its diff.
	s.gitTabOutside(true)
	if hd.sel != 0 || len(hd.lines()) == 0 || !strings.Contains(hd.lines()[0], "commit") {
		t.Fatalf("sel %d lines %q", hd.sel, hd.lines())
	}
	s.gitTabOutside(false)
	joined := strings.Join(hd.lines(), "\n")
	if !strings.Contains(joined, "@@") {
		t.Errorf("file diff %q", joined)
	}
	// Another commit loads its own files; the same one is read once.
	gp.csel = 1
	h.frame()
	h.gitReady(func() bool { return hd.hash == gp.commits[1].Hash && hd.d != nil }, "the first commit files")
	if len(hd.d.Files) != 2 || hd.d.Files[0].Status != 'A' {
		t.Errorf("first commit files %+v", hd.d.Files)
	}
	// The file diff opens in a tab of its own.
	tabs := s.totalTabs()
	s.gitOpenHistFile()
	if s.totalTabs() != tabs+1 || !strings.Contains(string(s.cur.doc.Buf.Bytes()), "@@") {
		t.Error("the file diff did not open")
	}
	// The wheel scrolls the diff only over its column.
	hd.sel, hd.dtop = 0, 0
	long := make([]string, 50)
	hd.d.Head = long
	if !s.gitHistWheel(hd.diffX+5, 3) || hd.dtop != 3 {
		t.Errorf("wheel over the diff: top %d", hd.dtop)
	}
	if s.gitHistWheel(2, 3) {
		t.Error("wheel over the commits was taken")
	}
	// Sideways scrolling works over the diff only and never goes negative.
	if !s.gitHistWheelX(hd.diffX+5, 4) || hd.dleft != 4 {
		t.Errorf("sideways over the diff: %d", hd.dleft)
	}
	if s.gitHistWheelX(2, 4) || hd.dleft != 4 {
		t.Error("sideways over the commits was taken")
	}
	hd.scrollDiffX(-100)
	if hd.dleft != 0 {
		t.Errorf("left of the start: %d", hd.dleft)
	}
	if diffCut("+añb", 3) != "b" || diffCut("abc", 9) != "" || diffCut("abc", 0) != "abc" {
		t.Error("diffCut")
	}
}

// Commit and Push makes the commit and pushes it in the one step.
func TestGitPanelCommitAndPush(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	bare := t.TempDir()
	cli(t, prog, bare, "init", "-q", "--bare")
	cli(t, prog, root, "remote", "add", "origin", "file://"+filepath.ToSlash(bare))
	cli(t, prog, root, "push", "-q", "-u", "origin", "main")
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp

	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("; changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	gp.msg.SetText("one step")
	s.gitCommitPush()
	h.gitReady(func() bool {
		return gp.st != nil && gp.st.Ahead == 0 && gp.msg.Text() == "" && h.gitIdle() &&
			cli(t, prog, bare, "log", "-1", "--format=%s", "main") == "one step\n"
	}, "the commit pushed")
}

func TestAmendedPushRefusalSaysForcePush(t *testing.T) {
	s := &state{tr: mustTr(t, "en")}
	got := s.gitErrText(&gitrepo.Error{Kind: gitrepo.KindOther, Reason: "behind", Msg: amendedPushMsg})
	if got != s.tr.T("git_err_push_amended") {
		t.Fatalf("got %q", got)
	}
	plain := s.gitErrText(&gitrepo.Error{Kind: gitrepo.KindOther, Reason: "behind", Msg: "x"})
	if plain != s.tr.T("git_err_push_behind") {
		t.Fatalf("plain %q", plain)
	}
}

func TestGenericGitFailureIsTranslatedWithQuotedDetail(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		s := &state{tr: mustTr(t, lang)}
		raw := "error: patch failed: f.txt:1"
		for _, op := range []string{"apply", "commit"} {
			got := s.gitErrText(&gitrepo.Error{Op: op, Kind: gitrepo.KindOther, Code: 1, Msg: raw})
			if !strings.Contains(got, raw) || got == raw || strings.HasPrefix(got, "error:") {
				t.Errorf("%s %s: %q", lang, op, got)
			}
		}
	}
}
