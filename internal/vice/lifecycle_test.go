package vice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Audit 52, A52-P1: Shutdown while a Launch is still starting VICE cancels
// that launch and waits for it, so the half-started emulator is gone when
// Shutdown returns.
func TestShutdownEndsLaunchInFlight(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("PAGEZERO_FAKE_ARGS", argsFile)
	pidFile := filepath.Join(t.TempDir(), "pid.txt")
	t.Setenv("PAGEZERO_FAKE_PID", pidFile)
	cfg := fakeConfig(t, "silent")
	cfg.StartTimeout = time.Minute
	type result struct {
		s   *Session
		err error
	}
	done := make(chan result, 1)
	go func() {
		s, err := Launch(context.Background(), cfg, Program{})
		done <- result{s, err}
	}()
	// The fake writes its arguments once it runs.
	waitFor(t, func() bool { _, err := os.Stat(argsFile); return err == nil })
	start := time.Now()
	if err := Shutdown(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > shutdownWait {
		t.Fatalf("Shutdown took %v", d)
	}
	// The flight is released inside Launch, just before it returns its
	// result, so the result may arrive a moment after Shutdown returns.
	select {
	case r := <-done:
		if r.err == nil {
			_ = r.s.Stop()
			t.Fatal("launch succeeded")
		}
		if !errors.Is(r.err, context.Canceled) {
			t.Fatalf("launch: %v", r.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown returned and the launch never finished")
	}
	// The real property: the half-started emulator is gone.
	if runtime.GOOS != "windows" {
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		proc, err := os.FindProcess(pid)
		if err != nil {
			t.Fatal(err)
		}
		if err := proc.Signal(syscall.Signal(0)); err == nil {
			t.Fatalf("fake VICE process %d still alive after Shutdown", pid)
		}
	}
	if Active() != nil {
		t.Fatal("slot not free")
	}
	// Nothing is left that would block the next launch.
	s, err := launchFake(t, "ok", Program{})
	if err != nil {
		t.Fatalf("launch after Shutdown: %v", err)
	}
	_ = s.Stop()
}

// Audit 52, A52-P2: start-up failures carry their kind and a short detail;
// a timeout is not reported as an emulator exit.
func TestStartErrorKinds(t *testing.T) {
	t.Run("exited", func(t *testing.T) {
		_, err := launchFake(t, "die", Program{})
		var se *StartError
		if !errors.As(err, &se) || se.Kind != StartExited {
			t.Fatalf("got %#v", err)
		}
		if se.Detail != "second line" {
			t.Fatalf("detail %q", se.Detail)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		cfg := fakeConfig(t, "silent")
		cfg.StartTimeout = 300 * time.Millisecond
		_, err := Launch(context.Background(), cfg, Program{})
		var se *StartError
		if !errors.As(err, &se) || se.Kind != StartTimeout || se.Timeout != cfg.StartTimeout {
			t.Fatalf("got %#v", err)
		}
		if msg := err.Error(); strings.Contains(msg, "emulator exited") || !strings.Contains(msg, "no answer within") {
			t.Fatalf("message reads like a crash: %q", msg)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("not a deadline: %v", err)
		}
	})
	t.Run("port taken", func(t *testing.T) {
		_, err := launchFake(t, "nobind", Program{})
		var se *StartError
		if !errors.As(err, &se) || se.Kind != StartPortTaken {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("not run", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no execute bit on Windows")
		}
		exe := filepath.Join(t.TempDir(), "x64sc")
		if err := os.WriteFile(exe, []byte("not a program"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Launch(context.Background(), Config{Exe: exe}, Program{})
		var se *StartError
		if !errors.As(err, &se) || se.Kind != StartNotRun || se.Detail == "" {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("already running", func(t *testing.T) {
		s, err := launchFake(t, "ok", Program{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Stop()
		_, err = Launch(context.Background(), fakeConfig(t, "ok"), Program{})
		var se *StartError
		if !errors.Is(err, ErrAlreadyRunning) || errors.As(err, &se) {
			t.Fatalf("got %#v", err)
		}
	})
}

// Audit 52, A52-P3: when the monitor connection breaks while VICE runs on,
// Lost says so and Stop kills VICE at once instead of waiting StopTimeout
// for a quit it cannot send.
func TestStopAfterLostMonitorKillsAtOnce(t *testing.T) {
	cfg := fakeConfig(t, "keepalive")
	cfg.StopTimeout = 20 * time.Second
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	select {
	case <-s.Lost():
		t.Fatal("lost before the break")
	default:
	}
	_ = s.Client().Close() // the connection breaks; the fake runs on
	select {
	case <-s.Lost():
	case <-time.After(5 * time.Second):
		t.Fatal("Lost not closed")
	}
	select {
	case <-s.Exited():
		t.Fatal("the fake should run on without its client")
	case <-time.After(100 * time.Millisecond):
	}
	start := time.Now()
	if err := s.Stop(); !errors.Is(err, ErrKilled) {
		t.Fatalf("Stop: %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("Stop took %v", d)
	}
	waitFor(t, func() bool { return Active() == nil })
}

func TestLastLine(t *testing.T) {
	for in, want := range map[string]string{
		"":                 "",
		"one":              "one",
		"a\nb\n":           "b",
		"a\r\nb\r\n  \r\n": "b",
		"\n\n":             "",
	} {
		if got := lastLine(in); got != want {
			t.Errorf("lastLine(%q) = %q, want %q", in, got, want)
		}
	}
	if got := detailText("x\ty\x1b" + strings.Repeat("z", 300)); len([]rune(got)) != maxDetail+1 || strings.ContainsAny(got, "\t\x1b") {
		t.Errorf("detailText: %q", got)
	}
}
