package ide

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"pagezero/internal/debugger"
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
