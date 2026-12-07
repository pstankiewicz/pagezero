package ide

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"pagezero/internal/heat"
	"pagezero/internal/leakcheck"
)

// soakSource loops forever writing the screen; line 5 is "loop".
const soakSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   ldx #0
loop    inx
        stx $0400
        stx $d020
        jmp loop
`

// TestRealSoakRunAndDebugSessions starts and stops run sessions and debug
// sessions with a real VICE again and again (breakpoints, the CPU history,
// the profiler, the heat map, memory writes as the live graphics edit makes
// them) and checks that goroutines, open files, child processes and the
// heap come back to what the first cycle left, and that no VICE is left.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealSoak -v
func TestRealSoakRunAndDebugSessions(t *testing.T) {
	r := newRealDebug(t, map[string]string{"main.asm": soakSource},
		"[[targets]]\nname = \"main\"\nassembler = \"zpasm\"\nsources = [\"main.asm\"]\n")
	if testing.Short() {
		t.Skip("soak test")
	}
	// Fewer Ps keep the runtime's per-P pools of dead goroutines (never
	// freed) small, so they do not look like a slow heap growth.
	prev := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(prev) })
	before := leakcheck.Current()
	waitKind := func(what string, ok func(Status) bool) Status {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			st := r.ctl.Status()
			if st.Kind == KindError || st.Kind == KindCrashed || st.Kind == KindBuildFailed {
				t.Fatalf("waiting for %s: %v %v", what, st.Kind, st.Err)
			}
			if ok(st) {
				return st
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s: %+v", what, r.ctl.Status())
		return Status{}
	}
	stop := func() {
		t.Helper()
		if !r.ctl.Stop() {
			t.Fatal("nothing to stop")
		}
		waitKind("the stop", func(st Status) bool { return st.Kind == KindStopped && !st.Busy })
	}
	runCycle := func() {
		if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true}); err != nil {
			t.Fatal(err)
		}
		waitKind("the run", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
		time.Sleep(time.Second) // let the autostart finish before writing memory
		if err := r.ctl.WriteMemory(0x2000, []byte{0xff, 0x81, 0x81, 0xff}); err != nil {
			t.Fatal(err)
		}
		stop()
	}
	debugCycle := func() {
		if !r.ctl.ToggleBreakpoint("main.asm", 5) {
			t.Fatal("breakpoint not set")
		}
		if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
			t.Fatal(err)
		}
		st := r.waitStop("the breakpoint", 0)
		d := r.ctl.Debug()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		snap := d.Fetch(ctx, Request{Want: WantRegs | WantStack | WantDisasm | WantMemory | WantHistory | WantPoints,
			MemAddr: 0x0400, MemLen: 256, DisasmRows: 16, HistoryLen: 64})
		if e := snap.Errs[WantRegs]; e != "" {
			t.Fatalf("registers: %s", e)
		}
		d.StepOver()
		st = r.waitStop("the step", st.Debug.Gen)
		d.WriteMemory(0x2000, []byte{1, 2, 3, 4})
		if d.Status().Profile.Mode == ProfileCounting {
			d.ProfileSnapshot()
		}
		d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeChanges}})
		d.WatchChanges(true)
		r.ctl.ToggleBreakpoint("main.asm", 5) // off
		d.Continue()
		time.Sleep(300 * time.Millisecond)
		d.WatchChanges(false)
		d.Pause()
		r.waitStop("the pause", st.Debug.Gen)
		d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
		stop()
	}
	cycles := 4 // about 8 s each
	if v, err := strconv.Atoi(os.Getenv("PAGEZERO_SOAK_CYCLES")); err == nil && v >= 3 {
		cycles = v // a longer run by hand
	}
	var series leakcheck.Series
	start := time.Now()
	for i := range cycles {
		runCycle()
		debugCycle()
		// The emulator is stopped in the background: wait for its process
		// and the goroutines that served it to end.
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) && (len(before.New()) > 0 || leakcheck.Children() > 0) {
			time.Sleep(20 * time.Millisecond)
		}
		series = append(series, leakcheck.Take())
		if left := before.New(); len(left) > 0 {
			t.Fatalf("cycle %d: goroutines left after the sessions stopped:\n%s", i, leakcheck.Dump(left))
		}
		if pids, ok := leakcheck.ChildPIDs(); ok && len(pids) > 0 {
			t.Fatalf("cycle %d: child processes left after the sessions stopped: %v", i, pids)
		}
	}
	t.Logf("%d cycles in %v", cycles, time.Since(start).Round(time.Millisecond))
	series.Check(t, leakcheck.Limits{
		HeapGrowth:  256 << 10,
		HeapSlope:   16 << 10,
		SkipCycles:  1,
		Description: "VICE session cycles",
	})
}
