package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/examples"
	"pagezero/internal/gametest"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// TestRealVICERecordGame records a game test the way the user does, through
// the commands of the menu, on the example sprite-joystick that was never
// built: Record Game Test builds it, starts it in VICE (with the sound off,
// whatever the settings say), the program shows in the emulator at the
// machine's real speed, Add Screen Assertion and Stop Recording write the
// test file, and Run 6502 Tests replays it and passes. It opens emulator
// windows, so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ui/ -run RealVICERecordGame -v
func TestRealVICERecordGame(t *testing.T) {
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
	var mu sync.Mutex
	var launches []vice.Config
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default() // sound on
		s.Vice["c64"] = exe
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (ide.Session, error) {
		mu.Lock()
		launches = append(launches, cfg)
		mu.Unlock()
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		return vice.Launch(ctx, cfg, prog)
	}
	dir := filepath.Join(t.TempDir(), "sj")
	if err := examples.Extract("sprite-joystick", dir); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, dir, &deps)
	defer h.s.ctl.Shutdown()
	s := h.s
	if s.ctl.Status().Result != nil {
		t.Fatal("the project was built before the test")
	}

	// What the probe saw, at frames 50 (the time) and 150 (the time and the screen).
	type look struct {
		at50, at150 time.Time
		disp        binmon.Display
		err         error
	}
	var seen look
	got := make(chan struct{})
	s.gt.probe = func(ctx context.Context, c *binmon.Client, frame int) {
		switch frame {
		case 50:
			seen.at50 = time.Now()
		case 150:
			seen.at150 = time.Now()
			seen.disp, seen.err = c.DisplayGet(ctx, true)
			close(got)
		}
	}

	wait := func(what string, d time.Duration, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			h.frame()
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; status %q", what, s.status)
	}

	s.runCommand(ide.CmdGameTestRecord)
	if !s.gt.recBuild {
		t.Fatalf("Record Game did not start a build; status %q", s.status)
	}
	wait("the recording", 60*time.Second, func() bool { return s.gt.rec != nil })
	if s.status != s.tr.T("gt_recording") {
		t.Errorf("status %q", s.status)
	}
	select {
	case <-got:
	case <-time.After(60 * time.Second):
		t.Fatal("the recording did not reach frame 150")
	}
	if seen.err != nil {
		t.Fatal(seen.err)
	}
	t.Logf("100 frames in %v", seen.at150.Sub(seen.at50))
	// Real speed: 100 PAL frames take two seconds (without pacing they took
	// half a second; with the sound on, almost eight).
	if d := seen.at150.Sub(seen.at50); d < 1800*time.Millisecond || d > 6*time.Second {
		t.Errorf("100 frames took %v, want about 2 s", d)
	}
	// The screen shows the program: the border and the background, the
	// text of the BASIC start and the white sprite, and little black.
	dp := seen.disp
	w, hgt := int(dp.DebugWidth), int(dp.DebugHeight)
	if w == 0 || hgt == 0 || len(dp.Pixels) < w*hgt {
		t.Fatalf("display %dx%d with %d bytes", w, hgt, len(dp.Pixels))
	}
	colours := map[byte]int{}
	n := 0
	for y := int(dp.InnerY); y < int(dp.InnerY)+int(dp.InnerHeight) && y < hgt; y++ {
		for x := int(dp.InnerX); x < int(dp.InnerX)+int(dp.InnerWidth) && x < w; x++ {
			colours[dp.Pixels[y*w+x]&15]++
			n++
		}
	}
	if len(colours) < 3 || colours[0]*2 > n || colours[1] == 0 {
		t.Fatalf("the screen does not show the program: colours %v of %d pixels", colours, n)
	}

	s.runCommand(ide.CmdGameTestAddAssert)
	time.Sleep(200 * time.Millisecond)
	s.runCommand(ide.CmdGameTestStop)
	wait("the test file", 30*time.Second, func() bool { return s.gt.rec == nil })
	if !strings.Contains(s.status, "tests/play.gametest.toml") {
		t.Fatalf("status %q does not say where the test is", s.status)
	}
	data, err := os.ReadFile(filepath.Join(dir, "tests", "play.gametest.toml"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := gametest.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Frames < 150 || len(rec.Asserts) < 2 {
		t.Fatalf("recorded %d frames and %d assertions:\n%s", rec.Frames, len(rec.Asserts), data)
	}

	// The game tests' emulator runs without sound although the settings
	// have it on.
	mu.Lock()
	for _, c := range launches {
		if !c.Mute {
			t.Errorf("a game test emulator was started with the sound on")
		}
	}
	mu.Unlock()

	// The replay passes.
	s.runGameTests()
	wait("the replay", 120*time.Second, func() bool { return !s.gt.running })
	if len(s.gt.probs) != 1 || s.gt.probs[0].Key != "gt_pass" || s.gt.probs[0].Severity != toolchain.Info {
		t.Fatalf("replay: %+v", s.gt.probs)
	}
}
