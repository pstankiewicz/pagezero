package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"pagezero/internal/procstat"
)

// idleSettle is how long the idle measurement waits after the first frame
// before it starts counting, so one-off work after startup (window-manager
// events, the Go heap scavenger returning startup memory) does not count
// as idle work.
const idleSettle = 3 * time.Second

// Bench drives the budget measurements started with -bench-startup and
// -bench-idle. The report is read by tools/bench.
type Bench struct {
	Start      time.Time     // process start as seen by main
	ExitOnShow bool          // exit right after the first frame
	Idle       time.Duration // idle window to measure after the first frame
	ReportPath string

	frames  atomic.Int64
	started bool
	firstMS float64
}

// Report is the JSON written by the bench modes.
type Report struct {
	FirstFrameMS  float64 `json:"first_frame_ms"`
	PeakRSSBytes  int64   `json:"peak_rss_bytes"`
	IdleMS        float64 `json:"idle_ms"`
	IdleCPUMS     float64 `json:"idle_cpu_ms"`
	IdleFrames    int64   `json:"idle_frames"`
	ProcessCPUMS  float64 `json:"process_cpu_ms"`
	GoVersionInfo string  `json:"go_version"`
}

// frameDone runs on the UI goroutine after every frame.
func (b *Bench) frameDone() {
	b.frames.Add(1)
	if b.started {
		return
	}
	b.started = true
	b.firstMS = msSince(b.Start)
	if b.ExitOnShow {
		b.finish(Report{FirstFrameMS: b.firstMS})
		return
	}
	go b.measureIdle()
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
	r.PeakRSSBytes = s.PeakRSS
	r.ProcessCPUMS = float64(s.CPU) / float64(time.Millisecond)
	r.GoVersionInfo = runtime.Version()
	data, err := json.Marshal(r)
	if err != nil {
		b.fail(err)
	}
	if err := os.WriteFile(b.ReportPath, data, 0o644); err != nil {
		b.fail(err)
	}
	os.Exit(0)
}

func (b *Bench) fail(err error) {
	fmt.Fprintln(os.Stderr, "pagezero: bench:", err)
	os.Exit(1)
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t)) / float64(time.Millisecond)
}
