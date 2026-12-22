package ide

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/vice"
)

// Audit 52, A52-P1: Shutdown waits for a launch in flight to finish its
// clean-up (it kills the half-started emulator) before it returns.
func TestShutdownWaitsForLaunchInFlight(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	inLaunch := make(chan struct{})
	var cleaned atomic.Bool
	r.launchFn = func(ctx context.Context) (Session, error) {
		close(inLaunch)
		<-ctx.Done()
		time.Sleep(300 * time.Millisecond) // kills and waits for the emulator
		cleaned.Store(true)
		return nil, ctx.Err()
	}
	r.start(true)
	<-inLaunch
	r.ctl.Shutdown()
	if !cleaned.Load() {
		t.Fatal("Shutdown returned while the launch was still ending")
	}
}

// lostSession is a fake VICE whose monitor connection can break.
type lostSession struct {
	*fakeSession
	lost chan struct{}
}

func (l *lostSession) Lost() <-chan struct{} { return l.lost }

func shortLostGrace(t *testing.T) {
	old := monitorLostGrace
	monitorLostGrace = 50 * time.Millisecond
	t.Cleanup(func() { monitorLostGrace = old })
}

// Audit 52, A52-P3: a monitor connection that breaks while VICE runs on
// ends the session (VICE is stopped) and the status says so.
func TestLostMonitorEndsSession(t *testing.T) {
	shortLostGrace(t)
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	ls := &lostSession{fakeSession: newFakeSession(), lost: make(chan struct{})}
	r.launchFn = func(context.Context) (Session, error) { return ls, nil }
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	close(ls.lost)
	st := r.wait("lost", func(st Status) bool { return st.Kind == KindError })
	if !errors.Is(st.Err, ErrVICEMonitorLost) || st.Running {
		t.Fatalf("status %+v", st)
	}
	select {
	case <-ls.Exited():
	default:
		t.Fatal("VICE was not stopped")
	}
	ls.mu.Lock()
	stops := ls.stops
	ls.mu.Unlock()
	if stops != 1 {
		t.Fatalf("stops %d", stops)
	}
}

// A VICE that closes by itself closes its monitor first: that is an exit,
// not a lost connection.
func TestLostMonitorThenExitIsAnExit(t *testing.T) {
	shortLostGrace(t)
	monitorLostGrace = 2 * time.Second
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	ls := &lostSession{fakeSession: newFakeSession(), lost: make(chan struct{})}
	r.launchFn = func(context.Context) (Session, error) { return ls, nil }
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	close(ls.lost)
	time.Sleep(20 * time.Millisecond)
	ls.end(nil, "")
	st := r.wait("exited", func(st Status) bool { return st.Kind == KindExited })
	if st.Running {
		t.Fatalf("status %+v", st)
	}
}

// A Stop by the user also closes the monitor: no lost-connection status.
func TestStopIsNotALostMonitor(t *testing.T) {
	shortLostGrace(t)
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	ls := &lostSession{fakeSession: newFakeSession(), lost: make(chan struct{})}
	r.launchFn = func(context.Context) (Session, error) { return ls, nil }
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	close(ls.lost)
	r.ctl.Stop()
	r.wait("stopped", func(st Status) bool { return st.Kind == KindStopped })
	time.Sleep(150 * time.Millisecond)
	if st := r.ctl.Status(); st.Kind != KindStopped {
		t.Fatalf("status %+v", st)
	}
}

// Audit 52, A52-P4: a run right after Stop of an emulator that takes longer
// to end than the old fixed retry (about 1 s) waits for it and starts.
func TestRunWaitsForSlowStop(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	first := &slowStop{fakeSession: newFakeSession(), d: 1500 * time.Millisecond}
	var busyTries atomic.Int32
	n := 0
	r.launchFn = func(context.Context) (Session, error) {
		n++
		if n == 1 {
			return first, nil
		}
		select {
		case <-first.Exited():
		default:
			busyTries.Add(1)
			return nil, vice.ErrAlreadyRunning // the slot is still held
		}
		return newFakeSession(), nil
	}
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	r.ctl.Stop()
	r.start(true)
	st := r.wait("running again", func(st Status) bool {
		return !st.Busy && st.Kind != KindLaunching && st.Kind != KindBuilding && st.Kind != KindBuilt
	})
	if st.Kind != KindRunning {
		t.Fatalf("status %+v", st)
	}
	if busyTries.Load() != 0 {
		t.Fatalf("launched %d times while the old emulator still ended", busyTries.Load())
	}
}
