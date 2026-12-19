package ide

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/heat"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/profiler"
)

func heatLayerDebug(t *testing.T) (*Debug, *idetest.Session) {
	t.Helper()
	fake := idetest.New()
	fake.Capture = debugger.HistoryCapture{
		Entries: []profiler.Entry{{PC: 0x0810, Clock: 10, Opcode: 0xEA}},
		CPU:     []debugger.CPUState{{SP: 0xFF}},
	}
	d := newDebug(fake, &Breakpoints{}, nil, false, nil)
	d.start()
	t.Cleanup(d.Close)
	fake.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	waitCond(t, "stopped", func() bool { return d.Status().Stopped() })
	return d, fake
}

// The exact layer starts the profiler once, collects at every stop and shows
// the profiler's counts, not the sampled ones.
func TestHeatExactLayer(t *testing.T) {
	d, fake := heatLayerDebug(t)
	fake.Prof = &profiler.Profile{Instrs: []profiler.InstrStat{{Addr: 0x0810, Count: 500}, {Addr: 0x0900, Count: 7}}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
	if snap.Errs[WantHeat] != "" || snap.HeatTotal != 507 {
		t.Fatalf("total %d, errs %v", snap.HeatTotal, snap.Errs)
	}
	if c := d.HeatAt(0x0810); c.Exact != 500 || c.Exec != 1 {
		t.Errorf("counts: %+v", c)
	}
	d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
	if fake.Count("ProfileStart") != 1 || fake.Count("ProfileCollect stop=false") != 1 {
		t.Errorf("one stop: %d starts, %d collects", fake.Count("ProfileStart"), fake.Count("ProfileCollect"))
	}
	fake.Prof = &profiler.Profile{Instrs: []profiler.InstrStat{{Addr: 0x0810, Count: 900}}}
	fake.StopAt(0x0811, debugger.ReasonStep, "", 0)
	waitCond(t, "next stop", func() bool { s := d.Status(); return s.Stopped() && s.Stop.PC == 0x0811 })
	snap = d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
	if snap.HeatTotal != 900 || fake.Count("ProfileStart") != 1 || fake.Count("ProfileCollect stop=false") != 2 {
		t.Errorf("second stop: total %d, %d starts, %d collects", snap.HeatTotal, fake.Count("ProfileStart"), fake.Count("ProfileCollect"))
	}
	// A reset restarts the profiler, so the counts begin again.
	d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs, Reset: true}})
	if fake.Count("ProfileStart") != 2 {
		t.Errorf("reset did not restart the profiler (%d starts)", fake.Count("ProfileStart"))
	}
}

func TestHeatExactLayerWithoutProfiler(t *testing.T) {
	d, fake := heatLayerDebug(t)
	fake.ProfErr = debugger.ErrUnsupported
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactExecs}})
	if snap.Errs[WantHeat] != ErrNoExactHeat.Error() {
		t.Errorf("errs: %v", snap.Errs)
	}
	if snap.Heat == nil {
		t.Error("the sampled layers are lost with the exact one")
	}
}

// The changes layer takes a baseline at the first stop and counts the bytes
// that differ at later stops and in the polls while the program runs.
func TestHeatChangesLayer(t *testing.T) {
	d, fake := heatLayerDebug(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeChanges}}
	if snap := d.Fetch(ctx, req); snap.HeatTotal != 0 {
		t.Fatalf("the baseline counted %d changes", snap.HeatTotal)
	}
	_ = fake.WriteMemory(ctx, debugger.BankRAM, 0x0400, []byte{1, 2})
	fake.StopAt(0x0811, debugger.ReasonStep, "", 0)
	waitCond(t, "next stop", func() bool { s := d.Status(); return s.Stopped() && s.Stop.PC == 0x0811 })
	snap := d.Fetch(ctx, req)
	if snap.HeatTotal != 2 || d.HeatAt(0x0400).Changed != 1 || d.HeatAt(0x0401).Changed != 1 {
		t.Fatalf("stop diff: total %d, %+v", snap.HeatTotal, d.HeatAt(0x0400))
	}

	// While the program runs the poller reads RAM and counts what it finds.
	old := changeEvery
	changeEvery = 10 * time.Millisecond
	defer func() { changeEvery = old }()
	d.Continue()
	waitCond(t, "running", func() bool { return !d.Status().Stopped() })
	d.WatchChanges(true)
	d.WatchChanges(true) // a second call does not start a second poller
	_ = fake.WriteMemory(ctx, debugger.BankRAM, 0x0402, []byte{5})
	waitCond(t, "the poll to see the change", func() bool { return d.HeatAt(0x0402).Changed == 1 })
	d.WatchChanges(false)
	waitWatchEnd(t, d) // a read in flight ends first
	n := fake.Count("ReadMemory ram")
	time.Sleep(60 * time.Millisecond)
	if fake.Count("ReadMemory ram") != n {
		t.Error("the poller kept reading after it was stopped")
	}
	// It ends by itself when the program stops.
	d.WatchChanges(true)
	fake.StopAt(0x0812, debugger.ReasonStep, "", 0)
	waitCond(t, "stop", func() bool { s := d.Status(); return s.Stopped() && s.Stop.PC == 0x0812 })
	waitWatchEnd(t, d)
	n = fake.Count("ReadMemory ram")
	time.Sleep(60 * time.Millisecond)
	if fake.Count("ReadMemory ram") != n {
		t.Error("the poller kept reading after the program stopped")
	}
}

// Stopping the poller does not wait for a read in flight (it runs on the UI
// goroutine and the monitor may be slow), and the late result changes nothing.
func TestHeatWatchStopDoesNotBlock(t *testing.T) {
	d, fake := heatLayerDebug(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeChanges}}
	d.Fetch(ctx, req)
	old := changeEvery
	changeEvery = 5 * time.Millisecond
	defer func() { changeEvery = old }()
	d.Continue()
	waitCond(t, "running", func() bool { return !d.Status().Stopped() })
	fake.ReadGate = make(chan struct{})
	d.WatchChanges(true)
	waitCond(t, "a read in flight", func() bool { return fake.Count("ReadMemory ram") > 0 })
	done := make(chan struct{})
	go func() { d.WatchChanges(false); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WatchChanges(false) waits for a read in flight")
	}
	_ = fake.WriteMemory(ctx, debugger.BankRAM, 0x0402, []byte{9})
	close(fake.ReadGate) // the slow read ends after the stop
	time.Sleep(50 * time.Millisecond)
	if d.HeatAt(0x0402).Changed != 0 {
		t.Error("a result was applied after the poller was stopped")
	}
}

// waitWatchEnd waits until the latest changes poller has returned.
func waitWatchEnd(t *testing.T, d *Debug) {
	t.Helper()
	d.heat.mu.Lock()
	done := d.heat.lastDone
	d.heat.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the poller did not end")
	}
}
