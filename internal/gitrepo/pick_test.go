package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func commitFile(t *testing.T, c *Client, name, text, msg string) {
	t.Helper()
	ctx := context.Background()
	write(t, c.Root, name, text)
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, msg, false))
}

func TestCherryPickAndRevert(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "feature"))
	commitFile(t, c, "f.asm", "f\n", "feature file")
	commitFile(t, c, "main.asm", "feature\n", "feature edit")
	must(t, c.SwitchBranch(ctx, "main", false))

	// The history of another branch gives the commit to pick.
	if _, err := c.LogRef(ctx, StartBranch, "-x", 0, 10); !IsKind(err, KindUsage) {
		t.Fatalf("option-like ref: %v", err)
	}
	log, err := c.LogRef(ctx, StartBranch, "feature", 0, 10)
	must(t, err)
	if len(log) != 3 || log[1].Subject != "feature file" {
		t.Fatalf("log %+v", log)
	}
	if err := c.CherryPick(ctx, "--abort"); !IsKind(err, KindUsage) {
		t.Fatalf("option-like hash: %v", err)
	}
	must(t, c.CherryPick(ctx, log[1].Hash))
	if _, err := os.Stat(filepath.Join(c.Root, "f.asm")); err != nil {
		t.Fatal("the picked file is missing")
	}
	top, _ := c.Log(ctx, 0, 3)
	if top[0].Subject != "feature file" {
		t.Fatalf("top %+v", top[0])
	}

	// Revert it again.
	must(t, c.Revert(ctx, top[0].Hash))
	if _, err := os.Stat(filepath.Join(c.Root, "f.asm")); err == nil {
		t.Fatal("the revert left the file")
	}
	top, _ = c.Log(ctx, 0, 3)
	if !strings.HasPrefix(top[0].Subject, "Revert") {
		t.Fatalf("top %+v", top[0])
	}
}

func TestCherryPickConflictContinueAbort(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "other"))
	commitFile(t, c, "main.asm", "other\r\n", "other edit")
	must(t, c.SwitchBranch(ctx, "main", false))
	commitFile(t, c, "main.asm", "main\r\n", "main edit")
	other, err := c.LogRef(ctx, StartBranch, "other", 0, 1)
	must(t, err)

	if err := c.CherryPick(ctx, other[0].Hash); err == nil {
		t.Fatal("no conflict")
	}
	st, err := c.Status(ctx)
	must(t, err)
	if st.Operation != "cherry-pick" || len(st.Conflicted) != 1 {
		t.Fatalf("status %+v", st)
	}
	must(t, c.Abort(ctx, "cherry-pick"))
	if st, _ = c.Status(ctx); st.Operation != "" || !st.Clean() {
		t.Fatalf("after abort %+v", st)
	}

	if err := c.CherryPick(ctx, other[0].Hash); err == nil {
		t.Fatal("no conflict")
	}
	write(t, c.Root, "main.asm", "both\r\n")
	must(t, c.Stage(ctx, []string{"main.asm"}))
	must(t, c.Continue(ctx, "cherry-pick"))
	if st, _ = c.Status(ctx); st.Operation != "" {
		t.Fatalf("after continue %+v", st)
	}
	if top, _ := c.Log(ctx, 0, 1); top[0].Subject != "other edit" {
		t.Fatalf("top %+v", top[0])
	}

	// A revert that conflicts, then aborted.
	commitFile(t, c, "main.asm", "later\r\n", "later")
	log, _ := c.Log(ctx, 0, 5)
	var pick string
	for _, l := range log {
		if l.Subject == "other edit" {
			pick = l.Hash
		}
	}
	if err := c.Revert(ctx, pick); err == nil {
		t.Fatal("no revert conflict")
	}
	if st, _ = c.Status(ctx); st.Operation != "revert" {
		t.Fatalf("status %+v", st)
	}
	must(t, c.Abort(ctx, "revert"))
	if st, _ = c.Status(ctx); st.Operation != "" {
		t.Fatalf("after abort %+v", st)
	}
}

func TestRevertMergeCommit(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "side"))
	commitFile(t, c, "s.asm", "s\n", "side")
	must(t, c.SwitchBranch(ctx, "main", false))
	commitFile(t, c, "m.asm", "m\n", "main")
	if _, err := c.Run(ctx, RunOpts{}, "merge", "--no-ff", "-m", "merge side", "side"); err != nil {
		t.Fatal(err)
	}
	top, _ := c.Log(ctx, 0, 1)
	must(t, c.Revert(ctx, top[0].Hash))
	if _, err := os.Stat(filepath.Join(c.Root, "s.asm")); err == nil {
		t.Fatal("the merge was not reverted")
	}
}

func TestValidSubmoduleURL(t *testing.T) {
	good := []string{
		"https://example.com/a/b.git", "ssh://git@example.com/a/b.git", "ssh://example.com:22/a",
		"git@github.com:owner/repo.git", "example.com:repo", "file:///tmp/x", "file:///C:/x/y",
	}
	for _, u := range good {
		if err := ValidSubmoduleURL(u); err != nil {
			t.Errorf("%q refused: %v", u, err)
		}
	}
	bad := []string{
		"", "http://example.com/x", "git://example.com/x", "ftp://x/y", "-oProxyCommand=x", "ext::sh -c id",
		"https://user:pw@example.com/x", "https:///x", "https://-host/x", "ssh://-oProxyCommand=x/y",
		"file://host/x", "file://", "/tmp/local", "./rel", "C:\\x", "C:/x", "../x", "a b", "git@host:",
		"-x@host:path", "https://exa mple.com", "ssh://a@b@c/x", "x\ny", "file:///a\\b",
	}
	for _, u := range bad {
		if err := ValidSubmoduleURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	if err := ValidSubmoduleURL("https://example.com/" + strings.Repeat("a", 3000)); err == nil {
		t.Error("a long address was accepted")
	}
}

func FuzzValidSubmoduleURL(f *testing.F) {
	f.Add("https://example.com/x")
	f.Add("git@host:a")
	f.Add("file:///x")
	f.Fuzz(func(t *testing.T, u string) {
		if ValidSubmoduleURL(u) == nil && (strings.HasPrefix(u, "-") || strings.Contains(u, "::") || strings.ContainsAny(u, " \n\x00\\")) {
			t.Fatalf("accepted %q", u)
		}
	})
}

func TestSubmoduleAddRemove(t *testing.T) {
	prog := gitEnv(t) // protocol.file.allow is NOT set: SubmoduleAdd does it for file:// only
	ctx := context.Background()
	lib := newRepo(t, prog)
	c := newRepo(t, prog)
	url := "file://" + filepath.ToSlash(lib.Root)
	if runtime.GOOS == "windows" {
		url = "file:///" + filepath.ToSlash(lib.Root)
	}

	// Refused before git runs.
	for _, p := range []string{"../out", "/abs", "a/../../b", ".git/x", "", "x\\y"} {
		if err := c.SubmoduleAdd(ctx, url, p); !IsKind(err, KindUsage) {
			t.Errorf("path %q: %v", p, err)
		}
	}
	if err := c.SubmoduleAdd(ctx, "http://example.com/x", "lib/x"); !IsKind(err, KindUsage) {
		t.Errorf("http: %v", err)
	}

	// A link in the path must not lead out of the work tree.
	outside := realDir(t)
	if err := os.Symlink(outside, filepath.Join(c.Root, "link")); err == nil {
		if err := c.SubmoduleAdd(ctx, url, "link/sub"); !IsKind(err, KindUsage) {
			t.Errorf("symlink path: %v", err)
		}
		if _, err := os.Stat(filepath.Join(outside, "sub")); err == nil {
			t.Error("something was created outside")
		}
		must(t, os.Remove(filepath.Join(c.Root, "link")))
	}

	must(t, c.SubmoduleAdd(ctx, url, "lib/sid"))
	must(t, c.Commit(ctx, "add the library", false))
	subs, err := c.Submodules(ctx)
	must(t, err)
	if len(subs) != 1 || subs[0].Path != "lib/sid" || subs[0].State != "ok" {
		t.Fatalf("subs %+v", subs)
	}
	if _, err := os.Stat(filepath.Join(c.Root, "lib", "sid", "main.asm")); err != nil {
		t.Fatal("the submodule is not checked out")
	}
	modDir := filepath.Join(c.GitDir, "modules", "lib", "sid")
	if _, err := os.Stat(modDir); err != nil {
		t.Fatalf("no modules entry: %v", err)
	}

	// The global setting stayed untouched: file:// is refused elsewhere.
	if res, _ := c.Run(ctx, RunOpts{ReadOnly: true, OKCodes: []int{1}}, "config", "--get", "protocol.file.allow"); len(res.Stdout) != 0 {
		t.Fatalf("protocol.file.allow is set: %q", res.Stdout)
	}

	// Not a submodule, not inside: refused.
	if err := c.SubmoduleRemove(ctx, "main.asm"); !IsKind(err, KindUsage) {
		t.Errorf("a plain file: %v", err)
	}
	if err := c.SubmoduleRemove(ctx, "../lib"); !IsKind(err, KindUsage) {
		t.Errorf("outside: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Root, "main.asm")); err != nil {
		t.Fatal("main.asm is gone")
	}

	must(t, c.SubmoduleRemove(ctx, "lib/sid"))
	if _, err := os.Stat(filepath.Join(c.Root, "lib", "sid")); err == nil {
		t.Error("the submodule folder is still there")
	}
	if _, err := os.Stat(modDir); err == nil {
		t.Error("the modules entry is still there")
	}
	if data, _ := os.ReadFile(filepath.Join(c.Root, ".gitmodules")); strings.Contains(string(data), "lib/sid") {
		t.Errorf(".gitmodules still names it: %q", data)
	}
	if subs, _ := c.Submodules(ctx); len(subs) != 0 {
		t.Fatalf("subs %+v", subs)
	}
	st, err := c.Status(ctx)
	must(t, err)
	if len(st.Staged) == 0 {
		t.Error("the removal is not staged")
	}
	must(t, c.Commit(ctx, "drop the library", false))

	// It can be added again at the same path (no stale modules entry).
	must(t, c.SubmoduleAdd(ctx, url, "lib/sid"))
}

func TestRemoveModuleDirStaysInside(t *testing.T) {
	prog := gitEnv(t)
	c := newRepo(t, prog)
	victim := filepath.Join(c.Root, "victim")
	write(t, c.Root, "victim/keep", "x")
	must(t, os.MkdirAll(filepath.Join(c.GitDir, "modules"), 0o755))
	for _, name := range []string{"../../victim", "..", "/", "a/../../../victim"} {
		must(t, c.removeModuleDir(name))
	}
	if _, err := os.Stat(filepath.Join(victim, "keep")); err != nil {
		t.Fatal("a name from .gitmodules reached outside the modules folder")
	}
}
