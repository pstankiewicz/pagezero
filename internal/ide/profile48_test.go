package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/heat"
	"pagezero/internal/profiler"
)

// A sampling profiler whose history read fails goes back to Idle with the
// error, so Start works again (audit 48, A48-P4).
func TestProfileSamplingFailureReturnsToIdle(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	waitDebug(t, d, "the first run", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	d.ProfileStop()
	waitDebug(t, d, "idle", func(s DebugStatus) bool { return s.Profile.Mode == ProfileIdle && !s.Profile.Busy })
	fake.ProfErr = debugger.ErrUnsupported
	fake.CaptureErr = context.DeadlineExceeded
	d.ProfileStart()
	st := waitDebug(t, d, "the failure", func(s DebugStatus) bool { return s.Profile.Err != "" && s.Profile.Mode == ProfileIdle })
	if st.Profile.ErrKey != "dbgerr_no_answer" || st.Profile.Busy {
		t.Fatalf("%+v", st.Profile)
	}
	d.mu.Lock()
	dead := d.prof.cancel != nil || d.prof.done != nil || d.prof.sampler != nil
	d.mu.Unlock()
	if dead {
		t.Fatal("the dead sampler is still recorded")
	}
	// Start works again.
	fake.ProfErr = nil
	d.ProfileStart()
	st = waitDebug(t, d, "counting", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	if st.Profile.Err != "" || st.Profile.ErrKey != "" {
		t.Fatalf("the old error stays: %+v", st.Profile)
	}
}

// While a coverage run counts with VICE's profiler, the Profiler tab's
// restart and stop and the heat map's reset leave the profiler alone and say
// why (audit 48, A48-P3).
func TestProfilerRestartRespectsCoverage(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.Prof = &profiler.Profile{Instrs: []profiler.InstrStat{{Addr: 0x0841, Count: 3}}}
	waitDebug(t, d, "the first run", func(s DebugStatus) bool { return s.Profile.Mode == ProfileCounting && !s.Profile.Busy })
	d.CoverageStart()
	waitDebug(t, d, "coverage", func(s DebugStatus) bool { return s.Coverage.Mode == CoverageRunning && !s.Coverage.Busy })
	starts := fake.Count("ProfileStart")
	d.ProfileStart()
	st := waitDebug(t, d, "the refusal", func(s DebugStatus) bool { return s.Profile.ErrKey != "" })
	if st.Profile.ErrKey != "toolerr_coverage_running" || st.Profile.Mode != ProfileCounting {
		t.Fatalf("%+v", st.Profile)
	}
	d.ProfileStop()
	time.Sleep(50 * time.Millisecond)
	st = d.Status()
	if st.Profile.Mode != ProfileCounting || st.Profile.Busy || fake.Count("ProfileCollect stop=true") != 0 {
		t.Fatalf("the profiler was stopped under a coverage run: %+v %q", st.Profile, fake.Calls())
	}
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeAll, Reset: true}})
	if snap.ErrKeys[WantHeat] != "toolerr_coverage_running" {
		t.Fatalf("heat reset: %v %v", snap.ErrKeys, snap.Errs)
	}
	d.HeatReset()
	time.Sleep(50 * time.Millisecond)
	if n := fake.Count("ProfileStart"); n != starts {
		t.Fatalf("the profiler was restarted %d times under a coverage run", n-starts)
	}
	// Once the coverage run ends, a restart works again.
	d.CoverageStop()
	waitDebug(t, d, "coverage ended", func(s DebugStatus) bool { return s.Coverage.Mode == CoverageOff && !s.Coverage.Busy })
	d.ProfileStart()
	waitDebug(t, d, "restarted", func(s DebugStatus) bool { return s.Profile.ErrKey == "" && !s.Profile.Busy })
	waitCond(t, "the restart", func() bool { return fake.Count("ProfileStart") == starts+1 })
}
