package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/project"
	"pagezero/internal/vice"
)

func (cf *comfort) nStarted() int {
	cf.mu.Lock()
	defer cf.mu.Unlock()
	return len(cf.started)
}

// comfort records what the controller asks of the emulator.
type comfort struct {
	mu      sync.Mutex
	started []string
	resets  int
	sounds  []bool
	saved   []vice.Geometry
	builds  int
}

func (r *rig) comfort() *comfort {
	cf := &comfort{}
	d := &r.ctl.deps
	prev := d.Build
	d.Build = func(ctx context.Context, p *project.Project, target string, o build.Options) (*build.Result, error) {
		cf.mu.Lock()
		cf.builds++
		cf.mu.Unlock()
		return prev(ctx, p, target, o)
	}
	d.StartProgram = func(ctx context.Context, s Session, path string) error {
		cf.mu.Lock()
		cf.started = append(cf.started, filepath.Base(path))
		cf.mu.Unlock()
		return nil
	}
	d.ResetMachine = func(context.Context, Session) error {
		cf.mu.Lock()
		cf.resets++
		cf.mu.Unlock()
		return nil
	}
	d.SetSound = func(_ context.Context, _ Session, on bool) error {
		cf.mu.Lock()
		cf.sounds = append(cf.sounds, on)
		cf.mu.Unlock()
		return nil
	}
	return cf
}

func TestRunReusesTheEmulator(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	cf := r.comfort()
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	r.start(true)
	r.wait("second run", func(st Status) bool { return idle(st) && st.Kind == KindRunning && cf.nStarted() == 1 })
	if len(r.launches) != 1 {
		t.Fatalf("launches pending %d, want only the first", len(r.launches))
	}
	select {
	case <-s1.exited:
		t.Fatal("the first emulator was stopped")
	default:
	}
	if len(r.sessions) != 0 {
		t.Fatal("a second emulator was started")
	}
	if !r.ctl.SessionRunning() {
		t.Fatal("no session after a reused run")
	}
	// The user closing the window is still noticed after a reuse.
	s1.end(nil, "")
	r.wait("exit", func(st Status) bool { return st.Kind == KindExited })
}

func TestRunDoesNotReuseWhenOff(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Emulator.Reuse = false
	cf := r.comfort()
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	r.start(true)
	s2 := <-r.sessions
	r.wait("second run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	if s2 == s1 || cf.nStarted() != 0 {
		t.Fatal("reused with reuse off")
	}
	select {
	case <-s1.exited:
	default:
		t.Fatal("the first emulator was not stopped")
	}
}

func TestRunDoesNotReuseAfterOptionsChange(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.comfort()
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	r.set.Emulator.Video = "ntsc"
	r.start(true)
	s2 := <-r.sessions
	r.wait("second run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	if s1 == s2 {
		t.Fatal("reused across a video change")
	}
	select {
	case <-s1.exited:
	default:
		t.Fatal("the old emulator is still running")
	}
}

func TestRestartBuildsFirstThenResetsAndStarts(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	cf := r.comfort()
	if err := r.ctl.Restart(); !errors.Is(err, ErrNoSession) {
		t.Fatalf("restart without a session: %v", err)
	}
	r.start(true)
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	<-r.sessions
	builds := cf.builds
	if err := r.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	r.wait("restart", func(st Status) bool { return idle(st) && st.Kind == KindRunning && cf.nStarted() == 1 })
	if cf.resets != 1 || cf.builds != builds+1 || len(r.sessions) != 0 || len(r.launches) != 1 {
		t.Fatalf("resets %d builds %d->%d sessions %d launches %d", cf.resets, builds, cf.builds, len(r.sessions), len(r.launches))
	}
	if cf.started[0] != "main.prg" && filepath.Ext(cf.started[0]) != ".prg" {
		t.Fatalf("started %q", cf.started[0])
	}
}

// A source edited since the run (for instance one Apply Changes refused) is
// in the program Restart starts.
func TestRestartStartsTheEditedSource(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.comfort()
	r.start(true)
	st := r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	<-r.sessions
	before, err := os.ReadFile(st.Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.proj.Root, "a.bas"), []byte("10 print 2222\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	st = r.wait("restart", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	after, err := os.ReadFile(st.Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) == string(after) {
		t.Fatal("restart ran the old build")
	}
}

// A failed build keeps the program running and starts nothing.
func TestRestartAfterFailedBuildKeepsRunning(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	cf := r.comfort()
	r.start(true)
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	<-r.sessions
	r.buildFn = func(context.Context) error { return errors.New("boom") }
	if err := r.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	r.wait("failed", func(st Status) bool { return idle(st) && st.Kind == KindError })
	if cf.resets != 0 || cf.nStarted() != 0 || !r.ctl.SessionRunning() {
		t.Fatalf("resets %d started %d running %v", cf.resets, cf.nStarted(), r.ctl.SessionRunning())
	}
}

func TestLaunchGetsComfortOptions(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Emulator.Sound = false
	r.ctl.deps.ReadWindow = func(context.Context, Session) (vice.Geometry, error) {
		return vice.Geometry{X: 11, Y: 22, W: 700, H: 500}, nil
	}
	r.ctl.deps.LoadWindow = func(m string) vice.Geometry {
		if m != "c64" {
			t.Errorf("window of %q", m)
		}
		return vice.Geometry{X: 1, Y: 2, W: 640, H: 480}
	}
	var saved []vice.Geometry
	var mu sync.Mutex
	r.ctl.deps.SaveWindow = func(_ string, g vice.Geometry) { mu.Lock(); saved = append(saved, g); mu.Unlock() }
	r.start(true)
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	cfg := <-r.launches
	if cfg.ConfirmOnExit || !cfg.Mute || cfg.Window != (vice.Geometry{X: 1, Y: 2, W: 640, H: 480}) {
		t.Fatalf("config %+v", cfg)
	}
	r.ctl.Stop()
	r.wait("stop", func(st Status) bool { return st.Kind == KindStopped })
	mu.Lock()
	defer mu.Unlock()
	if len(saved) != 1 || saved[0].X != 11 {
		t.Fatalf("saved %+v", saved)
	}

	// Remembering off: nothing is passed or read.
	r.set.Emulator.RememberWindow = false
	r.set.Emulator.ConfirmOnExit = true
	r.start(true)
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	cfg = <-r.launches
	if !cfg.ConfirmOnExit || cfg.Window.Valid() {
		t.Fatalf("config %+v", cfg)
	}
}

func TestToggleSound(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	cf := r.comfort()
	path := filepath.Join(t.TempDir(), "settings.toml")
	r.ctl.deps.SettingsPath = func() (string, error) { return path, nil }
	on, applied, err := r.ctl.ToggleSound()
	if err != nil || on || applied {
		t.Fatalf("no emulator: %v %v %v", on, applied, err)
	}
	r.set.Emulator.Sound = false // what the file now says
	r.start(true)
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	on, applied, err = r.ctl.ToggleSound()
	if err != nil || !on || !applied {
		t.Fatalf("running: %v %v %v", on, applied, err)
	}
	cf.mu.Lock()
	defer cf.mu.Unlock()
	if len(cf.sounds) == 0 || !cf.sounds[len(cf.sounds)-1] {
		t.Fatalf("sound calls %v", cf.sounds)
	}
}

func TestRestartUnderDebuggerKeepsTheDebugSession(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n20 print 2\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.ctl.Breakpoints.Toggle("a.bas", 2)
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	if fake.Count("Autostart") != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	builds := 0
	r.buildFn = func(context.Context) error { builds++; return nil }
	if err := r.ctl.Restart(); err != nil {
		t.Fatalf("restart under the debugger: %v", err)
	}
	r.wait("rebuilt", func(st Status) bool { return st.Debug.Active && !st.Busy && fake.Count("Autostart") == 2 })
	if builds != 1 {
		t.Fatalf("restart built %d times", builds)
	}
	if fake.Count("Autostart") != 2 {
		t.Fatalf("the program was not started again: %q", fake.Calls())
	}
	if st := r.ctl.Status(); !st.Debug.Active || st.Debug.Restarts != 1 {
		t.Fatalf("the debug session ended or the restart was not counted: %+v", st.Debug)
	}
	// The rebuild may move a line: the point is put again, once.
	if fake.Count("AddBreakpoint a.bas:2") != 2 || fake.Count("RemovePoint") != 1 {
		t.Fatalf("breakpoints were not kept: %q", fake.Calls())
	}
	r.ctl.Shutdown()
}

// A job with Program starts that PRG in the emulator and builds nothing.
func TestRunProgramStartsAFinishedPRGWithoutBuild(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	cf := r.comfort()
	prg := filepath.Join(t.TempDir(), "pic.prg")
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Program: prg}); err != nil {
		t.Fatal(err)
	}
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	<-r.sessions
	if cf.builds != 0 {
		t.Fatalf("%d builds", cf.builds)
	}
}

// R65C-R2: an emulator that ends while a reused run loads its program leaves
// "Exited", never "Running".
func TestReusedRunWithEmulatorGoneDuringTheLoadIsNotRunning(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.comfort()
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	r.ctl.deps.StartProgram = func(ctx context.Context, s Session, path string) error {
		s1.end(nil, "") // the user closes the window while the program loads
		<-s1.exited
		time.Sleep(50 * time.Millisecond) // the first watch has seen it and gone quiet
		return nil
	}
	r.start(true)
	r.wait("exit", func(st Status) bool { return st.Kind == KindExited })
	time.Sleep(100 * time.Millisecond)
	if k := r.ctl.Status().Kind; k != KindExited {
		t.Fatalf("status %v, want exited", k)
	}
	if r.ctl.SessionRunning() {
		t.Fatal("the dead session is still kept")
	}
}

// An emulator whose drive 8 was switched off is not reused (it would start
// the next program without drive 8); switched back on, it is.
func TestRunDoesNotReuseAfterDrive8Off(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	cf := r.comfort()
	r.ctl.deps.SetDrive8 = func(context.Context, Session, bool) error { return nil }
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	if err := r.ctl.SetDrive8(true); err != nil {
		t.Fatal(err)
	}
	if err := r.ctl.SetDrive8(false); err != nil {
		t.Fatal(err)
	}
	r.start(true)
	r.wait("reused after on", func(st Status) bool { return idle(st) && st.Kind == KindRunning && cf.nStarted() == 1 })
	if err := r.ctl.SetDrive8(true); err != nil {
		t.Fatal(err)
	}
	r.start(true)
	s2 := <-r.sessions
	r.wait("fresh after off", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	if s2 == s1 || cf.nStarted() != 1 {
		t.Fatal("reused after drive 8 was switched off")
	}
	select {
	case <-s1.exited:
	default:
		t.Fatal("the first emulator was not stopped")
	}
	// the new emulator has its drive: it is reused again
	r.start(true)
	r.wait("reused", func(st Status) bool { return idle(st) && st.Kind == KindRunning && cf.nStarted() == 2 })
}
