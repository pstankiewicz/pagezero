// Package leakcheck finds leaks in tests: goroutines that outlive a test
// and heap, goroutines or open files that grow from one cycle of a soak
// test to the next. Only tests import it; it is a small stand-in for
// go.uber.org/goleak that adds no dependency to the module.
package leakcheck

import (
	"bytes"
	"fmt"
	"os"
	"pagezero/internal/plural"
	"runtime"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Goroutine is one goroutine of a stack dump.
type Goroutine struct {
	ID    int
	Top   string // the function at the top of the stack
	Stack string // the whole entry of the dump
}

// maxDump bounds the stack dump read from the runtime.
const maxDump = 8 << 20

// Goroutines lists the goroutines of the process, the caller included.
func Goroutines() []Goroutine {
	buf := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= maxDump {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	var out []Goroutine
	for _, part := range bytes.Split(buf, []byte("\n\n")) {
		if g, ok := parseGoroutine(string(part)); ok {
			out = append(out, g)
		}
	}
	return out
}

// parseGoroutine reads one entry of a dump: "goroutine 7 [chan receive]:"
// followed by pairs of function and file lines.
func parseGoroutine(s string) (Goroutine, bool) {
	s = strings.TrimSpace(s)
	head, rest, _ := strings.Cut(s, "\n")
	id, ok := strings.CutPrefix(head, "goroutine ")
	if !ok {
		return Goroutine{}, false
	}
	id, _, _ = strings.Cut(id, " ")
	n, err := strconv.Atoi(id)
	if err != nil {
		return Goroutine{}, false
	}
	top, _, _ := strings.Cut(rest, "\n")
	if i := strings.LastIndexByte(top, '('); i > 0 {
		top = top[:i]
	}
	return Goroutine{ID: n, Top: top, Stack: s}, true
}

// ignored are goroutines that the runtime, the test framework or the
// standard library start once and keep: they are never a leak of the code
// under test.
var ignored = []string{
	"testing.RunTests",
	"testing.(*T).Run",
	"testing.(*M).",
	"testing.tRunner",
	"testing.runTests",
	"runtime.goexit",
	"os/signal.signal_recv",
	"os/signal.loop",
	"runtime.ensureSigM",
	"runtime/trace.Start",
}

// isSystem reports whether a goroutine belongs to the runtime or the test
// framework.
func isSystem(g Goroutine) bool {
	for _, p := range ignored {
		if strings.HasPrefix(g.Top, p) {
			return true
		}
	}
	// the main goroutine of a test binary runs testing.(*M).Run
	return strings.Contains(g.Stack, "\ntesting.(*M).Run(") && strings.HasPrefix(g.Stack, "goroutine 1 ")
}

// Snapshot is the set of goroutines alive at a point.
type Snapshot map[int]bool

// Current records the goroutines alive now.
func Current() Snapshot {
	out := Snapshot{}
	for _, g := range Goroutines() {
		out[g.ID] = true
	}
	return out
}

// New lists the goroutines started after the snapshot that are still alive,
// leaving out the caller and those of the runtime and the test framework,
// and those whose stack contains one of the allowed strings.
func (s Snapshot) New(allow ...string) []Goroutine {
	var out []Goroutine
	all := Goroutines()
	for i, g := range all {
		if i == 0 || s[g.ID] || isSystem(g) {
			continue // the first entry is the caller
		}
		if slices.ContainsFunc(allow, func(a string) bool { return strings.Contains(g.Stack, a) }) {
			continue
		}
		out = append(out, g)
	}
	return out
}

// Wait waits up to timeout for the goroutines started after the snapshot to
// end, and returns those still alive then.
func (s Snapshot) Wait(timeout time.Duration, allow ...string) []Goroutine {
	deadline := time.Now().Add(timeout)
	for {
		left := s.New(allow...)
		if len(left) == 0 || time.Now().After(deadline) {
			return left
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Dump formats goroutines for a test failure.
func Dump(gs []Goroutine) string {
	var b strings.Builder
	for _, g := range gs {
		b.WriteString(g.Stack)
		b.WriteString("\n\n")
	}
	return b.String()
}

// Check fails t when goroutines started after the snapshot are still alive
// after timeout.
func (s Snapshot) Check(t testing.TB, timeout time.Duration, allow ...string) {
	t.Helper()
	if left := s.Wait(timeout, allow...); len(left) > 0 {
		t.Errorf("%s leaked:\n%s", plural.Count(len(left), "goroutine", "goroutines"), Dump(left))
	}
}

// VerifyTestMain runs the tests of a package and then fails the binary when
// goroutines that the tests started are still running. Use it as
//
//	func TestMain(m *testing.M) { leakcheck.VerifyTestMain(m) }
//
// allow lists substrings of stacks that may stay (a process-wide cache that
// a package starts once, for example).
func VerifyTestMain(m *testing.M, allow ...string) {
	base := Current()
	code := m.Run()
	if code == 0 && !testing.Short() {
		if left := base.Wait(5*time.Second, allow...); len(left) > 0 {
			fmt.Fprintf(os.Stderr, "leakcheck: %s outlived the tests:\n%s", plural.Count(len(left), "goroutine", "goroutines"), Dump(left))
			code = 1
		}
	}
	for _, f := range AtExit {
		f()
	}
	os.Exit(code)
}

// AtExit lists functions VerifyTestMain calls before it exits; the test
// environment package adds the removal of its temporary folder here.
var AtExit []func()

// Sample is what a soak test watches between cycles.
type Sample struct {
	Heap       uint64 // live heap bytes after a forced collection
	Goroutines int
	FDs        int // open file descriptors, -1 where they cannot be counted
	Children   int // child processes, -1 where they cannot be counted
}

func (s Sample) String() string {
	return fmt.Sprintf("heap %.1f KiB, %d goroutines, %d fds, %d child processes", float64(s.Heap)/1024, s.Goroutines, s.FDs, s.Children)
}

// Take forces garbage collections and samples the live heap, the number of
// goroutines and of open files.
func Take() Sample {
	// Two collections: objects that finalizers free and sync.Pool's victim
	// cache go in the second.
	runtime.GC()
	runtime.GC()
	m := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(m)
	var heap uint64
	if m[0].Value.Kind() == metrics.KindUint64 {
		heap = m[0].Value.Uint64()
	} else {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		heap = ms.HeapAlloc
	}
	return Sample{Heap: heap, Goroutines: runtime.NumGoroutine(), FDs: OpenFDs(), Children: Children()}
}

// OpenFDs counts the open file descriptors of the process: /dev/fd on macOS
// and the BSDs, /proc/self/fd on Linux, -1 elsewhere. The descriptor that
// reads the directory is not counted.
func OpenFDs() int {
	for _, dir := range []string{"/proc/self/fd", "/dev/fd"} {
		if ents, err := os.ReadDir(dir); err == nil {
			return max(len(ents)-1, 0)
		}
	}
	return -1
}

// Slope is the least-squares slope of ys over their index: the growth per
// cycle.
func Slope(ys []float64) float64 {
	n := float64(len(ys))
	if n < 2 {
		return 0
	}
	var sx, sy, sxx, sxy float64
	for i, y := range ys {
		x := float64(i)
		sx += x
		sy += y
		sxx += x * x
		sxy += x * y
	}
	d := n*sxx - sx*sx
	if d == 0 {
		return 0
	}
	return (n*sxy - sx*sy) / d
}

// TheilSen is the median of the slopes between every pair of points of ys: a
// trend that a few outliers or one step cannot move far. A steady growth of g
// per cycle gives g.
func TheilSen(ys []float64) float64 {
	var sl []float64
	for i := range ys {
		for j := i + 1; j < len(ys); j++ {
			sl = append(sl, (ys[j]-ys[i])/float64(j-i))
		}
	}
	if len(sl) == 0 {
		return 0
	}
	slices.Sort(sl)
	if n := len(sl); n%2 == 0 {
		return (sl[n/2-1] + sl[n/2]) / 2
	}
	return sl[len(sl)/2]
}

// laterTrend is the [TheilSen] slope of the later half of ys, or of the last
// three points when the half is shorter.
func laterTrend(ys []float64) float64 {
	if len(ys)-len(ys)/2 < 3 {
		return TheilSen(ys[max(len(ys)-3, 0):])
	}
	return TheilSen(ys[len(ys)/2:])
}

// Limits are the tolerances of a soak test.
type Limits struct {
	HeapGrowth  uint64  // the last cycle's heap may exceed the baseline by this much
	HeapSlope   float64 // bytes per cycle the heap may grow by, as a trend
	Goroutines  int     // extra goroutines allowed at the end
	FDs         int     // extra open files allowed at the end
	Children    int     // extra child processes allowed at the end
	SkipCycles  int     // cycles left out of the trend after the baseline (warm-up)
	Description string
}

// Series is the samples of a soak test, one per cycle; the first is the
// baseline.
type Series []Sample

// Check fails t when the samples show a leak: the last cycle above the first
// cycle after the warm-up (SkipCycles) by more than the limits, or a growing
// trend over the later cycles.
func (s Series) Check(t testing.TB, lim Limits) {
	t.Helper()
	if len(s) < 3 {
		t.Fatalf("leakcheck: %d samples; a soak test needs at least 3", len(s))
	}
	for _, p := range s.Problems(t, lim) {
		t.Errorf("%s", p)
	}
}

// Soak runs cycles of a soak test: take(i) does the work of cycle i and
// returns the sample after it. When the series shows a leak, it is not
// failed at once: a loaded machine (other test processes, a slow disk) can
// move one cycle or step a cache. The test runs extra more cycles and judges
// the longer series; a real leak grows with every cycle and is still found,
// noise is diluted by the trend of the later half. extra 0 turns the retry
// off.
func Soak(t testing.TB, lim Limits, cycles, extra int, take func(i int) Sample) Series {
	t.Helper()
	var series Series
	for i := range cycles {
		series = append(series, take(i))
	}
	if len(series) >= 3 && extra > 0 {
		if probs := series.Problems(t, lim); len(probs) > 0 {
			t.Logf("%s: retrying with %d more cycles after: %v", lim.Description, extra, probs)
			for i := range extra {
				series = append(series, take(cycles+i))
			}
		}
	}
	series.Check(t, lim)
	return series
}

// Problems lists what Check would report, without failing t.
func (s Series) Problems(t testing.TB, lim Limits) []string {
	t.Helper()
	var out []string
	base, last := s[0], s[len(s)-1]
	var heaps, gor, fds []float64
	for _, x := range s[min(lim.SkipCycles, len(s)-2):] {
		heaps = append(heaps, float64(x.Heap))
		gor = append(gor, float64(x.Goroutines))
		fds = append(fds, float64(x.FDs))
	}
	// The heap trend looks at the later half only and takes the median of
	// the pairwise slopes: a cache that fills in cycle 4 of 20 (a step, not
	// a leak) or one noisy sample on a loaded machine must not move it, while
	// a steady leak shows the same slope in any window.
	slope := laterTrend(heaps)
	t.Logf("%s: baseline %v; last %v; heap trend %+.0f B/cycle; goroutine trend %+.2f/cycle; heap per cycle %s", lim.Description, base, last, slope, laterTrend(gor), heapList(s))
	// Caches fill in the warm-up cycles, by a step that depends on timing:
	// the growth is measured from the first cycle after them.
	ref := min(lim.SkipCycles, len(s)-2)
	// The end value is the median of the last three samples, not the last
	// one: a one-time step in a single sample (a GC or cache step of a loaded
	// machine) must not fail the run, while a leak lifts every later sample
	// (and the slope above catches it as well).
	end := lastMedianHeap(s, ref)
	if end > s[ref].Heap+lim.HeapGrowth {
		out = append(out, fmt.Sprintf("heap grew from %d to %d bytes over %d cycles (limit +%d)", s[ref].Heap, end, len(s)-1-ref, lim.HeapGrowth))
	}
	if slope > lim.HeapSlope {
		out = append(out, fmt.Sprintf("heap grows by %.0f bytes per cycle (limit %.0f): %v", slope, lim.HeapSlope, heapList(s)))
	}
	// Counts: the net change must stay within the limit, and the trend of
	// the later cycles (a median, so one transient goroutine in one sample
	// does not count) must be flat. A leak of one per cycle fails both.
	gTrend, fTrend := laterTrend(gor), laterTrend(fds)
	if last.Goroutines > base.Goroutines+lim.Goroutines || last.Goroutines > s[ref].Goroutines+lim.Goroutines || gTrend > 0.05 {
		out = append(out, fmt.Sprintf("goroutines went from %d to %d (trend %+.2f/cycle)", base.Goroutines, last.Goroutines, gTrend))
	}
	if base.FDs >= 0 && (last.FDs > base.FDs+lim.FDs || last.FDs > s[ref].FDs+lim.FDs || fTrend > 0.05) {
		out = append(out, fmt.Sprintf("open files went from %d to %d (trend %+.2f/cycle)", base.FDs, last.FDs, fTrend))
	}
	if base.Children >= 0 && last.Children > base.Children+lim.Children {
		out = append(out, fmt.Sprintf("child processes went from %d to %d", base.Children, last.Children))
	}
	return out
}

// lastMedianHeap is the median heap of the last three samples after ref.
func lastMedianHeap(s Series, ref int) uint64 {
	w := s[max(len(s)-3, ref+1):]
	h := make([]uint64, len(w))
	for i, x := range w {
		h[i] = x.Heap
	}
	slices.Sort(h)
	return h[len(h)/2]
}

func heapList(s Series) string {
	var b strings.Builder
	for i, x := range s {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%d", x.Heap/1024)
	}
	return b.String() + " KiB"
}
