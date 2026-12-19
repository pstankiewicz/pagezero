package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A rebase of two conflicting commits, stopped on the second: the Abort
// question names the commit already replayed and says its resolution stays
// in the reflog only. The first stop has nothing replayed yet.
func TestGitAbortRebaseNamesReplayedCommits(t *testing.T) {
	prog := gitEnvUI(t)
	root := gitProject(t)
	cli(t, prog, root, "branch", "-M", "main")
	main := filepath.Join(root, "main.asm")
	write := func(s string) {
		if err := os.WriteFile(main, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cli(t, prog, root, "checkout", "-q", "-b", "side")
	write("side1\n")
	cli(t, prog, root, "commit", "-qam", "side one")
	write("side2\n")
	cli(t, prog, root, "commit", "-qam", "side two")
	cli(t, prog, root, "checkout", "-q", "main")
	write("mainline\n")
	cli(t, prog, root, "commit", "-qam", "mainline")
	cli(t, prog, root, "checkout", "-q", "side")
	runExpectFail(prog, root, "rebase", "main")

	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	h.gitReady(func() bool { h.frame(); return s.gp.st != nil && s.gp.st.Operation == "rebase" }, "the rebase")
	if s.gp.st.Replayed != 0 {
		t.Fatalf("replayed %d at the first stop", s.gp.st.Replayed)
	}
	s.gitAbort()
	h.frame()
	if s.modal == nil || strings.Contains(s.modal.msg, "replayed") {
		t.Fatalf("question at the first stop: %+v", s.modal)
	}
	s.modal = nil

	// Resolve the first commit by hand and continue; the second conflicts.
	write("RESOLVED ONE by hand\n")
	cli(t, prog, root, "add", "main.asm")
	cmd := exec.Command(prog, "-C", root, "rebase", "--continue")
	cmd.Env = append(os.Environ(), "GIT_EDITOR=true")
	_ = cmd.Run()
	write("RESOLVED TWO by hand\n")
	cli(t, prog, root, "add", "main.asm")
	h.gitReady(func() bool {
		s.gitRefresh()
		h.frame()
		return s.gp.st != nil && s.gp.st.Operation == "rebase" && s.gp.st.Replayed == 1
	}, "the second stop")
	s.gitAbort()
	h.frame()
	if s.modal == nil {
		t.Fatal("no question")
	}
	m := s.modal.msg
	if !strings.Contains(m, "1 already replayed commit will be dropped") || !strings.Contains(m, "reflog") {
		t.Fatalf("question %q", m)
	}
}
