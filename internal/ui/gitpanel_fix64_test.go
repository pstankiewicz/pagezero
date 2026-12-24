package ui

import (
	"strings"
	"testing"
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
