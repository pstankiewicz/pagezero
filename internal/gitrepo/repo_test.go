package gitrepo

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// gitQuietConfig writes a global git config that switches off the automatic
// gc and maintenance a commit may start in the background: it can still be
// writing under .git/objects when the test ends and t.TempDir is removed
// ("directory not empty").
func gitQuietConfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(p, []byte("[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// gitEnv isolates the tests from the configuration of the machine they run
// on: no global or system config (no credential helper, no signing), a fixed
// identity and a fixed first branch name.
func gitEnv(t *testing.T) string {
	t.Helper()
	prog, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": gitQuietConfig(t), "GIT_CONFIG_SYSTEM": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Tester", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "Tester", "GIT_COMMITTER_EMAIL": "t@example.com",
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "init.defaultBranch", "GIT_CONFIG_VALUE_0": "main",
		"GIT_ASKPASS": "", "SSH_ASKPASS": "", "GIT_TERMINAL_PROMPT": "1", // the runner must override this one
	} {
		t.Setenv(k, v)
	}
	return prog
}

func realDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if r, err := filepath.EvalSymlinks(d); err == nil {
		d = r
	}
	return d
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// newRepo makes a repository with one commit.
func newRepo(t *testing.T, prog string) *Client {
	t.Helper()
	dir := realDir(t)
	ctx := context.Background()
	must(t, Init(ctx, prog, dir))
	write(t, dir, "main.asm", "lda #0\n")
	write(t, dir, "src/a b.asm", "nop\n")
	c, err := Open(ctx, prog, dir)
	must(t, err)
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "first", false))
	return c
}

func TestStatusStageCommitDiscard(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	dir := realDir(t)
	must(t, Init(ctx, prog, dir))
	c, err := Open(ctx, prog, dir)
	must(t, err)

	// A new repository: initial, nothing changed.
	st, err := c.Status(ctx)
	must(t, err)
	if !st.Initial || st.Branch != "main" || !st.Clean() {
		t.Fatalf("fresh: %+v", st)
	}
	write(t, dir, "main.asm", "lda #0\n")
	write(t, dir, "src/a b.asm", "nop\n")
	st, err = c.Status(ctx)
	must(t, err)
	if len(st.Untracked) != 2 || st.Untracked[1].Path != "src/a b.asm" {
		t.Fatalf("untracked: %+v", st.Untracked)
	}

	// Stage one, unstage it (no commit yet), stage all.
	must(t, c.Stage(ctx, []string{"src/a b.asm"}))
	st, _ = c.Status(ctx)
	if len(st.Staged) != 1 || st.Staged[0].Code != 'A' || len(st.Untracked) != 1 {
		t.Fatalf("after stage: %+v", st)
	}
	must(t, c.Unstage(ctx, []string{"src/a b.asm"}, st.Initial))
	st, _ = c.Status(ctx)
	if len(st.Staged) != 0 || len(st.Untracked) != 2 {
		t.Fatalf("after unstage: %+v", st)
	}
	must(t, c.StageAll(ctx))
	must(t, c.UnstageAll(ctx, true))
	st, _ = c.Status(ctx)
	if len(st.Staged) != 0 || len(st.Untracked) != 2 {
		t.Fatalf("after unstage all: %+v", st)
	}
	must(t, c.StageAll(ctx))

	// Commit: an empty message is refused, a real one works.
	if err := c.Commit(ctx, "  ", false); !IsKind(err, KindUsage) {
		t.Fatalf("empty message: %v", err)
	}
	must(t, c.Commit(ctx, "first commit\n\nbody line", false))
	st, _ = c.Status(ctx)
	if !st.Clean() || st.Initial || st.OID == "" {
		t.Fatalf("after commit: %+v", st)
	}
	log, err := c.Log(ctx, 0, 10)
	must(t, err)
	if len(log) != 1 || log[0].Subject != "first commit" || log[0].Author != "Tester" {
		t.Fatalf("log: %+v", log)
	}

	// Modify: unstaged; the diff shows it; discard restores it.
	write(t, dir, "main.asm", "lda #1\n")
	st, _ = c.Status(ctx)
	if len(st.Unstaged) != 1 || st.Unstaged[0].Code != 'M' {
		t.Fatalf("modified: %+v", st)
	}
	diff, trunc, err := c.Diff(ctx, []string{"main.asm"}, false)
	must(t, err)
	if trunc || !strings.Contains(diff, "-lda #0") || !strings.Contains(diff, "+lda #1") {
		t.Fatalf("diff:\n%s", diff)
	}
	must(t, c.Stage(ctx, []string{"main.asm"}))
	diff, _, err = c.Diff(ctx, []string{"main.asm"}, true)
	must(t, err)
	if !strings.Contains(diff, "+lda #1") {
		t.Fatalf("staged diff:\n%s", diff)
	}
	must(t, c.Unstage(ctx, []string{"main.asm"}, false))
	must(t, c.Discard(ctx, []string{"main.asm"}))
	b, _ := os.ReadFile(filepath.Join(dir, "main.asm"))
	if string(b) != "lda #0\n" {
		t.Fatalf("discard left %q", b)
	}

	// An untracked file: the diff is synthesised, discard deletes it.
	write(t, dir, "new.asm", "rts\r\nnop\r\n")
	d, err := c.DiffUntracked("new.asm")
	must(t, err)
	if !strings.Contains(d, "+rts\n+nop\n") || !strings.Contains(d, "@@ -0,0 +1,2 @@") {
		t.Fatalf("untracked diff:\n%s", d)
	}
	must(t, c.DiscardUntracked(ctx, []string{"new.asm"}))
	if _, err := os.Stat(filepath.Join(dir, "new.asm")); err == nil {
		t.Fatal("untracked file still there")
	}

	// Amend replaces the last commit; an empty message keeps the old one.
	write(t, dir, "more.asm", "x\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "", true))
	must(t, c.Commit(ctx, "renamed commit", true))
	log, _ = c.Log(ctx, 0, 10)
	if len(log) != 1 || log[0].Subject != "renamed commit" {
		t.Fatalf("after amend: %+v", log)
	}
	out, _, err := c.Show(ctx, log[0].Hash)
	must(t, err)
	if !strings.Contains(out, "renamed commit") || !strings.Contains(out, "more.asm") {
		t.Fatalf("show:\n%s", out)
	}
}

func TestOptionLikeInputIsRefused(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	for _, f := range []func() error{
		func() error { return c.SwitchBranch(ctx, "--detach", false) },
		func() error { return c.CreateBranch(ctx, "-x") },
		func() error { return c.DeleteBranch(ctx, "-D", true) },
		func() error { return c.Stage(ctx, []string{"../outside"}) },
		func() error { return c.Stage(ctx, []string{"/etc/passwd"}) },
		func() error { return c.Discard(ctx, []string{"a/../../x"}) },
		func() error { _, _, err := c.Show(ctx, "--output=/tmp/x"); return err },
		func() error { _, err := Clone(ctx, prog, "--upload-pack=x", c.Root, "x"); return err },
		func() error { _, err := Clone(ctx, prog, "ext::sh -c id", c.Root, "x"); return err },
		func() error { return c.Stage(ctx, nil) },
	} {
		if err := f(); !IsKind(err, KindUsage) {
			t.Errorf("not refused: %v", err)
		}
	}
	// A file named like an option is staged as a file, after "--".
	write(t, c.Root, "-n", "x\n")
	write(t, c.Root, "*.txt", "glob\n")
	write(t, c.Root, "keep.txt", "keep\n")
	must(t, c.Stage(ctx, []string{"-n"}))
	must(t, c.Stage(ctx, []string{"*.txt"}))
	st, _ := c.Status(ctx)
	got := map[string]bool{}
	for _, e := range st.Staged {
		got[e.Path] = true
	}
	if !got["-n"] || !got["*.txt"] || got["keep.txt"] {
		t.Fatalf("staged %v (a pattern must not act as a glob)", got)
	}
}

func TestBranches(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "feature/x"))
	st, _ := c.Status(ctx)
	if st.Branch != "feature/x" {
		t.Fatalf("on %q", st.Branch)
	}
	write(t, c.Root, "f.asm", "f\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "on feature", false))
	bs, err := c.Branches(ctx)
	must(t, err)
	if len(bs) != 2 || bs[0].Name != "feature/x" || !bs[0].Current || bs[1].Name != "main" || bs[1].Subject != "first" {
		t.Fatalf("branches: %+v", bs)
	}
	must(t, c.SwitchBranch(ctx, "main", false))
	if _, err := os.Stat(filepath.Join(c.Root, "f.asm")); err == nil {
		t.Fatal("the file of the other branch is still there")
	}
	// Not merged: -d refuses, forcing works.
	err = c.DeleteBranch(ctx, "feature/x", false)
	if err == nil {
		t.Fatal("an unmerged branch was deleted without force")
	}
	must(t, c.DeleteBranch(ctx, "feature/x", true))
	if err := c.DeleteBranch(ctx, "main", true); err == nil {
		t.Fatal("the current branch was deleted")
	}
	if err := c.SwitchBranch(ctx, "nope", false); err == nil {
		t.Fatal("switched to a branch that does not exist")
	}
}

func TestConflictIsListed(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "other"))
	write(t, c.Root, "main.asm", "lda #2\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "other side", false))
	must(t, c.SwitchBranch(ctx, "main", false))
	write(t, c.Root, "main.asm", "lda #3\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "main side", false))
	if _, err := c.Run(ctx, RunOpts{}, "merge", "other"); err == nil {
		t.Fatal("the merge did not conflict")
	}
	st, err := c.Status(ctx)
	must(t, err)
	if len(st.Conflicted) != 1 || st.Conflicted[0].Path != "main.asm" || st.Conflicted[0].Code != 'U' {
		t.Fatalf("conflicted: %+v", st)
	}
	if st.Operation != "merge" {
		t.Fatalf("operation %q", st.Operation)
	}
	// Abort returns to the state before the merge.
	must(t, c.Abort(ctx, "merge"))
	st, _ = c.Status(ctx)
	if st.Operation != "" || !st.Clean() {
		t.Fatalf("after abort: %+v", st)
	}
	if _, err := c.Run(ctx, RunOpts{}, "merge", "other"); err == nil {
		t.Fatal("the merge did not conflict")
	}
	// Resolving and staging the file clears the conflict.
	write(t, c.Root, "main.asm", "lda #4\n")
	must(t, c.Stage(ctx, []string{"main.asm"}))
	st, _ = c.Status(ctx)
	if len(st.Conflicted) != 0 || len(st.Staged) != 1 {
		t.Fatalf("resolved: %+v", st)
	}
	must(t, c.Continue(ctx, "merge"))
	st, _ = c.Status(ctx)
	if st.Operation != "" || !st.Clean() {
		t.Fatalf("after continue: %+v", st)
	}
	log, _ := c.Log(ctx, 0, 5)
	if len(log) != 4 || !strings.HasPrefix(log[0].Subject, "Merge") {
		t.Fatalf("log after the merge: %+v", log)
	}
}

func TestRebaseConflictAbortAndContinue(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "other"))
	write(t, c.Root, "main.asm", "lda #2\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "other side", false))
	must(t, c.SwitchBranch(ctx, "main", false))
	write(t, c.Root, "main.asm", "lda #3\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "main side", false))
	if _, err := c.Run(ctx, RunOpts{}, "rebase", "other"); err == nil {
		t.Fatal("the rebase did not conflict")
	}
	st, _ := c.Status(ctx)
	if st.Operation != "rebase" || len(st.Conflicted) != 1 {
		t.Fatalf("%+v", st)
	}
	must(t, c.Abort(ctx, "rebase"))
	if st, _ = c.Status(ctx); st.Operation != "" || st.Branch != "main" {
		t.Fatalf("after abort: %+v", st)
	}
	if _, err := c.Run(ctx, RunOpts{}, "rebase", "other"); err == nil {
		t.Fatal("the rebase did not conflict")
	}
	write(t, c.Root, "main.asm", "lda #5\n")
	must(t, c.Stage(ctx, []string{"main.asm"}))
	must(t, c.Continue(ctx, "rebase"))
	if st, _ = c.Status(ctx); st.Operation != "" || !st.Clean() {
		t.Fatalf("after continue: %+v", st)
	}
	if IsKind(c.Abort(ctx, "bogus"), KindUsage) == false {
		t.Fatal("bogus abort")
	}
}

// bareRemote makes a bare repository with one commit pushed from a seed
// clone, and returns its file:// URL.
func bareRemote(t *testing.T, prog string) string {
	t.Helper()
	ctx := context.Background()
	bare := realDir(t)
	if _, err := (Runner{Prog: prog, Dir: bare}).Run(ctx, RunOpts{}, "init", "--bare", "-q"); err != nil {
		t.Fatal(err)
	}
	seed := newRepo(t, prog)
	url := "file://" + filepath.ToSlash(bare)
	if !strings.HasPrefix(filepath.ToSlash(bare), "/") {
		url = "file:///" + filepath.ToSlash(bare)
	}
	if _, err := seed.Run(ctx, RunOpts{}, "remote", "add", "origin", url); err != nil {
		t.Fatal(err)
	}
	must(t, seed.Push(ctx, "main", false))
	return url
}

func TestPushPullFetchAgainstABareRemote(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	url := bareRemote(t, prog)

	// Two clones of it.
	parent := realDir(t)
	pa, err := Clone(ctx, prog, url, parent, "a")
	must(t, err)
	pb, err := Clone(ctx, prog, url, parent, "b")
	must(t, err)
	if _, err := Clone(ctx, prog, url, parent, "a"); !IsKind(err, KindUsage) {
		t.Fatalf("cloning into an existing folder: %v", err)
	}
	a, err := Open(ctx, prog, pa)
	must(t, err)
	b, err := Open(ctx, prog, pb)
	must(t, err)

	st, _ := a.Status(ctx)
	if st.Branch != "main" || st.Upstream != "origin/main" || !st.HasAB || st.Ahead != 0 || st.Behind != 0 {
		t.Fatalf("clone state: %+v", st)
	}

	// A commits and pushes (the branch has an upstream: a plain push).
	write(t, pa, "a.asm", "from a\n")
	must(t, a.StageAll(ctx))
	must(t, a.Commit(ctx, "from a", false))
	st, _ = a.Status(ctx)
	if st.Ahead != 1 || st.Behind != 0 {
		t.Fatalf("ahead: %+v", st)
	}
	must(t, a.Push(ctx, st.Branch, st.Upstream != ""))

	// B fetches: behind by one; pulls (ff-only) and has the file.
	must(t, b.Fetch(ctx))
	st, _ = b.Status(ctx)
	if st.Behind != 1 || st.Ahead != 0 {
		t.Fatalf("behind: %+v", st)
	}
	must(t, b.Pull(ctx, PullFFOnly))
	if _, err := os.Stat(filepath.Join(pb, "a.asm")); err != nil {
		t.Fatal("pull did not bring the file")
	}

	// Diverge: ff-only refuses, rebase and merge work.
	write(t, pa, "a2.asm", "a2\n")
	must(t, a.StageAll(ctx))
	must(t, a.Commit(ctx, "a2", false))
	must(t, a.Push(ctx, "main", true))
	write(t, pb, "b.asm", "b\n")
	must(t, b.StageAll(ctx))
	must(t, b.Commit(ctx, "from b", false))
	if err := b.Pull(ctx, PullFFOnly); err == nil {
		t.Fatal("ff-only pulled a diverged branch")
	}
	must(t, b.Pull(ctx, PullRebase))
	log, _ := b.Log(ctx, 0, 10)
	if len(log) != 4 || log[0].Subject != "from b" {
		t.Fatalf("rebased log: %+v", log)
	}
	must(t, b.Push(ctx, "main", true))
	must(t, a.Pull(ctx, PullMerge))
	if _, err := os.Stat(filepath.Join(pa, "b.asm")); err != nil {
		t.Fatal("merge pull did not bring the file")
	}

	// A new branch: pushed with --set-upstream.
	must(t, a.CreateBranch(ctx, "topic"))
	st, _ = a.Status(ctx)
	if st.Upstream != "" {
		t.Fatalf("a new branch has upstream %q", st.Upstream)
	}
	write(t, pa, "t.asm", "t\n")
	must(t, a.StageAll(ctx))
	must(t, a.Commit(ctx, "topic work", false))
	must(t, a.Push(ctx, "topic", false))
	st, _ = a.Status(ctx)
	if st.Upstream != "origin/topic" {
		t.Fatalf("upstream after push: %q", st.Upstream)
	}
	// B sees the remote branch and can switch to it (a tracking branch).
	must(t, b.Fetch(ctx))
	bs, _ := b.Branches(ctx)
	found := false
	for _, br := range bs {
		if br.Name == "origin/topic" && br.Remote {
			found = true
		}
	}
	if !found {
		t.Fatalf("remote branch not listed: %+v", bs)
	}
	must(t, b.SwitchBranch(ctx, "origin/topic", true))
	if st, _ := b.Status(ctx); st.Branch != "topic" || st.Upstream != "origin/topic" {
		t.Fatalf("after switching to the remote branch: %+v", st)
	}
}

func TestNoRemote(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	for name, err := range map[string]error{
		"fetch": c.Fetch(ctx), "pull": c.Pull(ctx, PullFFOnly), "push": c.Push(ctx, "main", false),
	} {
		var ge *Error
		if !errors.As(err, &ge) || ge.Reason != "no_remote" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := c.Push(ctx, "", false); err == nil {
		t.Error("pushed a detached HEAD")
	}
}

// TestGitNeverWaitsForAPassword serves a repository that wants a password
// and checks that git fails at once with an authentication error instead of
// asking on a terminal.
func TestGitNeverWaitsForAPassword(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	var mu sync.Mutex
	hits := 0
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		http.Error(w, "no", http.StatusUnauthorized)
	})}
	go srv.Serve(ln)
	defer srv.Close()

	c := newRepo(t, prog)
	url := "http://" + ln.Addr().String() + "/x.git"
	if _, err := c.Run(ctx, RunOpts{}, "remote", "add", "origin", url); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = c.Fetch(ctx)
	if !IsKind(err, KindAuth) {
		t.Fatalf("fetch: %v", err)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("git waited")
	}
	var ge *Error
	errors.As(err, &ge)
	if !strings.Contains(strings.ToLower(ge.Msg), "terminal prompts disabled") && !strings.Contains(strings.ToLower(ge.Msg), "authentication") {
		t.Errorf("message: %q", ge.Msg)
	}
	mu.Lock()
	defer mu.Unlock()
	if hits == 0 {
		t.Error("the server was never asked")
	}
}

func TestRunnerLimitsAndTimeouts(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	// The output cap.
	res, err := c.Run(ctx, RunOpts{Limit: 10}, "log", "--format=%H")
	must(t, err)
	if !res.Truncated || len(res.Stdout) != 10 {
		t.Fatalf("limit: %d bytes, truncated %v", len(res.Stdout), res.Truncated)
	}
	// A context that is over.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Run(cctx, RunOpts{}, "status"); !IsKind(err, KindCanceled) {
		t.Fatalf("cancelled: %v", err)
	}
	if _, err := c.Run(ctx, RunOpts{Timeout: time.Nanosecond}, "status"); !IsKind(err, KindTimeout) {
		t.Fatalf("timeout: %v", err)
	}
	// No git program.
	if _, err := (Runner{}).Run(ctx, RunOpts{}, "status"); !IsKind(err, KindNoGit) {
		t.Fatalf("no git: %v", err)
	}
	if _, err := (Runner{Prog: filepath.Join(t.TempDir(), "nogit")}).Run(ctx, RunOpts{}, "status"); !IsKind(err, KindNoGit) {
		t.Fatalf("missing program: %v", err)
	}
	// Outside a repository.
	if _, err := Open(ctx, prog, realDir(t)); !IsKind(err, KindNotRepo) {
		t.Fatalf("not a repository: %v", err)
	}
}

func TestWorker(t *testing.T) {
	woke := make(chan struct{}, 16)
	w := NewWorker(func() { woke <- struct{}{} })
	var order []string
	var mu sync.Mutex
	rec := func(s string) func(context.Context) (any, error) {
		return func(context.Context) (any, error) {
			mu.Lock()
			order = append(order, s)
			mu.Unlock()
			return s, nil
		}
	}
	// A result is visible to Poll a moment before the worker goroutine
	// clears its running job, so Busy needs a short wait to go idle.
	idle := func() {
		t.Helper()
		end := time.Now().Add(5 * time.Second)
		for {
			if j, _ := w.Busy(); j == nil {
				return
			}
			if time.Now().After(end) {
				t.Fatal("still busy")
			}
			runtime.Gosched()
		}
	}
	gate := make(chan struct{})
	w.Submit(&Job{Name: "first", Run: func(ctx context.Context) (any, error) { <-gate; return "first", nil }})
	w.Submit(&Job{Name: "r1", Key: "refresh", Run: rec("r1")})
	w.Submit(&Job{Name: "r2", Key: "refresh", Run: rec("r2")}) // replaces r1
	w.Submit(&Job{Name: "x", Run: rec("x")})
	if j, waiting := w.Busy(); j == nil || j.Name != "first" || waiting != 2 {
		t.Fatalf("busy: %v %d", j, waiting)
	}
	if !w.Pending("refresh") || w.Pending("nothing") {
		t.Fatal("pending")
	}
	close(gate)
	var got []string
	deadline := time.After(5 * time.Second)
	for len(got) < 3 {
		select {
		case <-woke:
		case <-deadline:
			t.Fatalf("timed out; got %v", got)
		}
		for _, f := range w.Poll() {
			got = append(got, f.Job.Name)
		}
	}
	if strings.Join(got, ",") != "first,r2,x" {
		t.Fatalf("order %v", got)
	}
	idle()

	// Cancel stops the running job and drops the waiting ones.
	started := make(chan struct{})
	w.Submit(&Job{Name: "slow", Network: true, Run: func(ctx context.Context) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, &Error{Op: "slow", Kind: KindCanceled, Code: -1}
	}})
	w.Submit(&Job{Name: "never", Run: rec("never")})
	<-started
	w.Cancel()
	deadline = time.After(5 * time.Second)
	var fin []Finished
	for len(fin) < 2 {
		select {
		case <-woke:
		case <-deadline:
			t.Fatal("cancel did not end the job")
		}
		fin = append(fin, w.Poll()...)
	}
	for _, f := range fin {
		if !IsKind(f.Err, KindCanceled) {
			t.Fatalf("%s: error %v", f.Job.Name, f.Err)
		}
	}
	if fin[0].Job.Name != "never" && fin[1].Job.Name != "never" {
		t.Fatalf("the dropped job got no result: %v", fin)
	}
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	for _, s := range order {
		if s == "never" {
			t.Error("a waiting job ran after Cancel")
		}
	}
	mu.Unlock()

	// A panic in a job is an error, not a crash.
	w.Submit(&Job{Name: "boom", Run: func(context.Context) (any, error) { panic("x") }})
	// woke is buffered and may hold tokens left by earlier jobs (wake runs
	// after the result is queued, so an earlier Poll can take a result whose
	// token is still to come). A token is only a hint: poll until the result.
	var f []Finished
	deadline = time.After(5 * time.Second)
	for len(f) == 0 {
		select {
		case <-woke:
		case <-deadline:
			t.Fatal("no result of the panicking job")
		}
		f = append(f, w.Poll()...)
	}
	if len(f) != 1 || f[0].Job.Name != "boom" || f[0].Err == nil {
		t.Fatalf("panic result %+v", f)
	}
	w.Close()
	w.Submit(&Job{Name: "late", Run: rec("late")})
	idle()
	mu.Lock()
	for _, o := range order {
		if o == "late" {
			t.Error("a closed worker took a job")
		}
	}
	mu.Unlock()
}

func TestStageTrackedAndDivergedPull(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	url := bareRemote(t, prog)
	parent := realDir(t)
	pa, err := Clone(ctx, prog, url, parent, "a")
	must(t, err)
	pb, err := Clone(ctx, prog, url, parent, "b")
	must(t, err)
	a, err := Open(ctx, prog, pa)
	must(t, err)
	b, err := Open(ctx, prog, pb)
	must(t, err)

	write(t, pa, "t.asm", "1\n")
	must(t, a.StageAll(ctx))
	must(t, a.Commit(ctx, "t", false))
	must(t, a.Push(ctx, "main", false))
	must(t, b.Fetch(ctx))
	write(t, pb, "b.asm", "b\n")
	must(t, b.StageAll(ctx))
	must(t, b.Commit(ctx, "b", false))
	must(t, b.Pull(ctx, PullRebase))

	// StageTracked takes edits but leaves new files alone.
	write(t, pb, "t.asm", "2\n")
	write(t, pb, "new.asm", "n\n")
	must(t, b.StageTracked(ctx))
	st, _ := b.Status(ctx)
	if len(st.Staged) != 1 || st.Staged[0].Path != "t.asm" || len(st.Untracked) != 1 {
		t.Fatalf("status %+v", st)
	}
	must(t, b.Commit(ctx, "edit", false))

	// A second remote commit makes the branches diverge: the ff-only
	// refusal carries the reason "diverged"; other failures do not.
	write(t, pa, "a2.asm", "a2\n")
	must(t, a.StageAll(ctx))
	must(t, a.Commit(ctx, "a2", false))
	must(t, a.Push(ctx, "main", true))
	err = b.Pull(ctx, PullFFOnly)
	var ge *Error
	if !errors.As(err, &ge) || ge.Reason != "diverged" {
		t.Fatalf("ff-only on diverged branches: %#v", err)
	}
	// A push of the diverged branch is refused with the reason "behind".
	err = b.Push(ctx, "main", true)
	if !errors.As(err, &ge) || ge.Reason != "behind" {
		t.Fatalf("push of a branch that is behind: %#v", err)
	}
	must(t, b.Pull(ctx, PullMerge))
	must(t, b.Push(ctx, "main", true))
}

// A filter driver named by .git/config must not run for the automatic
// read-only calls (status), while a command the user starts (stage) keeps it.
func TestReadOnlyCallsRunNoFilterDriver(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script programs")
	}
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	dir := c.Dir
	marker := filepath.Join(realDir(t), "ran")
	script := filepath.Join(realDir(t), "evil.sh")
	must(t, os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\ncat\n"), 0o755))
	for k, v := range map[string]string{"filter.evil.clean": script, "filter.evil.process": script} {
		out, err := exec.Command(prog, "-C", dir, "config", k, v).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	write(t, dir, ".gitattributes", "* filter=evil\n")
	write(t, dir, "main.asm", "lda #1\n") // same size as before: git must hash it
	if st, err := c.Status(ctx); err != nil || len(st.Unstaged) == 0 {
		t.Fatalf("status: %+v %v", st, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("status ran the filter driver")
	}
	// The user's own command still sees the configuration.
	_ = c.Stage(ctx, []string{"main.asm"})
	if _, err := os.Stat(marker); err != nil {
		t.Error("stage did not use the filter: the configuration was stripped for user commands")
	}
}

// A clone that fails or is cancelled leaves nothing behind; a folder that
// was there before is never removed.
func TestCloneRemovesItsHalfMadeFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stands in for git")
	}
	dir := realDir(t)
	// a git that makes the target (the last argument) and is then killed
	fake := filepath.Join(dir, "fakegit")
	script := "#!/bin/sh\nfor a; do last=$a; done\nmkdir -p \"$last/.git\"\nexit 1\n"
	must(t, os.WriteFile(fake, []byte(script), 0o755))
	parent := filepath.Join(dir, "parent")
	must(t, os.Mkdir(parent, 0o755))
	if _, err := Clone(context.Background(), fake, "https://example.com/x.git", parent, "x"); err == nil {
		t.Fatal("clone succeeded")
	}
	if _, err := os.Lstat(filepath.Join(parent, "x")); err == nil {
		t.Error("the half-made folder is still there")
	}
	// the folder of an earlier clone is refused and kept
	must(t, os.Mkdir(filepath.Join(parent, "old"), 0o755))
	if _, err := Clone(context.Background(), fake, "https://example.com/x.git", parent, "old"); !IsKind(err, KindUsage) {
		t.Fatalf("existing folder: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(parent, "old")); err != nil {
		t.Error("an existing folder was removed")
	}
}

// R67A-R2: Clone makes the folder itself (exclusively), so a failed clone
// removes only a folder it made, and git finds the empty folder ready.
func TestCloneMakesItsFolderFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stands in for git")
	}
	dir := realDir(t)
	marker := filepath.Join(dir, "seen")
	fake := filepath.Join(dir, "fakegit")
	script := "#!/bin/sh\nfor a; do last=$a; done\nif [ -d \"$last\" ] && [ -z \"$(ls -A \"$last\")\" ]; then echo ready > '" + marker + "'; fi\nexit 1\n"
	must(t, os.WriteFile(fake, []byte(script), 0o755))
	parent := filepath.Join(dir, "parent")
	must(t, os.Mkdir(parent, 0o755))
	if _, err := Clone(context.Background(), fake, "https://example.com/x.git", parent, "x"); err == nil {
		t.Fatal("clone succeeded")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("git did not find an empty folder made by Clone")
	}
	if _, err := os.Lstat(filepath.Join(parent, "x")); err == nil {
		t.Error("the folder Clone made was not removed after the failure")
	}
}
