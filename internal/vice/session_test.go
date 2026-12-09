package vice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// writeFile makes a file under dir, a name with a space included.
func writeFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte{0x01, 0x08, 0, 0}, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestArgs(t *testing.T) {
	c := Config{ConfirmOnExit: true, SoundDevice: "dummy", ExtraArgs: []string{"-VICIIfilter", "0"}}
	got := c.args(4711, 0, Program{Path: "/my games/a.prg", Kind: KindPRG})
	want := []string{
		"-binarymonitor", "-binarymonitoraddress", "ip4://127.0.0.1:4711",
		"-sounddev", "dummy",
		"-model", "c64", "+warp", "-raminitrandomchance", "0", "+autostart-warp",
		"-autostartprgmode", "1",
		"-VICIIfilter", "0",
		"-autostart", "/my games/a.prg",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}

	c = Config{ConfirmOnExit: true, Video: NTSC, WarpUntilStart: true}
	got = c.args(1, 0, Program{Path: `C:\Users\me\my game.d64`, Kind: KindDisk})
	want = []string{
		"-binarymonitor", "-binarymonitoraddress", "ip4://127.0.0.1:1",
		"-model", "ntsc", "+warp", "-raminitrandomchance", "0", "-autostart-warp",
		"-autostart", `C:\Users\me\my game.d64`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}

	// A model name replaces the one derived from the video standard.
	got = Config{Video: NTSC, Model: "plus4"}.args(1, 0, Program{})
	if i := slices.Index(got, "-model"); i < 0 || got[i+1] != "plus4" {
		t.Fatalf("model: %q", got)
	}

	// No program: no autostart option at all.
	if got := (Config{}).args(1, 0, Program{}); slices.Contains(got, "-autostart") || slices.Contains(got, "-autostartprgmode") {
		t.Fatalf("autostart without a program: %q", got)
	}
	// No program, but a PRG autostarted later through the monitor: it is
	// injected as at launch.
	got = Config{InjectPRG: true}.args(1, 0, Program{})
	if i := slices.Index(got, "-autostartprgmode"); i < 0 || got[i+1] != "1" || slices.Contains(got, "-autostart") {
		t.Fatalf("inject later: %q", got)
	}
	// A disk launched at start keeps the drive.
	if got := (Config{InjectPRG: true}).args(1, 0, Program{Path: "a.d64", Kind: KindDisk}); slices.Contains(got, "-autostartprgmode") {
		t.Fatalf("inject with a disk: %q", got)
	}
}

func TestProgramResolve(t *testing.T) {
	dir := t.TempDir()
	prg := writeFile(t, dir, "My Game.PRG")
	d64 := writeFile(t, dir, "disk.d64")
	txt := writeFile(t, dir, "notes.txt")

	if p, err := (Program{Path: prg}).resolve(); err != nil || p.Kind != KindPRG {
		t.Errorf("prg: %+v, %v", p, err)
	}
	if p, err := (Program{Path: d64}).resolve(); err != nil || p.Kind != KindDisk {
		t.Errorf("d64: %+v, %v", p, err)
	}
	if _, err := (Program{Path: txt}).resolve(); err == nil {
		t.Error("a .txt was accepted")
	}
	if _, err := (Program{Path: filepath.Join(dir, "missing.prg")}).resolve(); err == nil {
		t.Error("a missing file was accepted")
	}
	if _, err := (Program{Path: dir}).resolve(); err == nil {
		t.Error("a directory was accepted")
	}
	// A relative path becomes absolute.
	t.Chdir(dir)
	if p, err := (Program{Path: "My Game.PRG"}).resolve(); err != nil || !filepath.IsAbs(p.Path) {
		t.Errorf("relative: %+v, %v", p, err)
	}
	// An explicit kind wins over the extension.
	if p, err := (Program{Path: txt, Kind: KindPRG}).resolve(); err != nil || p.Kind != KindPRG {
		t.Errorf("explicit kind: %+v, %v", p, err)
	}
}

func TestConfigValidate(t *testing.T) {
	dir := t.TempDir()
	exe := writeFile(t, dir, "x64sc")
	for name, c := range map[string]Config{
		"empty":    {},
		"relative": {Exe: "x64sc"},
		"missing":  {Exe: filepath.Join(dir, "nope")},
		"dir":      {Exe: dir},
		"video":    {Exe: exe, Video: 7},
		"nul":      {Exe: exe, ExtraArgs: []string{"a\x00b"}},
		"sound":    {Exe: exe, SoundDevice: "a\nb"},
		"model":    {Exe: exe, Model: "-x"},
	} {
		if err := c.validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := (&Config{Exe: exe}).validate(); err != nil {
		t.Error(err)
	}
}

func launchFake(t *testing.T, mode string, prog Program) (*Session, error) {
	t.Helper()
	cfg := fakeConfig(t, mode)
	s, err := Launch(context.Background(), cfg, prog)
	if err == nil {
		t.Cleanup(func() { _ = s.Stop() })
	}
	return s, err
}

func TestLaunchAndStop(t *testing.T) {
	dir := t.TempDir()
	prg := writeFile(t, dir, "my game.prg")
	argsFile := filepath.Join(dir, "args.txt")
	t.Setenv("PAGEZERO_FAKE_ARGS", argsFile)

	s, err := launchFake(t, "ok", Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	if Active() != s {
		t.Fatal("Active is not the session")
	}
	// The monitor is on loopback.
	if _, err := binmon.CheckAddr(s.Addr()); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(args), "\n")
	if !slices.Contains(lines, prg) || !slices.Contains(lines, "-autostartprgmode") {
		t.Fatalf("args: %q", lines)
	}
	// The connection works and Launch has let the emulation go: the
	// resume event is waiting.
	if err := s.Client().Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-s.Client().Events():
		if ev.Type != binmon.EvResumed {
			t.Fatalf("event %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no resume event")
	}

	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Exited():
	default:
		t.Fatal("process still running after Stop")
	}
	if err := s.ExitErr(); err != nil {
		t.Fatalf("exit: %v", err)
	}
	if err := s.Stop(); err != nil { // idempotent
		t.Fatal(err)
	}
	waitFor(t, func() bool { return Active() == nil })
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for range 500 {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met")
}

func TestOnlyOneSession(t *testing.T) {
	s, err := launchFake(t, "ok", Program{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Launch(context.Background(), fakeConfig(t, "ok"), Program{}); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second launch: %v", err)
	}
	if err := Shutdown(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return Active() == nil })
	s2, err := launchFake(t, "ok", Program{})
	if err != nil {
		t.Fatalf("launch after stop: %v", err)
	}
	if s2.PID() == s.PID() && s2.PID() == 0 {
		t.Fatal("no pid")
	}
}

func TestStopKillsAnEmulatorThatIgnoresQuit(t *testing.T) {
	cfg := fakeConfig(t, "ignorequit")
	cfg.StopTimeout = 300 * time.Millisecond
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := s.Stop(); !errors.Is(err, ErrKilled) {
		t.Fatalf("got %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	select {
	case <-s.Exited():
	default:
		t.Fatal("process survived the kill")
	}
	waitFor(t, func() bool { return Active() == nil })
}

func TestLaunchReportsEmulatorThatDiesAtStart(t *testing.T) {
	_, err := launchFake(t, "die", Program{})
	if err == nil {
		t.Fatal("no error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "cannot open ROM") || strings.Contains(msg, "\r") {
		t.Fatalf("emulator output missing or not normalised: %q", msg)
	}
	if Active() != nil {
		t.Fatal("slot not released")
	}
}

func TestLaunchTimesOutWhenMonitorNeverComesUp(t *testing.T) {
	cfg := fakeConfig(t, "silent")
	cfg.StartTimeout = 300 * time.Millisecond
	s, err := Launch(context.Background(), cfg, Program{})
	if err == nil {
		_ = s.Stop()
		t.Fatal("no error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if Active() != nil {
		t.Fatal("slot not released")
	}
	// The process was killed, so a new launch is possible at once.
	if s, err := launchFake(t, "ok", Program{}); err != nil {
		t.Fatalf("relaunch: %v", err)
	} else {
		_ = s.Stop()
	}
}

func TestLaunchHonoursContext(t *testing.T) {
	cfg := fakeConfig(t, "silent")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	if _, err := Launch(ctx, cfg, Program{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestLaunchRejectsBadInput(t *testing.T) {
	if _, err := Launch(context.Background(), Config{}, Program{}); err == nil {
		t.Error("empty config accepted")
	}
	cfg := fakeConfig(t, "ok")
	if _, err := Launch(context.Background(), cfg, Program{Path: filepath.Join(t.TempDir(), "x.prg")}); err == nil {
		t.Error("missing program accepted")
	}
	if Active() != nil {
		t.Error("slot taken by a rejected launch")
	}
}

// VICE runs in the given WorkDir, which is left as it is after the emulator
// ends (what the user saved from VICE stays); without one, in the user's
// home directory, never the IDE's working directory. A relative WorkDir is
// refused.
func TestLaunchWorkDir(t *testing.T) {
	cwdFile := filepath.Join(t.TempDir(), "cwd.txt")
	t.Setenv("PAGEZERO_FAKE_CWD", cwdFile)
	ranIn := func() string {
		t.Helper()
		wd, err := os.ReadFile(cwdFile)
		if err != nil {
			t.Fatal(err)
		}
		got, err := filepath.EvalSymlinks(string(wd))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	cfg := fakeConfig(t, "ok")
	cfg.WorkDir = t.TempDir()
	saved := filepath.Join(cfg.WorkDir, "snapshot.vsf")
	if err := os.WriteFile(saved, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(cfg.WorkDir)
	if got := ranIn(); got != want {
		t.Fatalf("VICE ran in %q, want %q", got, want)
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	<-s.Exited()
	if _, err := os.Stat(saved); err != nil {
		t.Fatalf("a file in the working directory is gone: %v", err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)        // os.UserHomeDir on Unix
	t.Setenv("USERPROFILE", home) // and on Windows
	s, err = launchFake(t, "ok", Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	want, _ = filepath.EvalSymlinks(home)
	if got := ranIn(); got != want {
		t.Fatalf("VICE ran in %q, want the home directory %q", got, want)
	}

	cfg.WorkDir = "relative"
	if _, err := Launch(context.Background(), cfg, Program{}); err == nil {
		t.Fatal("a relative working directory was accepted")
	}
}

func TestTail(t *testing.T) {
	var tl tail
	tl.Write([]byte("a\r\nb\r\n"))
	if got := tl.String(); got != "a\nb" {
		t.Fatalf("%q", got)
	}
	big := strings.Repeat("x", tailSize*3)
	tl.Write([]byte(big))
	tl.Write([]byte("END"))
	got := tl.String()
	if len(got) != tailSize || !strings.HasSuffix(got, "xEND") {
		t.Fatalf("len %d, tail %q", len(got), got[len(got)-5:])
	}
}
