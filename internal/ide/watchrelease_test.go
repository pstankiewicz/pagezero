package ide

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/vice"
)

// releaseLog records, in order, what happens to the watches of a rig.
type releaseLog struct {
	mu  sync.Mutex
	log []string
}

func (l *releaseLog) add(s string) {
	l.mu.Lock()
	l.log = append(l.log, s)
	l.mu.Unlock()
}

func (l *releaseLog) get() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.log...)
}

// releasingWatch is a watch that can hand the emulator over, like
// *debugger.BasicWatch.
type releasingWatch struct {
	name string
	log  *releaseLog
	err  error
}

func (w *releasingWatch) Close() {}

func (w *releasingWatch) Release(context.Context) error {
	w.log.add("release " + w.name)
	return w.err
}

// releaseRig is a rig whose BASIC runs are watched by releasingWatches; the
// release of the n-th watch (from 1) fails with errs[n-1] when set.
func releaseRig(t *testing.T, errs ...error) (*rig, *releaseLog) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	log := &releaseLog{}
	n := 0
	r.ctl.deps.WatchBasic = func(ctx context.Context, s Session, opt debugger.BasicWatchOptions) (BasicWatcher, error) {
		n++
		w := &releasingWatch{name: string(rune('0' + n)), log: log}
		if n <= len(errs) {
			w.err = errs[n-1]
		}
		log.add("watch " + w.name)
		return w, nil
	}
	r.ctl.deps.StartProgram = func(ctx context.Context, s Session, path string) error {
		log.add("start")
		return nil
	}
	return r, log
}

// A run that reuses the emulator ends the watch of the last run before it
// sets its own: a watch that was only closed kept reading the monitor's
// events, so the second run's errors were never reported.
func TestReusedRunReleasesTheOldWatchFirst(t *testing.T) {
	r, log := releaseRig(t)
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	seq := r.ctl.Status().Seq
	r.start(true)
	r.wait("second run", func(st Status) bool { return idle(st) && st.Kind == KindRunning && st.Seq > seq })
	if len(r.sessions) != 0 {
		t.Fatal("a second emulator was started")
	}
	select {
	case <-s1.exited:
		t.Fatal("the reused emulator was stopped")
	default:
	}
	want := []string{"watch 1", "start", "release 1", "watch 2", "start"}
	if got := log.get(); len(got) != len(want) || got[2] != want[2] || got[3] != want[3] || got[4] != want[4] {
		t.Fatalf("order %q, want %q", got, want)
	}
}

// A watch that cannot let go of the emulator (it is stuck in a stop) makes
// the run start a fresh one instead of sharing the monitor's events.
func TestRunLaunchesWhenTheOldWatchCannotBeReleased(t *testing.T) {
	r, log := releaseRig(t, errors.New("stuck"))
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	seq := r.ctl.Status().Seq
	r.start(true)
	var s2 *fakeSession
	select {
	case s2 = <-r.sessions:
	case <-time.After(10 * time.Second):
		t.Fatal("no second emulator was started")
	}
	r.wait("second run", func(st Status) bool { return idle(st) && st.Kind == KindRunning && st.Seq > seq })
	if s2 == s1 {
		t.Fatal("the emulator was reused")
	}
	select {
	case <-s1.exited:
	default:
		t.Fatal("the first emulator was not stopped")
	}
	if got := log.get(); len(got) != 5 || got[2] != "release 1" || got[3] != "watch 2" {
		t.Fatalf("order %q", got)
	}
}

// After a machine code run whose watch saw an error (a jammed CPU, a stack
// running wild) the next run starts a fresh emulator; after a clean run it
// reuses the open one.
func TestMachineRunAfterAnErrorStartsAFreshEmulator(t *testing.T) {
	r, opts, starts := machineRig(t, nil)
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	s1 := <-r.sessions
	<-starts
	opt := <-opts
	seq := r.ctl.Status().Seq
	r.start(true)
	r.wait("clean rerun", func(st Status) bool { return idle(st) && st.Kind == KindRunning && st.Seq > seq })
	if len(r.sessions) != 0 {
		t.Fatal("a clean run did not reuse the emulator")
	}
	<-starts
	opt = <-opts
	opt.Notify(debugger.MachineEvent{Kind: debugger.MachineJAM, PC: 0x080E, Caller: -1, From: -1})
	r.wait("the error", func(st Status) bool { return len(st.Runtime) == 1 })
	seq = r.ctl.Status().Seq
	r.start(true)
	select {
	case s2 := <-r.sessions:
		if s2 == s1 {
			t.Fatal("the same emulator")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the emulator of a failed run was reused")
	}
	r.wait("run after the error", func(st Status) bool { return idle(st) && st.Kind == KindRunning && st.Seq > seq })
	select {
	case <-s1.exited:
	default:
		t.Fatal("the failed emulator was not stopped")
	}
}

// The status says why the run waits when the old emulator is given up.
func TestReleaseFallbackIsSaidInTheStatus(t *testing.T) {
	r, _ := releaseRig(t, errors.New("stuck"))
	launch := r.ctl.deps.Launch
	var mu sync.Mutex
	var said []bool
	r.ctl.deps.Launch = func(ctx context.Context, cfg vice.Config, p vice.Program) (Session, error) {
		mu.Lock()
		said = append(said, r.ctl.Status().ReleaseFailed)
		mu.Unlock()
		return launch(ctx, cfg, p)
	}
	r.start(true)
	r.wait("first run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	<-r.sessions
	seq := r.ctl.Status().Seq
	r.start(true)
	<-r.sessions
	st := r.wait("second run", func(st Status) bool { return idle(st) && st.Kind == KindRunning && st.Seq > seq })
	mu.Lock()
	defer mu.Unlock()
	if len(said) != 2 || said[0] || !said[1] || st.ReleaseFailed {
		t.Fatalf("said at launch %v, after %v", said, st.ReleaseFailed)
	}
}

// Only the run right after a fault starts fresh: a later run that is not
// watched forgets the fault, and the next watched one reuses the emulator.
func TestFaultIsForgottenByAnyLaterRun(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.ctl.mu.Lock()
	r.ctl.runGen, r.ctl.faultGen = 3, 3
	r.ctl.mu.Unlock()
	r.start(true)
	r.wait("run", func(st Status) bool { return idle(st) && st.Kind == KindRunning })
	r.ctl.mu.Lock()
	fg := r.ctl.faultGen
	r.ctl.mu.Unlock()
	if fg != 0 || r.ctl.takeFault() {
		t.Fatalf("fault kept: %d", fg)
	}
	r.ctl.Shutdown()
}
