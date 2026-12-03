package ide

import (
	"errors"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/machine"
	"pagezero/internal/settings"
)

func TestCostOf(t *testing.T) {
	c := CostOf(machine.C64.PAL, 63*312*2+63*5)
	if c.Cycles != 63*312*2+63*5 || c.Lines != 312*2+5 || c.Frames <= 2 || c.Frames >= 2.02 {
		t.Fatalf("%+v", c)
	}
	n := CostOf(machine.C64.NTSC, 65*10)
	if n.Lines != 10 {
		t.Fatalf("%+v", n)
	}
}

func TestStatusCarriesTheStopDelta(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	if d.Status().Timing != machine.C64.PAL {
		t.Fatalf("timing %+v", d.Status().Timing)
	}
	if _, ok := d.Status().StopCost(); ok {
		t.Fatal("a delta before the first stop")
	}
	fake.StopCycles(0x0812, 5000, 0)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	if _, ok := d.Status().StopCost(); ok {
		t.Fatal("a delta at the first stop")
	}
	fake.StopCycles(0x0815, 5630, 630)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() && st.Debug.Stop.PC == 0x0815 })
	c, ok := d.Status().StopCost()
	if !ok || c.Cycles != 630 || c.Lines != 10 {
		t.Fatalf("%+v %v", c, ok)
	}
}

func TestNTSCTimingReachesTheSession(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Emulator = settings.Emulator{Video: "ntsc"}
	r.set.Debug.MeasureCalls = 7
	r.attachFn = func(debugger.Options) (DebugSession, error) { return idetest.New(), nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	defer r.ctl.Shutdown()
	d := r.ctl.Debug()
	if d.Status().Timing != machine.C64.NTSC || d.MeasureCalls() != 7 {
		t.Fatalf("%+v %d", d.Status().Timing, d.MeasureCalls())
	}
}

func TestMeasureRunsInTheBackground(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	d.SetMeasureCalls(3)
	fake.MeasureRes = debugger.MeasureResult{Samples: []uint64{30, 32, 34}, Min: 30, Max: 34, Total: 96}
	d.Measure(MeasureTarget{Name: "sub", Entry: 0x0830, Size: 6})
	st := r.wait("measure done", func(st Status) bool { return st.Debug.Measure.Done })
	m := st.Debug.Measure
	if m.Running || m.Err != "" || m.Cancelled || m.Calls != 3 || m.Target.Name != "sub" {
		t.Fatalf("%+v", m)
	}
	if fake.Count("MeasureFunction 0830 size=6 calls=3") != 1 {
		t.Fatalf("%v", fake.Calls())
	}
	tm := machine.C64.PAL
	if m.Min(tm).Cycles != 30 || m.Max(tm).Cycles != 34 || m.Avg(tm).Cycles != 32 {
		t.Fatalf("%+v", m)
	}
	if l := m.Avg(tm).Lines; l < 32.0/63-1e-9 || l > 32.0/63+1e-9 {
		t.Fatalf("lines %v", l)
	}
}

func TestMeasureFailure(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.MeasureErr = errors.New("the measurement was interrupted")
	d.Measure(MeasureTarget{Entry: 0x0830})
	st := r.wait("measure done", func(st Status) bool { return st.Debug.Measure.Done })
	if st.Debug.Measure.Err == "" || st.Debug.Measure.Cancelled {
		t.Fatalf("%+v", st.Debug.Measure)
	}
	fake.MeasureErr = debugger.ErrUnsupported
	d.Measure(MeasureTarget{Entry: 0x0830})
	st = r.wait("second", func(st Status) bool {
		return st.Debug.Measure.Done && st.Debug.Measure.Err != "" && st.Debug.Measure.Err != "the measurement was interrupted"
	})
	if st.Debug.Measure.Err == "" {
		t.Fatal("no message for a missing text monitor")
	}
}

func TestMeasureCancelledByPause(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.MeasureBlock = make(chan struct{})
	d.Measure(MeasureTarget{Entry: 0x0830})
	r.wait("measuring", func(st Status) bool { return st.Debug.Measure.Running })
	// A second one is ignored while it runs.
	d.Measure(MeasureTarget{Entry: 0x0840})
	// Pause is the cancel button: it does not reach the session.
	d.Pause()
	st := r.wait("cancelled", func(st Status) bool { return st.Debug.Measure.Done })
	if !st.Debug.Measure.Cancelled || st.Debug.Measure.Running {
		t.Fatalf("%+v", st.Debug.Measure)
	}
	if fake.Count("Pause") != 0 || fake.Count("MeasureFunction") != 1 {
		t.Fatalf("%v", fake.Calls())
	}
	if d.CancelMeasure() {
		t.Fatal("cancelled twice")
	}
}

func TestMeasureEndsWithTheSession(t *testing.T) {
	r, fake, d := debugWithFake(t)
	fake.MeasureBlock = make(chan struct{})
	d.Measure(MeasureTarget{Entry: 0x0830})
	r.wait("measuring", func(st Status) bool { return st.Debug.Measure.Running })
	done := make(chan struct{})
	go func() { r.ctl.Shutdown(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the session waits for the measurement forever")
	}
}

func TestResetStopwatch(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	d.ResetStopwatch()
	waitCalls(t, fake, "ResetStopwatch", 1)
}

func TestResetStopwatchWithoutAClock(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.Fail = debugger.ErrUnsupported
	d.ResetStopwatch()
	r.wait("an error", func(st Status) bool { return st.Debug.Err != "" })
}

func waitCalls(t *testing.T, f interface{ Count(string) int }, prefix string, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for f.Count(prefix) < n {
		if time.Now().After(deadline) {
			t.Fatalf("no %s call", prefix)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestMeasureTargets(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 7, Start: 0x0832, End: 0x0835})
	b.AddSymbol(debuginfo.Symbol{Name: "sub", Addr: 0x0830, Size: 6})
	b.AddSymbol(debuginfo.Symbol{Name: "later", Addr: 0x0900})
	info := b.Info()
	info.Functions = []debuginfo.Function{{Name: "cfunc", Start: 0x0A00, End: 0x0A40}}

	if tg, ok := TargetNamed(info, "sub"); !ok || tg.Entry != 0x0830 || tg.Size != 6 || tg.Name != "sub" {
		t.Fatalf("%+v %v", tg, ok)
	}
	if tg, ok := TargetNamed(info, "later"); !ok || tg.Size != 0 {
		t.Fatalf("%+v %v", tg, ok)
	}
	if _, ok := TargetNamed(info, "nope"); ok {
		t.Fatal("found a missing label")
	}
	if _, ok := TargetNamed(nil, "sub"); ok {
		t.Fatal("found a label without debug info")
	}
	// Inside the routine: the label before it.
	if tg, ok := TargetAt(info, 0x0834); !ok || tg.Entry != 0x0830 || tg.Name != "sub" {
		t.Fatalf("%+v %v", tg, ok)
	}
	// A C function wins, with its extent as the size.
	if tg, ok := TargetAt(info, 0x0A10); !ok || tg.Name != "cfunc" || tg.Entry != 0x0A00 || tg.Size != 0x40 {
		t.Fatalf("%+v %v", tg, ok)
	}
	if tg, ok := TargetNamed(info, "cfunc"); ok && tg.Size != 0x40 {
		t.Fatalf("%+v", tg)
	}
	// From a source line.
	if tg, ok := TargetAtLine(info, "main.asm", 7); !ok || tg.Entry != 0x0830 {
		t.Fatalf("%+v %v", tg, ok)
	}
	if _, ok := TargetAtLine(info, "main.asm", 99); ok {
		t.Fatal("a line without code")
	}
	if _, ok := TargetAt(nil, 0x0830); ok {
		t.Fatal("target without info")
	}
}
