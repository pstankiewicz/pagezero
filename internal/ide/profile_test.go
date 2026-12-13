package ide

import (
	"context"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/profiler"
	"pagezero/internal/vicline"
)

func waitDebug(t *testing.T, d *Debug, what string, cond func(DebugStatus) bool) DebugStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st := d.Status(); cond(st) {
			return st
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; status %+v", what, d.Status())
	return DebugStatus{}
}

func loopEntries(from uint64, n int) []profiler.Entry {
	out := make([]profiler.Entry, 0, n)
	c := from
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			out = append(out, profiler.Entry{PC: 0x0841, Clock: c, Opcode: 0xCA})
			c += 2
		} else {
			out = append(out, profiler.Entry{PC: 0x0842, Clock: c, Opcode: 0xD0})
			c += 3
		}
	}
	return out
}

func TestSetTunesReachTheSource(t *testing.T) {
	d := &Debug{}
	d.SetTunes([]profiler.Tune{{Name: "Song", Start: 0x0840, End: 0x0850, Play: 0x0841}})
	r, ok := d.source().RoutineAt(0x0842)
	if !ok || r.Name != "Song" || !r.Player || r.Tune != "Song" {
		t.Fatalf("%+v %v", r, ok)
	}
	d.SetTunes(nil)
	if _, ok := d.source().RoutineAt(0x0842); ok {
		t.Fatal("the tune is still there")
	}
}

func TestProfileCountingFlow(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.Prof = &profiler.Profile{
		Total: 1000, Funcs: []profiler.FlatEntry{{Name: "0841", Addr: 0x0841, Total: 1000, Self: 1000}},
		Instrs: []profiler.InstrStat{{Addr: 0x0841, Cycles: 600, Count: 300}, {Addr: 0x0842, Cycles: 400, Count: 133}},
	}
	// The profiler runs from the start of the session: one run, shared with the
	// heat map's exact layer.
	st := waitDebug(t, d, "counting", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	if st.Profile.Analysis != nil || fake.Count("ProfileStart") != 1 {
		t.Fatalf("%+v", st.Profile)
	}
	if fake.Count("ProfileCollect") != 0 {
		t.Fatal("collected before anything was asked")
	}
	d.heat.mu.Lock()
	d.heat.exactOK = true
	d.heat.mu.Unlock()
	d.ProfileStart() // while counting a start is a restart: the counts begin again
	waitCond(t, "the restart", func() bool { return fake.Count("ProfileStart") == 2 && !d.Status().Profile.Busy })
	d.heat.mu.Lock()
	ok := d.heat.exactOK
	d.heat.mu.Unlock()
	if ok {
		t.Error("the heat map's exact counts were not dropped by the restart")
	}
	d.ProfileSnapshot()
	st = waitDebug(t, d, "a snapshot", func(s DebugStatus) bool { return s.Profile.Analysis != nil && !s.Profile.Busy })
	if st.Profile.Mode != ProfileCounting || st.Profile.Gen != 1 || fake.Count("ProfileCollect stop=false") != 1 {
		t.Fatalf("%+v calls %q", st.Profile, fake.Calls())
	}
	d.ProfileStop()
	st = waitDebug(t, d, "stopped", func(s DebugStatus) bool { return s.Profile.Mode == ProfileIdle && s.Profile.Gen == 2 })
	if fake.Count("ProfileCollect stop=true") != 1 || st.Profile.Analysis.Total != 1000 || len(st.Profile.Analysis.Hot) == 0 {
		t.Fatalf("%+v", st.Profile)
	}
	d.ProfileClear()
	st = waitDebug(t, d, "cleared", func(s DebugStatus) bool { return s.Profile.Analysis == nil })
	if st.Profile.Gen != 3 {
		t.Fatalf("gen %d", st.Profile.Gen)
	}
	// After a stop the next start begins a new run.
	d.ProfileStart()
	waitDebug(t, d, "counting again", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	if fake.Count("ProfileStart") != 3 {
		t.Errorf("%d starts", fake.Count("ProfileStart"))
	}
	// The heat map's reset is the same action.
	d.HeatReset()
	waitCond(t, "the reset's restart", func() bool { return fake.Count("ProfileStart") == 4 })
}

// The heat map's exact layer finds the profiler running, and starts it again
// only when it was stopped.
func TestHeatExactSharesTheProfiler(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	waitDebug(t, d, "counting", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	fake.Prof = &profiler.Profile{Instrs: []profiler.InstrStat{{Addr: 0x0841, Count: 300}}}
	if err := d.collectExact(context.Background()); err != nil || fake.Count("ProfileStart") != 1 || d.HeatAt(0x0841).Exact != 300 {
		t.Fatalf("err %v, %d starts, %+v", err, fake.Count("ProfileStart"), d.HeatAt(0x0841))
	}
	d.ProfileStop()
	waitDebug(t, d, "stopped", func(s DebugStatus) bool { return s.Profile.Mode == ProfileIdle && !s.Profile.Busy })
	if err := d.collectExact(context.Background()); err != nil || fake.Count("ProfileStart") != 2 {
		t.Fatalf("err %v, %d starts", err, fake.Count("ProfileStart"))
	}
	if d.Status().Profile.Mode != ProfileCounting {
		t.Error("the profiler is not counting after the heat map started it")
	}
}

func TestProfileFallsBackToSampling(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	waitDebug(t, d, "the first run", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	d.ProfileStop()
	waitDebug(t, d, "idle", func(s DebugStatus) bool { return s.Profile.Mode == ProfileIdle && !s.Profile.Busy })
	fake.ProfErr = debugger.ErrUnsupported
	fake.Capture = debugger.HistoryCapture{Entries: loopEntries(1000, 400)}
	d.ProfileStart()
	waitDebug(t, d, "sampling", func(s DebugStatus) bool { return s.Profile.Mode == ProfileSampling && s.Profile.Windows >= 1 })
	if fake.Count("PrepareHistory") != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	// A bounded rate: far fewer reads than a free-running loop would make.
	time.Sleep(100 * time.Millisecond)
	if n := fake.Count("CaptureHistory"); n > 3 {
		t.Fatalf("%d reads in a short time", n)
	}
	d.ProfileStop()
	st := waitDebug(t, d, "stopped", func(s DebugStatus) bool { return s.Profile.Mode == ProfileIdle && s.Profile.Analysis != nil })
	a := st.Profile.Analysis
	if !a.Sampled || a.Windows < 1 || a.Total == 0 || len(a.Hot) == 0 {
		t.Fatalf("%+v", a)
	}
}

func TestProfileErrors(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	waitDebug(t, d, "the first run", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	d.ProfileStop()
	waitDebug(t, d, "idle", func(s DebugStatus) bool { return s.Profile.Mode == ProfileIdle && !s.Profile.Busy })
	fake.ProfErr = debugger.ErrNoTextMonitor
	d.ProfileStart()
	st := waitDebug(t, d, "an error", func(s DebugStatus) bool { return s.Profile.Err != "" && !s.Profile.Busy })
	if st.Profile.Mode != ProfileIdle {
		t.Fatalf("%+v", st.Profile)
	}
}

func TestTimelineCapture(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.Capture = debugger.HistoryCapture{Entries: loopEntries(19656*3, 14000)}
	d.SetTimelineCaptures(2)
	d.TimelineCapture()
	st := waitDebug(t, d, "a timeline", func(s DebugStatus) bool { return s.Timeline.Timeline != nil && !s.Timeline.Busy })
	tl := st.Timeline.Timeline
	if len(tl.Frames) < 2 || tl.Captures != 2 || st.Timeline.Done != 2 || st.Timeline.Gen != 1 {
		t.Fatalf("%d frames, %d captures, %+v", len(tl.Frames), tl.Captures, st.Timeline)
	}
	if fake.Count("PrepareHistory") != 1 || fake.Count("CaptureHistory") != 2 {
		t.Fatalf("calls %q", fake.Calls())
	}
	// A failure is reported and the old result stays.
	fake.CaptureErr = debugger.ErrUnsupported
	d.TimelineCapture()
	st = waitDebug(t, d, "an error", func(s DebugStatus) bool { return s.Timeline.Err != "" && !s.Timeline.Busy })
	if st.Timeline.Timeline != tl {
		t.Fatal("the result was dropped")
	}
	// Empty history: retried, then cancelled.
	fake.CaptureErr = debugger.ErrHistoryEmpty
	d.TimelineCapture()
	waitDebug(t, d, "a run", func(s DebugStatus) bool { return s.Timeline.Busy })
	if !d.CancelTimeline() {
		t.Fatal("nothing to cancel")
	}
	waitDebug(t, d, "idle", func(s DebugStatus) bool { return !s.Timeline.Busy })
}

func TestTimelineCapturesComeFromTheSettings(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Profiler.TimelineCaptures = 7
	fake := idetest.New()
	fake.Capture = debugger.HistoryCapture{Entries: loopEntries(19656*3, 14000)}
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	defer r.ctl.Shutdown()
	d := r.ctl.Debug()
	d.TimelineCapture()
	st := waitDebug(t, d, "a timeline", func(s DebugStatus) bool { return s.Timeline.Timeline != nil && !s.Timeline.Busy })
	if st.Timeline.Total != 7 || fake.Count("CaptureHistory") != 7 {
		t.Fatalf("total %d, %d reads", st.Timeline.Total, fake.Count("CaptureHistory"))
	}
	if clampCaptures(99) != MaxTimelineCaptures || clampCaptures(0) != DefaultTimelineCaptures {
		t.Fatal("clamp")
	}
}

func TestCaptureFrameRecordsTimelineThenVIC(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.Capture = debugger.HistoryCapture{Entries: loopEntries(19656*3, 14000)}
	fake.VIC = &vicline.Capture{Timing: vicline.Timing{Lines: 312, CyclesPerLine: 63},
		Writes: []vicline.Write{{Line: 10, Cycle: 20, Reg: vicline.RegBorder, Value: 2, PC: 0x0810}}}
	d.SetTimelineCaptures(1)
	d.CaptureFrame()
	st := waitDebug(t, d, "both captures", func(s DebugStatus) bool {
		return s.Timeline.Timeline != nil && s.VIC.Capture != nil && !s.Timeline.Busy && !s.VIC.Busy
	})
	if st.Timeline.Gen != 1 || st.VIC.Gen != 1 {
		t.Fatalf("timeline %+v, vic %+v", st.Timeline, st.VIC)
	}
	calls := fake.Calls()
	hist, vic := -1, -1
	for i, c := range calls {
		if strings.HasPrefix(c, "CaptureHistory") && hist < 0 {
			hist = i
		}
		if strings.HasPrefix(c, "CaptureVICFrame") {
			vic = i
		}
	}
	if hist < 0 || vic < hist {
		t.Fatalf("the VIC capture must follow the timeline: %q", calls)
	}
}

func TestCaptureFrameCancelStopsTheVICStep(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.CaptureErr = debugger.ErrHistoryEmpty // the timeline retries until cancelled
	d.CaptureFrame()
	waitDebug(t, d, "a run", func(s DebugStatus) bool { return s.Timeline.Busy })
	d.CancelTimeline()
	waitDebug(t, d, "idle", func(s DebugStatus) bool { return !s.Timeline.Busy })
	if fake.Count("CaptureVICFrame") != 0 {
		t.Fatalf("calls %q", fake.Calls())
	}
}
