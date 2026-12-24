package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseSubmodules(t *testing.T) {
	h := strings.Repeat("a", 40)
	in := " " + h + " lib/sid (v1.0)\n" +
		"-" + h + " lib/gfx\n" +
		"+" + h + " ext (heads/main)\n" +
		"U" + h + " conflicted\n" +
		"?" + h + " bad state\n" +
		" nothex lib/x\n" +
		" " + h + " ../escape\n" +
		"short\n"
	got := ParseSubmodules([]byte(in))
	want := []struct{ path, state, desc string }{
		{"lib/sid", "ok", "v1.0"}, {"lib/gfx", "uninit", ""}, {"ext", "modified", "heads/main"}, {"conflicted", "conflict", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Path != w.path || got[i].State != w.state || got[i].Desc != w.desc || len(got[i].Hash) != 12 {
			t.Errorf("%d: %+v", i, got[i])
		}
	}
}

func FuzzParseSubmodules(f *testing.F) {
	f.Add([]byte(" " + strings.Repeat("a", 40) + " lib (x)\n-" + strings.Repeat("b", 40) + " y\n"))
	f.Add([]byte("\x00\n\n U"))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, s := range ParseSubmodules(data) {
			if ValidPath(s.Path) != nil || s.State == "" {
				t.Fatalf("bad submodule %+v", s)
			}
		}
	})
}

func TestRebaseOntoABranch(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	must(t, c.CreateBranch(ctx, "feature"))
	write(t, c.Root, "f.asm", "f\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "feature work", false))
	must(t, c.SwitchBranch(ctx, "main", false))
	write(t, c.Root, "m.asm", "m\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "main work", false))
	must(t, c.SwitchBranch(ctx, "feature", false))

	if err := c.Rebase(ctx, StartBranch, "-x"); !IsKind(err, KindUsage) {
		t.Fatalf("option-like rebase: %v", err)
	}
	must(t, c.Rebase(ctx, StartBranch, "main"))
	if _, err := os.Stat(filepath.Join(c.Root, "m.asm")); err != nil {
		t.Fatal("the rebase did not bring main's file")
	}
	log, err := c.Log(ctx, 0, 10)
	must(t, err)
	if len(log) != 3 || log[0].Subject != "feature work" {
		t.Fatalf("log %+v", log)
	}

	// A conflict leaves the rebase under way; abort and continue work.
	must(t, c.SwitchBranch(ctx, "main", false))
	must(t, c.CreateBranch(ctx, "c1"))
	write(t, c.Root, "main.asm", "one\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "c1", false))
	must(t, c.SwitchBranch(ctx, "main", false))
	write(t, c.Root, "main.asm", "two\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "main two", false))
	if err := c.Rebase(ctx, StartBranch, "c1"); err == nil {
		t.Fatal("no conflict")
	}
	if st, _ := c.Status(ctx); st.Operation != "rebase" || len(st.Conflicted) != 1 {
		t.Fatalf("status %+v", st)
	}
	must(t, c.Abort(ctx, "rebase"))
	if st, _ := c.Status(ctx); st.Operation != "" {
		t.Fatalf("after abort %+v", st)
	}
	if err := c.Rebase(ctx, StartBranch, "c1"); err == nil {
		t.Fatal("no conflict")
	}
	write(t, c.Root, "main.asm", "three\n")
	must(t, c.Stage(ctx, []string{"main.asm"}))
	must(t, c.Continue(ctx, "rebase"))
	if st, _ := c.Status(ctx); st.Operation != "" {
		t.Fatalf("after continue %+v", st)
	}
}

func TestSubmodules(t *testing.T) {
	prog := gitEnv(t)
	// The test lets git use file:// for submodules (git's default forbids
	// it); PageZero itself adds no such setting.
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_1", "always")
	ctx := context.Background()

	lib := newRepo(t, prog)
	super := newRepo(t, prog)
	if st, _ := super.Submodules(ctx); len(st) != 0 {
		t.Fatalf("no submodules expected: %+v", st)
	}
	if _, err := super.Run(ctx, RunOpts{}, "submodule", "add", "file://"+filepath.ToSlash(lib.Root), "lib/sid"); err != nil {
		t.Fatal(err)
	}
	must(t, super.Commit(ctx, "add the library", false))
	subs, err := super.Submodules(ctx)
	must(t, err)
	if len(subs) != 1 || subs[0].Path != "lib/sid" || subs[0].State != "ok" {
		t.Fatalf("subs %+v", subs)
	}

	// A fresh clone has the submodule uninitialised until the update.
	dst := filepath.Join(realDir(t), "clone")
	if _, err := (&Runner{Prog: prog, Dir: filepath.Dir(dst)}).Run(ctx, RunOpts{}, "clone", super.Root, dst); err != nil {
		t.Fatal(err)
	}
	cc, err := Open(ctx, prog, dst)
	must(t, err)
	subs, err = cc.Submodules(ctx)
	must(t, err)
	if len(subs) != 1 || subs[0].State != "uninit" {
		t.Fatalf("subs %+v", subs)
	}
	must(t, cc.SubmoduleUpdate(ctx, true))
	subs, _ = cc.Submodules(ctx)
	if len(subs) != 1 || subs[0].State != "ok" {
		t.Fatalf("after update %+v", subs)
	}
	if _, err := os.Stat(filepath.Join(dst, "lib", "sid", "main.asm")); err != nil {
		t.Fatal("the submodule is not checked out")
	}
}

// A .gitmodules that names an ext:: transport must not run anything.
func TestSubmoduleExtTransportIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh is needed")
	}
	prog := gitEnv(t)
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_1", "always")
	ctx := context.Background()
	c := newRepo(t, prog)
	marker := filepath.Join(realDir(t), "pwned")
	write(t, c.Root, ".gitmodules", "[submodule \"evil\"]\n\tpath = evil\n\turl = \"ext::sh -c touch% "+filepath.ToSlash(marker)+"\"\n")
	head, err := c.Run(ctx, RunOpts{}, "rev-parse", "HEAD")
	must(t, err)
	sha := strings.TrimSpace(string(head.Stdout))
	if _, err := c.Run(ctx, RunOpts{}, "update-index", "--add", "--cacheinfo", "160000,"+sha+",evil"); err != nil {
		t.Fatal(err)
	}
	must(t, c.Stage(ctx, []string{".gitmodules"}))
	must(t, c.Commit(ctx, "evil", false))
	if err := c.SubmoduleUpdate(ctx, true); err == nil {
		t.Fatal("the ext:: submodule was accepted")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the ext:: command ran")
	}
}

func TestHostKeyFailureIsRecognised(t *testing.T) {
	if k := classify("Host key verification failed.\nfatal: Could not read from remote repository."); k != KindHostKey {
		t.Fatalf("kind %v", k)
	}
	if k := classify("Permission denied (publickey)."); k != KindAuth {
		t.Fatalf("kind %v", k)
	}
	if runtime.GOOS == "windows" {
		t.Skip("sh is needed")
	}
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	// A stand-in for ssh that fails like ssh does for an unknown host.
	script := filepath.Join(realDir(t), "fakessh")
	must(t, os.WriteFile(script, []byte("#!/bin/sh\necho 'Host key verification failed.' >&2\nexit 255\n"), 0o755))
	t.Setenv("GIT_SSH_COMMAND", script)
	if _, err := c.Run(ctx, RunOpts{}, "remote", "add", "origin", "ssh://git@example.invalid/x.git"); err != nil {
		t.Fatal(err)
	}
	if err := c.Fetch(ctx); !IsKind(err, KindHostKey) {
		t.Fatalf("fetch: %v", err)
	}
}
