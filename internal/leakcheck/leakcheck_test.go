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
