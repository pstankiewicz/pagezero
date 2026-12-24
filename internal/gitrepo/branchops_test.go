package gitrepo

import (
	"context"
	"strings"
	"testing"
)

func headSubject(t *testing.T, c *Client) string {
	t.Helper()
	res, err := c.Run(context.Background(), RunOpts{ReadOnly: true}, "log", "-1", "--format=%s")
	must(t, err)
	return strings.TrimSpace(string(res.Stdout))
}

func branchNames(t *testing.T, c *Client) map[string]bool {
	t.Helper()
	bs, err := c.Branches(context.Background())
	must(t, err)
	m := map[string]bool{}
	for _, b := range bs {
		m[b.Name] = true
	}
	return m
}

func TestRenameBranch(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "side"))
	must(t, c.SwitchBranch(ctx, "main", false))

	must(t, c.RenameBranch(ctx, "side", "wide"))
	if n := branchNames(t, c); n["side"] || !n["wide"] {
		t.Fatalf("branches %v", n)
	}
	// The current branch can be renamed too.
	must(t, c.RenameBranch(ctx, "main", "trunk"))
	st, err := c.Status(ctx)
	must(t, err)
	if st.Branch != "trunk" {
		t.Fatalf("current branch %q", st.Branch)
	}
	// A name in use, a bad name and an option-like name are refused.
	if err := c.RenameBranch(ctx, "wide", "trunk"); err == nil {
		t.Fatal("renamed onto an existing branch")
	}
	for _, bad := range []string{"", "a b", "-x", "a..b", "x.lock"} {
		if err := c.RenameBranch(ctx, "wide", bad); !IsKind(err, KindUsage) {
			t.Errorf("new name %q: %v", bad, err)
		}
		if err := c.RenameBranch(ctx, bad, "ok"); !IsKind(err, KindUsage) {
			t.Errorf("old name %q: %v", bad, err)
		}
	}
	if !branchNames(t, c)["wide"] {
		t.Fatal("a refused rename changed the branch")
	}
}

func TestCreateBranchFrom(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateTag(ctx, "v1", ""))
	commitFile(t, c, "two.asm", "2\n", "second")
	must(t, c.CreateBranch(ctx, "side"))
	commitFile(t, c, "three.asm", "3\n", "third")
	must(t, c.SwitchBranch(ctx, "main", false))

	// From a tag, without switching: the branch is at the tagged commit.
	must(t, c.CreateBranchFrom(ctx, "from-tag", StartTag, "v1", false))
	if st, _ := c.Status(ctx); st.Branch != "main" {
		t.Fatalf("switched to %q", st.Branch)
	}
	must(t, c.SwitchBranch(ctx, "from-tag", false))
	if got := headSubject(t, c); got != "first" {
		t.Fatalf("from-tag at %q", got)
	}
	// From a branch, switching.
	must(t, c.CreateBranchFrom(ctx, "from-side", StartBranch, "side", true))
	if st, _ := c.Status(ctx); st.Branch != "from-side" {
		t.Fatalf("not on the new branch: %q", st.Branch)
	}
	if got := headSubject(t, c); got != "third" {
		t.Fatalf("from-side at %q", got)
	}
	// Errors: a name in use, a missing start, bad names.
	if err := c.CreateBranchFrom(ctx, "side", StartTag, "v1", false); err == nil {
		t.Fatal("created over an existing branch")
	}
	if err := c.CreateBranchFrom(ctx, "x", StartTag, "nope", false); err == nil {
		t.Fatal("created from a missing tag")
	}
	if err := c.CreateBranchFrom(ctx, "-x", StartTag, "v1", false); !IsKind(err, KindUsage) {
		t.Fatalf("option-like name: %v", err)
	}
	if err := c.CreateBranchFrom(ctx, "x", StartTag, "--all", false); !IsKind(err, KindUsage) {
		t.Fatalf("option-like start: %v", err)
	}
}

func TestCheckoutTag(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateTag(ctx, "v1", "release"))
	commitFile(t, c, "main.asm", "lda #1\n", "second")

	// Local changes that the checkout would lose: refused, nothing changes.
	write(t, c.Root, "main.asm", "mine\n")
	if err := c.CheckoutTag(ctx, "v1"); err == nil {
		t.Fatal("dirty tree was not refused")
	}
	if st, _ := c.Status(ctx); st.Detached || st.Branch != "main" {
		t.Fatalf("status after refusal %+v", st)
	}
	must(t, c.Discard(ctx, []string{"main.asm"}))

	must(t, c.CheckoutTag(ctx, "v1"))
	st, err := c.Status(ctx)
	must(t, err)
	if !st.Detached {
		t.Fatalf("not detached: %+v", st)
	}
	if got := headSubject(t, c); got != "first" {
		t.Fatalf("at %q", got)
	}
	must(t, c.SwitchBranch(ctx, "main", false))
	if err := c.CheckoutTag(ctx, "-x"); !IsKind(err, KindUsage) {
		t.Fatalf("option-like tag: %v", err)
	}
}
