package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// TestRealVICERunTwiceAndStop builds a BASIC program, runs it in a real VICE,
// runs it again (the second run must replace the first) and stops it. The
// emulator reuse is off here: with it, the default, a second run takes over
// the first emulator instead (TestRealComfortReuseAndRestart). It opens an
// emulator window, so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run Real -v
//
// Sound is the dummy device, as in every test that starts VICE.
func TestRealVICERunTwiceAndStop(t *testing.T) {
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

	r := newRig(t, map[string]string{"a.bas": "10 print \"hello\"\n20 goto 10\n"}, basicProject)
	deps := DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		s.Emulator.Reuse = false
		return s, nil
	}
	var launched atomic.Int32
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		s, err := vice.Launch(ctx, cfg, prog)
		if err != nil {
			return nil, err
		}
		launched.Add(1)
		return s, nil
	}
	ctl := NewController(deps, nil)
	r.ctl = ctl
	defer ctl.Shutdown()

	running := func(st Status) bool { return st.Kind == KindRunning && !st.Busy }
	r.start(true)
	st := r.wait("first run", running)
	if st.Result == nil || !st.Result.OK {
		t.Fatalf("status %+v", st)
	}
	first := vice.Active()
	if first == nil {
		t.Fatal("no active session")
	}
	// The monitor answers, so this is a live VICE with our program.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := first.Client().Ping(ctx); err != nil {
		t.Fatal(err)
	}

	seq := st.Seq
	r.start(true)
	r.wait("second run", func(st Status) bool { return running(st) && st.Seq > seq && launched.Load() == 2 })
	select {
	case <-first.Exited():
	default:
		t.Fatal("the first session is still running after a second run")
	}
	if vice.Active() == first || vice.Active() == nil {
		t.Fatal("the second session is not the active one")
	}

	if !ctl.Stop() {
		t.Fatal("nothing stopped")
	}
	r.wait("stopped", func(st Status) bool { return st.Kind == KindStopped })
	if vice.Active() != nil {
		t.Fatal("a session is still active after Stop")
	}
}
