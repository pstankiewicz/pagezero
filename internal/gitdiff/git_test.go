package gitdiff

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// gitProg returns the git program or skips the test.
func gitProg(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	return p
}

// repo makes a temporary repository with one commit of the given files.
func repo(t *testing.T, prog string, files map[string]string, cfg ...string) string {
	t.Helper()
	dir := t.TempDir()
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	g := func(args ...string) {
		t.Helper()
		cmd := exec.Command(prog, append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
			"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=gc.auto", "GIT_CONFIG_VALUE_0=0", "GIT_CONFIG_KEY_1=maintenance.auto", "GIT_CONFIG_VALUE_1=false")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	g("init", "-q")
	for i := 0; i+1 < len(cfg); i += 2 {
		g("config", cfg[i], cfg[i+1])
	}
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g("add", "-A")
	g("commit", "-q", "-m", "first")
	return dir
}

func TestFetchRealRepo(t *testing.T) {
	prog := gitProg(t)
	dir := repo(t, prog, map[string]string{
		"main.asm":               "lda #1\nsta $d020\n",
		"dir with space/a b.asm": "nop\n",
		"sub/x.asm":              "rts\n",
	})
	ctx := context.Background()

	b := Fetch(ctx, prog, filepath.Join(dir, "main.asm"))
	if b.Status != StatusOK || b.Text != "lda #1\nsta $d020\n" || b.GitDir == "" {
		t.Errorf("tracked: %+v", b)
	}
	// The file on disk may differ from HEAD: HEAD is what is read.
	if err := os.WriteFile(filepath.Join(dir, "main.asm"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b := Fetch(ctx, prog, filepath.Join(dir, "main.asm")); b.Text != "lda #1\nsta $d020\n" {
		t.Errorf("after change: %q", b.Text)
	}
	if b := Fetch(ctx, prog, filepath.Join(dir, "dir with space", "a b.asm")); b.Status != StatusOK || b.Text != "nop\n" {
		t.Errorf("spaces: %+v", b)
	}
	if b := Fetch(ctx, prog, filepath.Join(dir, "sub", "x.asm")); b.Status != StatusOK || b.Text != "rts\n" {
		t.Errorf("subdirectory: %+v", b)
	}
	// Not tracked.
	if err := os.WriteFile(filepath.Join(dir, "new.asm"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b := Fetch(ctx, prog, filepath.Join(dir, "new.asm")); b.Status != StatusUntracked {
		t.Errorf("untracked: %+v", b)
	}
	// Not a repository.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "f.asm"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b := Fetch(ctx, prog, filepath.Join(other, "f.asm")); b.Status != StatusNotRepo && b.Status != StatusOK {
		// (a temp dir inside some repository would make it Untracked)
		if b.Status != StatusUntracked {
			t.Errorf("not a repo: %+v", b)
		}
	}
}

func TestFetchCRLFFromAutocrlf(t *testing.T) {
	prog := gitProg(t)
	// HEAD holds CRLF lines; the buffer (LF) compares equal to them.
	dir := repo(t, prog, map[string]string{"a.asm": "one\r\ntwo\r\n"}, "core.autocrlf", "false")
	b := Fetch(context.Background(), prog, filepath.Join(dir, "a.asm"))
	if b.Status != StatusOK || b.Text != "one\r\ntwo\r\n" {
		t.Fatalf("%+v", b)
	}
	if r := Diff(b.Text, "one\ntwo\n"); r.Changed() {
		t.Errorf("CRLF base against LF buffer: %+v", r.Hunks)
	}
	if r := Diff(b.Text, "one\nTWO\n"); marks(r) != ".~" {
		t.Errorf("marks %q", marks(r))
	}
}

func TestFetchNoGit(t *testing.T) {
	if b := Fetch(context.Background(), "", filepath.Join(t.TempDir(), "a.asm")); b.Status != StatusNoGit {
		t.Errorf("%+v", b)
	}
	// A program that does not exist is an error, not a panic, and is quiet.
	b := Fetch(context.Background(), filepath.Join(t.TempDir(), "nogit"), filepath.Join(t.TempDir(), "a.asm"))
	if b.Status == StatusOK {
		t.Errorf("%+v", b)
	}
	if b := Fetch(context.Background(), "git", "relative.asm"); b.Status != StatusNotRepo {
		t.Errorf("no directory: %+v", b)
	}
}

func TestStampMovesOnCommit(t *testing.T) {
	prog := gitProg(t)
	dir := repo(t, prog, map[string]string{"a.asm": "1\n"})
	b := Fetch(context.Background(), prog, filepath.Join(dir, "a.asm"))
	s1 := StampOf(b.GitDir)
	if s1 != StampOf(b.GitDir) {
		t.Fatal("the stamp is not stable")
	}
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(dir, "a.asm"), []byte("2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "second"}} {
		cmd := exec.Command(prog, append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if StampOf(b.GitDir) == s1 {
		t.Error("the stamp did not change with a commit")
	}
	if StampOf("") != (Stamp{}) || StampOf(filepath.Join(dir, "nope")) != (Stamp{}) {
		t.Error("stamp of nothing")
	}
}

func TestServiceEndToEnd(t *testing.T) {
	prog := gitProg(t)
	dir := repo(t, prog, map[string]string{"a.asm": "one\ntwo\nthree\n"})
	path := filepath.Join(dir, "a.asm")
	woke := make(chan struct{}, 64)
	s := New(func() { woke <- struct{}{} }, func() string { return prog })
	s.SetDebounce(10 * time.Millisecond)
	defer s.Close()
	h := s.Track(path)
	if s.Track(path) != h {
		t.Fatal("Track is not stable")
	}
	wait := func(cond func() bool) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !cond() {
			select {
			case <-woke:
			case <-deadline:
				t.Fatal("timeout")
			}
		}
	}

	s.Request(h, "one\nTWO\nthree\nfour\n", Force)
	wait(func() bool { return h.Result() != nil })
	if got := marks(h.Result()); got != ".~.+" {
		t.Errorf("marks %q", got)
	}
	if b := h.Base(); b == nil || b.Status != StatusOK {
		t.Errorf("base %+v", b)
	}

	// An edit: touch, then due, then request without a refetch.
	s.Touch(h)
	wait(func() bool { return len(s.TakeDue()) == 1 })
	s.Request(h, "one\ntwo\nthree\n", Keep)
	wait(func() bool { r := h.Result(); return r != nil && !r.Changed() })

	// A commit moves HEAD; IfMoved sees it.
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "second"}} {
		if out, err := exec.Command(prog, append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	s.Request(h, "one\ntwo\nthree\nfour\n", IfMoved)
	wait(func() bool { b := h.Base(); return b != nil && b.Text == "one\ntwo\nthree\nfour\n" })

	s.Untrack(h)
	if h.Result() != nil || h.Base() != nil {
		t.Error("Untrack keeps data")
	}
	s.Request(h, "x", Force) // a dead handle is ignored
}

func TestServiceNoGitAndUntracked(t *testing.T) {
	woke := make(chan struct{}, 8)
	s := New(func() { woke <- struct{}{} }, func() string { return "" })
	defer s.Close()
	h := s.Track(filepath.Join(t.TempDir(), "a.asm"))
	s.Request(h, "x\n", Force)
	select {
	case <-woke:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
	if b := h.Base(); b == nil || b.Status != StatusNoGit || h.Result() != nil {
		t.Errorf("no git: %+v %v", b, h.Result())
	}

	prog := gitProg(t)
	dir := repo(t, prog, map[string]string{"a.asm": "1\n"})
	if err := os.WriteFile(filepath.Join(dir, "new.asm"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s2 := New(func() { woke <- struct{}{} }, func() string { return prog })
	defer s2.Close()
	h2 := s2.Track(filepath.Join(dir, "new.asm"))
	s2.Request(h2, "x\n", Force)
	select {
	case <-woke:
	case <-time.After(10 * time.Second):
		t.Fatal("timeout")
	}
	if b := h2.Base(); b == nil || b.Status != StatusUntracked || h2.Result() != nil {
		t.Errorf("untracked: %+v %v", b, h2.Result())
	}
}

// GIT_DIR in the environment of the IDE must not send git to another
// repository (C48-P3).
func TestFetchIgnoresGitDirEnv(t *testing.T) {
	prog := gitProg(t)
	dir := repo(t, prog, map[string]string{"a.asm": "right\n"})
	other := repo(t, prog, map[string]string{"a.asm": "wrong\n"})
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	b := Fetch(context.Background(), prog, filepath.Join(dir, "a.asm"))
	if b.Status != StatusOK || b.Text != "right\n" {
		t.Errorf("got %+v", b)
	}
}

// A repository's own configuration must not start programs for a read-only
// call: no fsmonitor, no textconv.
func TestFetchRunsNoProgramsFromRepoConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script programs")
	}
	prog := gitProg(t)
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "evil.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\ncat \"$1\" 2>/dev/null\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := repo(t, prog, map[string]string{"a.asm": "x\n", ".gitattributes": "*.asm diff=evil\n"},
		"core.fsmonitor", script, "diff.evil.textconv", script, "core.hooksPath", filepath.Dir(script))
	os.Remove(marker) // the setup's own git calls may have run it
	b := Fetch(context.Background(), prog, filepath.Join(dir, "a.asm"))
	if b.Status != StatusOK || b.Text != "x\n" {
		t.Errorf("got %+v", b)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a program named in .git/config ran")
	}
}
