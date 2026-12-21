package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"gioui.org/app"

	"pagezero/internal/editor/view"
	"pagezero/internal/procstat"
)

// idleSettle is how long the idle measurement waits after the first frame
// before it starts counting, so one-off work after startup (window-manager
// events, the Go heap scavenger returning startup memory) does not count
// as idle work.
const idleSettle = 3 * time.Second

// keyInterval is the pause between synthetic keystrokes: about 60 per
// second, a fast typist's burst.
const keyInterval = 16 * time.Millisecond

// Bench drives the budget measurements started with -bench-startup,
// -bench-idle and -bench-keys. The report is read by tools/bench.
type Bench struct {
	Start      time.Time     // process start as seen by main
	ExitOnShow bool          // exit right after the first frame
	Idle       time.Duration // idle window to measure after the first frame
	Keys       int           // synthetic keystrokes to time after the first frame
	Project    bool          // open every file of the project folder in a tab before measuring
	ReportPath string

	window  *app.Window
	frames  atomic.Int64
	started bool
	firstMS float64
	openMS  float64

	keyPending atomic.Bool
	keyStart   time.Time // when the pending keystroke was applied
	keyTimes   []float64 // ms from applying a keystroke to the end of its frame
	layoutMS   []float64 // ms from applying a keystroke to the end of layout
	handoffMS  []float64 // ms spent in e.Frame of a key frame
	afterMS    []float64 // ms from the end of e.Frame to the end of the key frame
	handoffAt  time.Time
	keyMoved   bool

	projectDone bool // the project's files are open
	projectWait bool // skip the frame that was drawn while opening them
	openFiles   int  // files opened by Project
}

// Report is the JSON written by the bench modes.
type Report struct {
	FirstFrameMS float64 `json:"first_frame_ms"`
	OpenMS       float64 `json:"open_ms"`
	MemoryBytes  int64   `json:"memory_bytes"`
	IdleMS       float64 `json:"idle_ms"`
	IdleCPUMS    float64 `json:"idle_cpu_ms"`
	IdleFrames   int64   `json:"idle_frames"`
	Keys         int     `json:"keys"`
	KeyP50MS     float64 `json:"key_p50_ms"`
	KeyP99MS     float64 `json:"key_p99_ms"`
	KeyMaxMS     float64 `json:"key_max_ms"`
	KeyLayoutP50 float64 `json:"key_layout_p50_ms"`
	KeyLayoutP99 float64 `json:"key_layout_p99_ms"`
	// The split of the key frame (not budgeted): e.Frame alone, which
	// includes the wait for the GPU and the drawable, and what runs after it.
	KeyHandoffP50 float64 `json:"key_handoff_p50_ms"`
	KeyHandoffP99 float64 `json:"key_handoff_p99_ms"`
	KeyAfterP50   float64 `json:"key_after_p50_ms"`
	KeyAfterP99   float64 `json:"key_after_p99_ms"`
	ProcessCPUMS  float64 `json:"process_cpu_ms"`
	OpenFiles     int     `json:"open_files,omitempty"`
	GoVersionInfo string  `json:"go_version"`
}

// beforeFrame runs on the UI goroutine before every layout. A pending
// synthetic keystroke goes through the same path as typing.
func (b *Bench) beforeFrame(ed *view.Editor) {
	if !b.keyPending.Load() {
		return
	}
	if !b.keyMoved {
		// Type in the middle of the file, where re-colouring costs most.
		ed.SetCaret(ed.Buf.LineStart(ed.Buf.Lines() / 2))
		b.keyMoved = true
	}
	b.keyStart = time.Now()
	ed.InsertText("x")
}

// maxProjectFiles bounds how many files -bench-project opens.
const maxProjectFiles = 500

// openProject runs on the UI goroutine after every layout. Once the project
// folder is discovered it opens every file in it in its own tab, text files
// as documents (fully coloured, as the 1 MB budget measures) and graphics
// files in their editors, the way a user with the whole project open has it.
func (b *Bench) openProject(s *state) {
	if !b.Project || b.projectDone || !s.wsLoaded {
		return
	}
	b.projectDone, b.projectWait = true, true
	var files []string
	err := filepath.WalkDir(s.arg, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if len(files) == maxProjectFiles {
			return errors.New("too many files in the bench project")
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		b.fail(err)
	}
	for _, p := range files {
		if !s.openPath(p) {
			b.fail(fmt.Errorf("cannot open %s: %s", p, s.status))
		}
		b.openFiles++
	}
	for _, od := range s.docs {
		if od.doc.HL != nil {
			od.doc.HL.LexAll(od.doc.Buf)
		}
	}
	b.window.Invalidate()
}

// afterLayout runs on the UI goroutine between layout and drawing.
func (b *Bench) afterLayout() {
	if b.keyPending.Load() {
		b.layoutMS = append(b.layoutMS, msSince(b.keyStart))
	}
}

// beforeHandoff runs just before the frame is handed to the window system.
func (b *Bench) beforeHandoff() {
	if b.keyPending.Load() {
		b.handoffAt = time.Now()
	}
}

// afterHandoff runs just after the frame was handed over.
func (b *Bench) afterHandoff() {
	if b.keyPending.Load() && !b.handoffAt.IsZero() {
		b.handoffMS = append(b.handoffMS, msSince(b.handoffAt))
		b.handoffAt = time.Now()
	}
}

// frameDone runs on the UI goroutine after every frame.
func (b *Bench) frameDone() {
	b.frames.Add(1)
	if b.Project && (!b.projectDone || b.projectWait) {
		// Measure only after the project's files are open and drawn.
		b.projectWait = false
		return
	}
	if b.keyPending.Load() {
		b.keyTimes = append(b.keyTimes, msSince(b.keyStart))
		if !b.handoffAt.IsZero() {
			b.afterMS = append(b.afterMS, msSince(b.handoffAt))
			b.handoffAt = time.Time{}
		}
		b.keyPending.Store(false)
		if len(b.keyTimes) == b.Keys {
			b.finishKeys()
			return
		}
	}
	if b.started {
		return
	}
	b.started = true
	b.firstMS = msSince(b.Start)
	switch {
	case b.ExitOnShow:
		b.finish(Report{FirstFrameMS: b.firstMS})
	case b.Keys > 0:
		go b.driveKeys()
	default:
		go b.measureIdle()
	}
}

// driveKeys asks for one keystroke per interval and lets the UI goroutine
// apply it in the next frame.
func (b *Bench) driveKeys() {
	time.Sleep(idleSettle)
	for range b.Keys {
		b.keyPending.Store(true)
		b.window.Invalidate()
		time.Sleep(keyInterval)
		for b.keyPending.Load() {
			time.Sleep(time.Millisecond)
		}
	}
}

func (b *Bench) finishKeys() {
	t, l := sorted(b.keyTimes), sorted(b.layoutMS)
	h, a := sorted(b.handoffMS), sorted(b.afterMS)
	b.finish(Report{
		KeyHandoffP50: pct(h, 0.50),
		KeyHandoffP99: pct(h, 0.99),
		KeyAfterP50:   pct(a, 0.50),
		KeyAfterP99:   pct(a, 0.99),
		FirstFrameMS:  b.firstMS,
		Keys:          len(t),
		KeyP50MS:      pct(t, 0.50),
		KeyP99MS:      pct(t, 0.99),
		KeyMaxMS:      t[len(t)-1],
		KeyLayoutP50:  pct(l, 0.50),
		KeyLayoutP99:  pct(l, 0.99),
	})
}

func (b *Bench) measureIdle() {
	time.Sleep(idleSettle)
	before, err := procstat.Sample()
	if err != nil {
		b.fail(err)
	}
	frames0 := b.frames.Load()
	t0 := time.Now()
	time.Sleep(b.Idle)
	after, err := procstat.Sample()
	if err != nil {
		b.fail(err)
	}
	b.finish(Report{
		FirstFrameMS: b.firstMS,
		IdleMS:       msSince(t0),
		IdleCPUMS:    float64(after.CPU-before.CPU) / float64(time.Millisecond),
		IdleFrames:   b.frames.Load() - frames0,
	})
}

// finish fills the process-wide numbers, writes the report and exits.
func (b *Bench) finish(r Report) {
	s, err := procstat.Sample()
	if err != nil {
		b.fail(err)
	}
	writeHeapProfile()
	r.OpenMS = b.openMS
	r.OpenFiles = b.openFiles
	r.MemoryBytes = s.Memory
	r.ProcessCPUMS = float64(s.CPU) / float64(time.Millisecond)
	r.GoVersionInfo = runtime.Version()
	data, err := json.Marshal(r)
	if err != nil {
		b.fail(err)
	}
	if err := os.WriteFile(b.ReportPath, data, 0o644); err != nil {
		b.fail(err)
	}
	Exit(0)
}

// writeHeapProfile prints the runtime's memory statistics to stderr when
// PZ_BENCH_HEAP is set and, in builds with -tags pprof, writes a heap
// profile (allocations still live, after a collection) to the file it
// names, for finding what a memory budget is spent on:
//
//	go build -tags pprof -o pagezero-prof ./cmd/pagezero
//	PZ_BENCH_HEAP=heap.pprof pagezero-prof -bench-idle=1s -bench-report=r.json
//	go tool pprof -sample_index=inuse_space heap.pprof
func writeHeapProfile() {
	path := os.Getenv("PZ_BENCH_HEAP")
	if path == "" {
		return
	}
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Fprintf(os.Stderr, "heap in use %d KB, heap sys %d KB, stacks %d KB, other sys %d KB (profiler %d KB, GC %d KB), total sys %d KB, GCs %d\n",
		m.HeapInuse>>10, m.HeapSys>>10, m.StackSys>>10, (m.MSpanSys+m.MCacheSys+m.BuckHashSys+m.GCSys+m.OtherSys)>>10,
		m.BuckHashSys>>10, m.GCSys>>10, m.Sys>>10, m.NumGC)
	if err := writeHeapFile(path); err != nil {
		fmt.Fprintln(os.Stderr, "pagezero: heap profile:", err)
	}
}

func (b *Bench) fail(err error) {
	fmt.Fprintln(os.Stderr, "pagezero: bench:", err)
	Exit(1)
}

func sorted(v []float64) []float64 {
	v = slices.Clone(v)
	slices.Sort(v)
	return v
}

// pct returns the p-quantile of sorted values (nearest rank).
func pct(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[min(int(p*float64(len(sorted))), len(sorted)-1)]
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t)) / float64(time.Millisecond)
}
