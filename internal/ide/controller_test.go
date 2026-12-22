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
	"pagezero/internal/build/builtin"
	"pagezero/internal/debugger"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
)

// fakeSession is an emulator that ends when told to.
type fakeSession struct {
	exited  chan struct{}
	once    sync.Once
	exitErr error
	output  string
	stops   int
	mu      sync.Mutex
}

func newFakeSession() *fakeSession { return &fakeSession{exited: make(chan struct{})} }

func (f *fakeSession) end(err error, out string) {
	f.once.Do(func() { f.exitErr, f.output = err, out; close(f.exited) })
}
func (f *fakeSession) Stop() error {
	f.mu.Lock()
	f.stops++
	f.mu.Unlock()
	f.end(nil, "")
	return nil
}
func (f *fakeSession) Exited() <-chan struct{} { return f.exited }
func (f *fakeSession) ExitErr() error          { return f.exitErr }
func (f *fakeSession) Output() string          { return f.output }

type rig struct {
	t        *testing.T
	ctl      *Controller
	proj     *project.Project
	set      settings.Settings
	setErr   error
	launches chan vice.Config
	progs    chan vice.Program // what each launch was asked to start
	loaderFn func(ctx context.Context, s Session, loader string) error
	loaded   chan string // "wait:<loader>" and "run:<prg>", in order
	sessions chan *fakeSession
	launchFn func(ctx context.Context) (Session, error) // overrides the default fake launch
	buildFn  func(ctx context.Context) error            // runs before the real build
	attachFn func(opt debugger.Options) (DebugSession, error)
}

func newRig(t *testing.T, files map[string]string, toml string) *rig {
	t.Helper()
	root := t.TempDir()
	files[project.FileName] = toml
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, proj: p, set: settings.Default(), launches: make(chan vice.Config, 8), progs: make(chan vice.Program, 8), loaded: make(chan string, 8), sessions: make(chan *fakeSession, 8)}
	exe := filepath.Join(t.TempDir(), "x64sc.exe")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.set.Vice["c64"] = exe
	deps := Deps{
		LoadSettings: func() (settings.Settings, error) { return r.set, r.setErr },
		SettingsPath: func() (string, error) { return "/cfg/settings.toml", nil },
		Build: func(ctx context.Context, p *project.Project, target string, o build.Options) (*build.Result, error) {
			if r.buildFn != nil {
				if err := r.buildFn(ctx); err != nil {
					return nil, err
				}
			}
			return build.Build(ctx, p, target, o)
		},
		Launch: func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
			r.launches <- cfg
			r.progs <- prog
			if r.launchFn != nil {
				return r.launchFn(ctx)
			}
			s := newFakeSession()
			r.sessions <- s
			return s, nil
		},
		Attach: func(ctx context.Context, s Session, opt debugger.Options) (DebugSession, error) {
			if r.attachFn == nil {
				return nil, errors.New("no debugger")
			}
			return r.attachFn(opt)
		},
		Shutdown:  func() error { return nil },
		Compilers: builtin.Compilers(),
		WaitLoader: func(ctx context.Context, s Session, loader string) error {
			r.loaded <- "wait:" + loader
			if r.loaderFn != nil {
				return r.loaderFn(ctx, s, loader)
			}
			return nil
		},
		RunLoaded: func(ctx context.Context, s Session, prg string) error {
			r.loaded <- "run:" + prg
			return nil
		},
	}
	r.ctl = NewController(deps, nil)
	t.Cleanup(r.ctl.Shutdown) // stops the fake sessions, so their watchers end
	return r
}

const basicProject = "[[targets]]\nsources = [\"a.bas\"]\n"

// wait polls the status until cond holds.
func (r *rig) wait(what string, cond func(Status) bool) Status {
	r.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if st := r.ctl.Status(); cond(st) {
			return st
		}
		time.Sleep(2 * time.Millisecond)
	}
	r.t.Fatalf("timed out waiting for %s; status %+v", what, r.ctl.Status())
	return Status{}
}

func (r *rig) start(run bool) {
	r.t.Helper()
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: run}); err != nil {
		r.t.Fatal(err)
	}
}

func idle(st Status) bool { return !st.Busy }

func TestBuildSuccess(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(false)
	st := r.wait("build", idle)
	if st.Kind != KindBuilt || st.Result == nil || !st.Result.OK || st.Result.LoadAddress != 0x0801 || st.Result.Size < 5 {
		t.Fatalf("status %+v", st)
	}
	if st.Errors != 0 || st.DiagSeq == 0 {
		t.Fatalf("status %+v", st)
	}
	select {
	case <-r.launches:
		t.Fatal("a plain build launched VICE")
	default:
	}
}

func TestBuildFailureHasProblems(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n10 print 2\n"}, basicProject)
	r.start(false)
	st := r.wait("build", idle)
	if st.Kind != KindBuildFailed || st.Errors != 1 || len(st.Diagnostics) == 0 || st.Diagnostics[0].File != "a.bas" {
		t.Fatalf("status %+v", st)
	}
}

func TestOneBuildAtATimeAndCancel(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	started := make(chan struct{})
	r.buildFn = func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	r.start(false)
	<-started
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second Start returned %v, want ErrBusy", err)
	}
	if !r.ctl.Stop() {
		t.Fatal("Stop found nothing to stop")
	}
	st := r.wait("cancel", idle)
	if st.Kind != KindCancelled {
		t.Fatalf("status %+v", st)
	}
	if r.ctl.Stop() {
		t.Fatal("Stop with nothing running reported true")
	}
	// A new build can start after the cancelled one.
	r.buildFn = nil
	r.start(false)
	if st := r.wait("rebuild", idle); st.Kind != KindBuilt {
		t.Fatalf("status %+v", st)
	}
}

func TestSettingsError(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.setErr = errors.New("bad settings")
	r.start(false)
	st := r.wait("error", idle)
	var se *SettingsError
	if st.Kind != KindError || !errors.As(st.Err, &se) || se.Path != "/cfg/settings.toml" {
		t.Fatalf("status %+v", st)
	}
}

func TestRunLaunchesWithSettings(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Emulator = settings.Emulator{Video: "ntsc", WarpUntilStart: true}
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if !st.Running || st.Result == nil || !st.Result.OK {
		t.Fatalf("status %+v", st)
	}
	cfg := <-r.launches
	if cfg.Video != vice.NTSC || !cfg.WarpUntilStart || cfg.Exe != r.set.Vice["c64"] || len(cfg.ExtraArgs) != 0 || cfg.WorkDir != r.proj.Root {
		t.Fatalf("config %+v", cfg)
	}
}

func TestRunDoesNotLaunchAfterFailedBuild(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print \"{nope}\"\n"}, basicProject)
	r.start(true)
	if st := r.wait("failed", idle); st.Kind != KindBuildFailed {
		t.Fatalf("status %+v", st)
	}
	select {
	case <-r.launches:
		t.Fatal("VICE was launched after a failed build")
	default:
	}
}

func TestNoViceNamesKeyAndFile(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Vice = map[string]string{"c64": filepath.Join(t.TempDir(), "missing", "x64sc")}
	r.start(true)
	st := r.wait("no vice", idle)
	if st.Kind != KindNoVice || st.SettingsKey != "vice.c64" || st.SettingsPath != "/cfg/settings.toml" {
		t.Fatalf("status %+v", st)
	}
	if st.Result == nil || !st.Result.OK {
		t.Fatal("the build result should be kept")
	}
}

func TestSecondRunStopsFirst(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	first := <-r.sessions
	r.start(true)
	r.wait("second launch", func(st Status) bool { return st.Kind == KindRunning && !st.Busy && len(r.sessions) == 1 })
	second := <-r.sessions
	if first == second {
		t.Fatal("same session twice")
	}
	first.mu.Lock()
	defer first.mu.Unlock()
	if first.stops != 1 {
		t.Fatalf("first session stopped %d times", first.stops)
	}
}

func TestStopEndsSession(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	s := <-r.sessions
	if !r.ctl.Stop() {
		t.Fatal("nothing stopped")
	}
	r.wait("stopped", func(st Status) bool { return st.Kind == KindStopped })
	select {
	case <-s.Exited():
	default:
		t.Fatal("session still running")
	}
	// Stopping on purpose is not a crash: no problems were added.
	if len(r.ctl.Status().Diagnostics) != 0 {
		t.Fatalf("diagnostics %+v", r.ctl.Status().Diagnostics)
	}
}

func TestViceCrashDoesNotAffectIDE(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	s := <-r.sessions
	s.end(errors.New("signal: segmentation fault"), "starting\nSegmentation \x1b[31mfault\x00\n")
	st := r.wait("crash", func(st Status) bool { return st.Kind == KindCrashed })
	if st.Running {
		t.Fatalf("status %+v", st)
	}
	var last toolchain.Diagnostic
	for _, d := range st.Diagnostics {
		if d.Tool == "vice" {
			last = d
		}
	}
	if last.Message != "Segmentation  [31mfault" {
		t.Fatalf("last vice problem %q (all %+v)", last.Message, st.Diagnostics)
	}
	// The IDE can build again.
	r.start(false)
	if st := r.wait("rebuild", idle); st.Kind != KindBuilt {
		t.Fatalf("status %+v", st)
	}
}

func TestViceClosedByUser(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	(<-r.sessions).end(nil, "")
	r.wait("exited", func(st Status) bool { return st.Kind == KindExited && !st.Running })
}

func TestLaunchFailureShowsOutput(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.launchFn = func(context.Context) (Session, error) {
		return nil, errors.New("vice: starting the emulator: exit status 1\nemulator output:\ncannot open display")
	}
	r.start(true)
	st := r.wait("crash", idle)
	if st.Kind != KindCrashed || len(st.Diagnostics) == 0 || st.Diagnostics[len(st.Diagnostics)-1].Message != "cannot open display" {
		t.Fatalf("status %+v", st)
	}
}

func TestLaunchRetriesWhileSlotIsFreed(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	tries := 0
	r.launchFn = func(context.Context) (Session, error) {
		tries++
		if tries < 3 {
			return nil, vice.ErrAlreadyRunning
		}
		return newFakeSession(), nil
	}
	r.start(true)
	if st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy }); tries != 3 {
		t.Fatalf("tries %d, status %+v", tries, st)
	}
}

func TestShutdownStopsSessionAndBlocksStart(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	s := <-r.sessions
	r.ctl.Shutdown()
	select {
	case <-s.Exited():
	default:
		t.Fatal("Shutdown did not stop the session")
	}
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("Start after Shutdown = %v", err)
	}
}

func TestBuildPanicIsContained(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.buildFn = func(context.Context) error { panic("boom") }
	r.start(false)
	st := r.wait("error", idle)
	if st.Kind != KindError || st.Err == nil {
		t.Fatalf("status %+v", st)
	}
}

// slowStop is an emulator that needs a while to end.
type slowStop struct {
	*fakeSession
	d time.Duration
}

func (s *slowStop) Stop() error {
	time.Sleep(s.d)
	return s.fakeSession.Stop()
}

// A late "Stopped" of an old emulator does not overwrite the status of a
// run that started meanwhile.
func TestLateStoppedDoesNotOverwriteNewRun(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	first := true
	r.launchFn = func(context.Context) (Session, error) {
		if first {
			first = false
			return &slowStop{newFakeSession(), 500 * time.Millisecond}, nil
		}
		return newFakeSession(), nil
	}
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	r.ctl.Stop()
	r.start(true)
	r.wait("running again", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	time.Sleep(900 * time.Millisecond)
	if st := r.ctl.Status(); st.Kind != KindRunning {
		t.Fatalf("kind %v after the old emulator ended", st.Kind)
	}
}
