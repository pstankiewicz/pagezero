package ide

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"pagezero/internal/heat"
)

// heatLoopSource runs a loop that writes two RAM bytes and counts, in zero
// page $FB..$FD (24 bits), how many times it went round. Line 5 is "loop".
const heatLoopSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   ldx #0
loop    inx
        stx $0400
        stx $0401
        inc $fb
        bne loop
        inc $fc
        bne loop
        inc $fd
        jmp loop
`

// layerErr is the heat map's error of a snapshot, less the empty history that
// the sampled layer reports at a first stop.
func layerErr(s Snapshot) string {
	if e := s.Errs[WantHeat]; e != ErrHeatEmpty.Error() {
		return e
	}
	return ""
}

func heatLoopCount(t *testing.T, r *realDebug) uint32 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mv, err := r.ctl.Debug().sess.ReadMemory(ctx, "cpu", 0xFB, 3)
	if err != nil || len(mv.Data) != 3 {
		t.Fatalf("reading the counter: %v", err)
	}
	return uint32(mv.Data[0]) | uint32(mv.Data[1])<<8 | uint32(mv.Data[2])<<16
}

// TestRealHeatLayers runs the whole-run layers of the heat map against a real
// VICE: the exact execution counts of the profiler and the changes seen by the
// poller, and logs what the poller and the profiler cost the emulation
// (iterations of the loop per second, against a run with neither).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealHeatLayers -v
func TestRealHeatLayers(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": heatLoopSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	r.ctl.ToggleBreakpoint("main.asm", 5)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the breakpoint", 0)
	d := r.ctl.Debug()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	r.ctl.ToggleBreakpoint("main.asm", 5)
	time.Sleep(time.Second) // the removal reaches VICE
	running := func() {
		d.Continue()
		deadline := time.Now().Add(10 * time.Second)
		for d.Status().Stopped() && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
	}
	run := func(dur time.Duration) float64 {
		running()
		time.Sleep(500 * time.Millisecond) // let it settle
		a := heatLoopCount(t, r)
		t0 := time.Now()
		time.Sleep(dur)
		b := heatLoopCount(t, r)
		return float64((b-a)&0xFFFFFF) / time.Since(t0).Seconds()
	}
	stopAgain := func(prev uint64) Status {
		d.Pause()
		return r.waitStop("the pause", prev)
	}

	// 1. The profiler has run since the session started, so the exact layer
	// covers the whole run: the instructions of the loop ran exactly as often
	// as the loop's own counter says (the counter is the loop's, so the two
	// agree within a few), though nobody asked for the layer before.
	if d.Status().Profile.Mode != ProfileCounting {
		t.Skip("this VICE has no profiler")
	}
	withProf := run(4 * time.Second)
	st = stopAgain(st.Debug.Gen)
	snap := d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
	if layerErr(snap) != "" {
		t.Fatal(layerErr(snap))
	}
	count := heatLoopCount(t, r)
	inx, stx := d.HeatAt(0x080F).Exact, d.HeatAt(0x0810).Exact
	if inx < 100000 || stx == 0 || max(inx, stx)-min(inx, stx) > 2 {
		t.Errorf("exact executes of inx %d and stx %d", inx, stx)
	}
	if diff := int64(inx) - int64(count); diff < -3 || diff > 3 {
		t.Errorf("exact executes %d, the loop's own counter %d: the whole run is not covered", inx, count)
	}

	// 2. The baseline: the profiler stopped, nothing but the program.
	d.ProfileStop()
	waitCond(t, "the profiler to stop", func() bool { s := d.Status().Profile; return s.Mode == ProfileIdle && !s.Busy })
	base := run(4 * time.Second)
	st = stopAgain(st.Debug.Gen)

	// 3. The profiler restarted and the poller on: the changes layer reads RAM
	// four times a second.
	atRestart := heatLoopCount(t, r)
	d.ProfileStart()
	waitCond(t, "the profiler to restart", func() bool { s := d.Status().Profile; return s.Mode == ProfileCounting && !s.Busy })
	d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeChanges}}) // the baseline snapshot
	running()
	d.WatchChanges(true)
	time.Sleep(500 * time.Millisecond)
	a := heatLoopCount(t, r)
	t0 := time.Now()
	time.Sleep(4 * time.Second)
	b := heatLoopCount(t, r)
	withBoth := float64((b-a)&0xFFFFFF) / time.Since(t0).Seconds()
	d.WatchChanges(false)
	st = stopAgain(st.Debug.Gen)
	t.Logf("loop iterations per second: %.0f alone, %.0f with the profiler (%.1f%% lost), %.0f with the profiler and the poller (%.1f%% lost)",
		base, withProf, 100*(1-withProf/base), withBoth, 100*(1-withBoth/base))
	if withBoth < base*0.80 {
		t.Errorf("the layers cost the emulation too much: %.0f of %.0f iterations per second", withBoth, base)
	}
	// The restart began the counts again.
	snap = d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
	if layerErr(snap) != "" {
		t.Fatal(layerErr(snap))
	}
	if again, final := int64(d.HeatAt(0x080F).Exact), int64(heatLoopCount(t, r)); again < 100000 || again-(final-int64(atRestart)) > 3 || again-(final-int64(atRestart)) < -3 {
		t.Errorf("after the restart %d executes, but the loop went round %d times since", again, final-int64(atRestart))
	}

	// The changes layer saw the bytes the loop writes change, and not the code.
	snap = d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeChanges}})
	if c := d.HeatAt(0x0400); c.Changed < 3 {
		t.Errorf("$0400 changed %d times", c.Changed)
	}
	if c := d.HeatAt(0x080F); c.Changed != 0 {
		t.Errorf("the code changed %d times", c.Changed)
	}
	if snap.HeatTotal < 6 {
		t.Errorf("changes seen: %d", snap.HeatTotal)
	}
	r.ctl.Stop()
}
