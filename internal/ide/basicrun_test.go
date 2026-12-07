package ide

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
)

type fakeWatch struct{ closed bool }

func (w *fakeWatch) Close() { w.closed = true }

// watchRig is a rig whose plain BASIC runs are watched.
func watchRig(t *testing.T, files map[string]string, toml string, watchErr error) (*rig, chan debugger.BasicWatchOptions, chan string) {
	r := newRig(t, files, toml)
	opts := make(chan debugger.BasicWatchOptions, 4)
	starts := make(chan string, 4)
	r.ctl.deps.WatchBasic = func(ctx context.Context, s Session, opt debugger.BasicWatchOptions) (BasicWatcher, error) {
		opts <- opt
		if watchErr != nil {
			return nil, watchErr
		}
		return &fakeWatch{}, nil
	}
	r.ctl.deps.StartProgram = func(ctx context.Context, s Session, path string) error {
		starts <- path
		return nil
	}
	return r, opts, starts
}

func TestBasicRunIsWatched(t *testing.T) {
	r, opts, starts := watchRig(t, map[string]string{"a.bas": "10 print 1\n20 a(15)=1\n"}, basicProject, nil)
	r.set.Debug.BasicErrorStop = true
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if prog := <-r.progs; prog.Path != "" {
		t.Fatalf("VICE was asked to start %q itself", prog.Path)
	}
	opt := <-opts
	if opt.Dialect || !opt.Hold || opt.Notify == nil {
		t.Fatalf("options %+v", opt)
	}
	if p := <-starts; !strings.HasSuffix(p, ".prg") {
		t.Fatalf("started %q", p)
	}
	vars := &basicvars.Result{Vars: []basicvars.Var{{Name: "A", Dims: []int{11}, Count: 11}}}
	opt.Notify(debugger.BasicRunEvent{Kind: debugger.BasicRunError, Err: 18, Text: "?BAD SUBSCRIPT ERROR", Line: 20, Vars: vars})
	st := r.wait("the error", func(st Status) bool { return len(st.Runtime) == 1 })
	ev := st.Runtime[0]
	if ev.Err != 18 || ev.BasicLine != 20 || ev.File != "a.bas" || ev.Line != 2 || len(ev.Vars) != 1 || ev.Structured {
		t.Fatalf("event %+v", ev)
	}
	// a second run forgets the first one's stops, and a stop of the old
	// watch that comes late is dropped
	r.start(true)
	r.wait("running again", func(st Status) bool { return st.Kind == KindRunning && !st.Busy && len(st.Runtime) == 0 })
	<-opts
	opt.Notify(debugger.BasicRunEvent{Kind: debugger.BasicRunEnd, Line: 10})
	if st := r.ctl.Status(); len(st.Runtime) != 0 {
		t.Fatalf("stale event %+v", st.Runtime)
	}
}

func TestBasicRunWithoutWatchStillStarts(t *testing.T) {
	r, _, starts := watchRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject, errors.New("no monitor"))
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if p := <-starts; p == "" {
		t.Fatal("the program was not started")
	}
}

func TestStructuredRunMapsToTheSource(t *testing.T) {
	r, opts, _ := watchRig(t, map[string]string{"m.sbas": "print 1\n\npoke 1024,1\nx = 1/y\n"}, "[[targets]]\nlanguage = \"sbasic\"\nsources = [\"m.sbas\"]\n", nil)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	opt := <-opts
	// the listing packs the source into line 10
	opt.Notify(debugger.BasicRunEvent{Kind: debugger.BasicRunError, Err: 20, Text: "?DIVISION BY ZERO ERROR", Line: 10})
	st := r.wait("the error", func(st Status) bool { return len(st.Runtime) == 1 })
	if ev := st.Runtime[0]; ev.File != "m.sbas" || ev.Line < 1 || !ev.Structured {
		t.Fatalf("event %+v", ev)
	}
}

func TestDebugRunIsNotWatched(t *testing.T) {
	r, opts, _ := watchRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject, nil)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("done", idle)
	select {
	case <-opts:
		t.Fatal("a debug run was watched")
	default:
	}
}
