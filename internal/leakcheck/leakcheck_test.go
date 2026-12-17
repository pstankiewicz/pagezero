package leakcheck

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestSlope(t *testing.T) {
	for _, c := range []struct {
		ys   []float64
		want float64
	}{
		{[]float64{1, 1, 1, 1}, 0},
		{[]float64{0, 2, 4, 6}, 2},
		{[]float64{10, 9, 8}, -1},
		{[]float64{5}, 0},
	} {
		if got := Slope(c.ys); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("Slope(%v) = %v, want %v", c.ys, got, c.want)
		}
	}
}

func TestSnapshotFindsAndForgetsGoroutines(t *testing.T) {
	base := Current()
	stop := make(chan struct{})
	go func() { <-stop }()
	left := base.Wait(50 * time.Millisecond)
	if len(left) != 1 || !strings.Contains(left[0].Stack, "TestSnapshotFindsAndForgetsGoroutines") {
		t.Fatalf("leaked goroutine not found: %s", Dump(left))
	}
	if got := base.New("TestSnapshotFindsAndForgetsGoroutines"); len(got) != 0 {
		t.Fatalf("allowed goroutine reported: %s", Dump(got))
	}
	close(stop)
	if left := base.Wait(2 * time.Second); len(left) != 0 {
		t.Fatalf("an ended goroutine is still reported: %s", Dump(left))
	}
}

func TestParseGoroutine(t *testing.T) {
	g, ok := parseGoroutine("goroutine 42 [chan receive, 3 minutes]:\nmain.worker(0x1)\n\t/x/main.go:10 +0x1\ncreated by main.main in goroutine 1\n\t/x/main.go:5 +0x2")
	if !ok || g.ID != 42 || g.Top != "main.worker" {
		t.Fatalf("%+v %v", g, ok)
	}
	if _, ok := parseGoroutine("not a goroutine"); ok {
		t.Fatal("parsed garbage")
	}
}

type fakeTB struct {
	testing.TB
	errs []string
}

func (f *fakeTB) Helper()                        {}
func (f *fakeTB) Logf(string, ...any)            {}
func (f *fakeTB) Errorf(format string, a ...any) { f.errs = append(f.errs, format) }
func (f *fakeTB) Fatalf(format string, a ...any) { f.errs = append(f.errs, format) }

func TestSeriesCheck(t *testing.T) {
	lim := Limits{HeapGrowth: 1000, HeapSlope: 50}
	flat := Series{{Heap: 10000}, {Heap: 10100}, {Heap: 10050}, {Heap: 10080}, {Heap: 10060}}
	f := &fakeTB{}
	flat.Check(f, lim)
	if len(f.errs) != 0 {
		t.Fatalf("a flat series failed: %v", f.errs)
	}
	var grow Series
	for i := range 10 {
		grow = append(grow, Sample{Heap: uint64(10000 + 200*i)})
	}
	f = &fakeTB{}
	grow.Check(f, lim)
	if len(f.errs) != 2 { // end value and trend
		t.Fatalf("a growing series: %v", f.errs)
	}
	f = &fakeTB{}
	Series{{Goroutines: 5}, {Goroutines: 6}, {Goroutines: 7}}.Check(f, lim)
	if len(f.errs) != 1 {
		t.Fatalf("growing goroutines: %v", f.errs)
	}
}

func TestChildrenCountsAProcess(t *testing.T) {
	n := Children()
	if n < 0 {
		t.Skip("child processes cannot be counted here")
	}
	if n != 0 {
		t.Fatalf("%d children before any was started", n)
	}
}

func TestTheilSen(t *testing.T) {
	if got := TheilSen([]float64{0, 100, 200, 300, 400}); math.Abs(got-100) > 1e-9 {
		t.Errorf("steady growth: %v", got)
	}
	// One outlier does not move it.
	if got := TheilSen([]float64{0, 100, 5000, 300, 400}); math.Abs(got-100) > 1e-9 {
		t.Errorf("outlier: %v", got)
	}
	if got := TheilSen([]float64{1}); got != 0 {
		t.Errorf("one point: %v", got)
	}
}

// A cache step early in the window is not a leak; a steady leak is, also when
// it starts after the step.
func TestSeriesCheckStepAndLeak(t *testing.T) {
	lim := Limits{HeapGrowth: 1 << 20, HeapSlope: 50, SkipCycles: 2}
	var step Series
	for i := 0; i < 20; i++ {
		h := uint64(10000)
		if i >= 5 {
			h += 3000
		}
		step = append(step, Sample{Heap: h})
	}
	f := &fakeTB{}
	step.Check(f, lim)
	if len(f.errs) != 0 {
		t.Errorf("a settled step failed: %v", f.errs)
	}
	var leak Series
	for i := 0; i < 20; i++ {
		h := uint64(10000)
		if i >= 5 {
			h += uint64(i-5) * 100
		}
		leak = append(leak, Sample{Heap: h})
	}
	f = &fakeTB{}
	leak.Check(f, lim)
	if len(f.errs) == 0 {
		t.Error("a leak of 100 B per cycle after a step passed")
	}
}

// Soak retries once with more cycles: noise from one cycle passes, a steady
// leak (the deliberately leaking variant) fails.
func TestSoakRetryAndLeak(t *testing.T) {
	lim := Limits{HeapGrowth: 5000, HeapSlope: 50, SkipCycles: 2}
	// One loaded cycle near the end: the first look fails, the longer series
	// is flat again.
	f := &fakeTB{}
	Soak(f, lim, 8, 8, func(i int) Sample {
		if i == 7 {
			return Sample{Heap: 50000}
		}
		return Sample{Heap: 10000}
	})
	if len(f.errs) != 0 {
		t.Errorf("one noisy cycle failed: %v", f.errs)
	}
	// A leak of 200 bytes per cycle fails also after the retry.
	f = &fakeTB{}
	var calls int
	Soak(f, lim, 8, 8, func(i int) Sample {
		calls++
		return Sample{Heap: uint64(10000 + 200*i)}
	})
	if len(f.errs) == 0 {
		t.Error("a steady leak passed")
	}
	if calls != 16 {
		t.Errorf("%d cycles run, want 16 (8 and the retry)", calls)
	}
	// A leaked goroutine per cycle fails too.
	f = &fakeTB{}
	Soak(f, lim, 8, 8, func(i int) Sample { return Sample{Heap: 10000, Goroutines: 10 + i} })
	if len(f.errs) == 0 {
		t.Error("leaking goroutines passed")
	}
}

// One sample with a big one-time step (the last one too) is noise; the same
// height held in every later sample is not.
func TestSeriesCheckSingleStepSample(t *testing.T) {
	lim := Limits{HeapGrowth: 1000, HeapSlope: 1 << 30, SkipCycles: 2}
	mk := func(tail ...uint64) Series {
		s := Series{{Heap: 10000}, {Heap: 10000}, {Heap: 10000}, {Heap: 10010}, {Heap: 10000}}
		for _, h := range tail {
			s = append(s, Sample{Heap: h})
		}
		return s
	}
	f := &fakeTB{}
	mk(10000, 14000).Check(f, lim)
	if len(f.errs) != 0 {
		t.Errorf("a step in the last sample failed: %v", f.errs)
	}
	f = &fakeTB{}
	mk(14000, 14000, 14000).Check(f, lim)
	if len(f.errs) == 0 {
		t.Error("a step held by every later sample passed")
	}
}
