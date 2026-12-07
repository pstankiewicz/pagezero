package basicload

// A real VICE, as in internal/vice/real_test.go:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/vice/basicload -run Real -v
//
// The "loader" is a BASIC program of the test that stands for the loader of
// the disk version of TSB: it leaves a mark in RAM and ends at the prompt. It
// is run as a PRG and as the first file of a .d64 built by internal/disk.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

func tokenize(t *testing.T, src string) []byte {
	t.Helper()
	prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
	if prg == nil || basic.HasErrors(diags) {
		t.Fatal(diags)
	}
	return prg
}

func peek(t *testing.T, ctx context.Context, c *binmon.Client, addr uint16) byte {
	t.Helper()
	m, err := newMachine(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.get(ctx, addr, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil { // the monitor stopped the CPU
		t.Fatal(err)
	}
	return b[0]
}

func TestRealLoaderThenProgram(t *testing.T) {
	loaderPRG := tokenize(t, "10 poke 49152,165\n20 print \"loaded\"\n")
	t.Run("prg", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "loader.prg")
		if err := os.WriteFile(p, loaderPRG, 0o600); err != nil {
			t.Fatal(err)
		}
		realLoaderFlow(t, p)
	})
	t.Run("d64", func(t *testing.T) {
		// the loader is the first file; a second one must not matter
		p := makeD64(t, t.TempDir(), map[string][]byte{"loader": loaderPRG, "other": {1, 8, 0, 0}}, []string{"loader", "other"})
		realLoaderFlow(t, p)
	})
}

func realLoaderFlow(t *testing.T, image string) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	loader, err := ReadLoader(image)
	if err != nil {
		t.Fatal(err)
	}
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: image})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	c := s.Client()

	// The loader runs by itself; wait for its end, not for the boot prompt.
	if err := WaitLoader(ctx, c, loader); err != nil {
		t.Fatal(err)
	}
	if got := peek(t, ctx, c, 49152); got != 165 {
		t.Fatalf("the loader did not run: $C000 is %d", got)
	}

	// The user's program goes in without a reset and runs.
	if err := Inject(ctx, c, tokenize(t, "10 poke 49153,7\n")); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	if err := WaitReady(ctx, c); err != nil {
		t.Fatal(err)
	}
	if got := peek(t, ctx, c, 49153); got != 7 {
		t.Errorf("the program did not run: $C001 is %d", got)
	}
	if got := peek(t, ctx, c, 49152); got != 165 {
		t.Errorf("the machine was reset: $C000 is %d", got)
	}

	// A bound: with a program that never ends there is no prompt.
	if err := Inject(ctx, c, tokenize(t, "10 goto 10\n")); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	short, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if err := WaitReady(short, c); err == nil {
		t.Error("a running program is not the prompt")
	}
}
