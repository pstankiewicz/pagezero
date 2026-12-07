package vice

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Real-VICE tests open an emulator window, so they run only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/vice/ -run Real -v
//
// and x64sc (x64sc.exe) is on PATH. No ROM files are needed or used here:
// VICE brings its own. Sound is always the dummy device, because VICE can
// hang in audio initialisation.

func realConfig(t *testing.T) Config {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	return Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
}

// spin is "10 GOTO 10" as a PRG: load address $0801, then the BASIC line.
var spin = []byte{0x01, 0x08, 0x0A, 0x08, 0x0A, 0x00, 0x89, 0x20, 0x31, 0x30, 0x00, 0x00, 0x00}

func TestRealVICELaunchPingQuit(t *testing.T) {
	cfg := realConfig(t)
	dir := filepath.Join(t.TempDir(), "with space") // paths with spaces must work
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	prg := filepath.Join(dir, "spin.prg")
	if err := os.WriteFile(prg, spin, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, video := range []Video{PAL, NTSC} {
		t.Run(video.String(), func(t *testing.T) {
			cfg := cfg
			cfg.Video = video
			s, err := Launch(context.Background(), cfg, Program{Path: prg})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			if err := s.LifetimeErr(); err != nil {
				t.Errorf("lifetime: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := s.Client().Ping(ctx); err != nil {
				t.Fatal(err)
			}
			// A second session is refused while this one lives.
			if _, err := Launch(ctx, cfg, Program{}); err != ErrAlreadyRunning {
				t.Fatalf("second launch: %v", err)
			}
			if err := s.Stop(); err != nil {
				t.Fatalf("stop: %v", err)
			}
			select {
			case <-s.Exited():
			default:
				t.Fatal("emulator still running after Stop")
			}
		})
	}
}

func TestRealVICEDiesWithoutMonitorSession(t *testing.T) {
	cfg := realConfig(t)
	s, err := Launch(context.Background(), cfg, Program{}) // no program: just the emulator
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	// The monitor connection ends when the emulator is killed behind our back.
	_ = s.cmd.Process.Kill()
	select {
	case <-s.Client().Done():
	case <-time.After(10 * time.Second):
		t.Fatal("client did not notice the hang-up")
	}
	select {
	case <-s.Exited():
	case <-time.After(10 * time.Second):
		t.Fatal("exit not noticed")
	}
	if err := s.Stop(); err != nil {
		t.Fatalf("stop after death: %v", err)
	}
}
