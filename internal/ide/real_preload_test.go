package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/settings"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// TestRealPreloadReusedEmulator runs a program with a preload twice in one
// emulator (plain runs reuse it), the second time with another preload byte:
// the second start must wait for its own load, not take what the first run
// left in $2D/$2E for it (audit 74, P1).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealPreloadReused -v
func TestRealPreloadReusedEmulator(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	toml := "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\npreload = [\"lib\"]\n" +
		"[[targets]]\nname = \"lib\"\nsources = [\"lib.asm\"]\n"
	r := newRig(t, map[string]string{
		"a.bas":   "10 poke 49152,peek(49664)\n",
		"lib.asm": "* = $c200\n!byte 77\n",
	}, toml)
	deps := DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		s.Emulator.Reuse = true
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		return vice.Launch(ctx, cfg, prog)
	}
	ctl := NewController(deps, nil)
	defer ctl.Shutdown()
	defer ctl.Stop()

	var first *vice.Session
	for i, want := range []byte{77, 99} {
		if i > 0 {
			if err := os.WriteFile(filepath.Join(r.proj.Root, "lib.asm"), []byte("* = $c200\n!byte 99\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := ctl.Start(Job{Project: r.proj, Target: "main", Run: true}); err != nil {
			t.Fatal(err)
		}
		waitStatus(t, ctl, func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
		s := vice.Active()
		if s == nil {
			t.Fatal("no active session")
		}
		if i == 0 {
			first = s
		} else if s != first {
			t.Fatal("the second run did not reuse the emulator; the test would prove nothing")
		}
		deadline := time.Now().Add(40 * time.Second)
		var got byte
		for time.Now().Before(deadline) && got != want {
			time.Sleep(300 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			m, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Start: 0xC000, End: 0xC000})
			_ = s.Client().Resume(ctx)
			cancel()
			if err == nil {
				got = m[0]
			}
		}
		if got != want {
			t.Fatalf("run %d: $C000 = %d, want %d", i+1, got, want)
		}
	}
}
