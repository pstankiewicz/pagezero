// Command bench measures the light-weight budgets of PageZero and fails
// when one is exceeded. CI runs it on every commit.
//
//	go run ./tools/bench -bin dist/pagezero
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"github.com/BurntSushi/toml"
)

// maxReportBytes bounds the report read from the child process.
const maxReportBytes = 4 << 10

type budgets struct {
	StartupMS      float64 `toml:"startup_ms"`
	RSSNoProjectMB float64 `toml:"rss_no_project_mb"`
	BinaryMB       float64 `toml:"binary_mb"`
	IdleCPUPercent float64 `toml:"idle_cpu_percent"`
	IdleFPS        float64 `toml:"idle_fps"`
}

// report mirrors internal/ui.Report.
type report struct {
	FirstFrameMS float64 `json:"first_frame_ms"`
	PeakRSSBytes int64   `json:"peak_rss_bytes"`
	IdleMS       float64 `json:"idle_ms"`
	IdleCPUMS    float64 `json:"idle_cpu_ms"`
	IdleFrames   int64   `json:"idle_frames"`
	ProcessCPUMS float64 `json:"process_cpu_ms"`
	GoVersion    string  `json:"go_version"`
}

// Result is one measured value against its budget.
type Result struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Budget float64 `json:"budget"`
	Unit   string  `json:"unit"`
	OK     bool    `json:"ok"`
}

func main() {
	bin := flag.String("bin", "", "PageZero executable to measure")
	budgetFile := flag.String("budgets", filepath.Join("tools", "bench", "budgets.toml"), "budget file")
	runs := flag.Int("runs", 10, "cold-start runs (the median counts)")
	idle := flag.Duration("idle", 10*time.Second, "idle window to measure")
	timeout := flag.Duration("timeout", 60*time.Second, "time limit for one run of the executable")
	out := flag.String("out", "", "write results as JSON to this file")
	enforce := flag.Bool("enforce", true, "exit with status 1 when a budget is exceeded")
	flag.Parse()

	if *bin == "" || *runs < 1 || *idle <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	b, err := loadBudgets(*budgetFile)
	check(err)

	var results []Result
	add := func(name string, value, budget float64, unit string) {
		results = append(results, Result{name, round(value), budget, unit, value <= budget})
	}

	st, err := os.Stat(*bin)
	check(err)
	add("binary size", float64(st.Size())/(1<<20), b.BinaryMB, "MB")

	dir, err := os.MkdirTemp("", "pagezero-bench-")
	check(err)
	defer os.RemoveAll(dir)

	var walls []float64
	var peak int64
	for i := 0; i < *runs; i++ {
		rep, wall, err := run(*bin, filepath.Join(dir, fmt.Sprintf("startup-%d.json", i)), *timeout, "-bench-startup")
		check(err)
		walls = append(walls, wall)
		peak = max(peak, rep.PeakRSSBytes)
	}
	add("cold start (median wall)", median(walls), b.StartupMS, "ms")

	rep, _, err := run(*bin, filepath.Join(dir, "idle.json"), *timeout+*idle, "-bench-idle="+idle.String())
	check(err)
	if rep.IdleMS <= 0 {
		check(errors.New("idle run reported no idle window"))
	}
	peak = max(peak, rep.PeakRSSBytes)
	add("peak RAM, no project", float64(peak)/(1<<20), b.RSSNoProjectMB, "MB")
	add("idle CPU", 100*rep.IdleCPUMS/rep.IdleMS, b.IdleCPUPercent, "%")
	add("idle frame rate", 1000*float64(rep.IdleFrames)/rep.IdleMS, b.IdleFPS, "fps")

	failed := false
	fmt.Printf("%-26s %10s %10s\n", "measure", "value", "budget")
	for _, r := range results {
		mark := "ok"
		if !r.OK {
			mark = "OVER"
			failed = true
		}
		fmt.Printf("%-26s %10.2f %10.2f %-3s %s\n", r.Name, r.Value, r.Budget, r.Unit, mark)
	}
	fmt.Printf("startup runs (ms): %v\n", roundAll(walls))

	if *out != "" {
		data, err := json.MarshalIndent(map[string]any{
			"go_version":  rep.GoVersion,
			"results":     results,
			"startup_ms":  roundAll(walls),
			"measured_at": time.Now().UTC().Format(time.RFC3339),
		}, "", "  ")
		check(err)
		check(os.WriteFile(*out, data, 0o644))
	}
	if failed && *enforce {
		os.Exit(1)
	}
}

func loadBudgets(path string) (budgets, error) {
	var b budgets
	md, err := toml.DecodeFile(path, &b)
	if err != nil {
		return b, err
	}
	if und := md.Undecoded(); len(und) > 0 {
		return b, fmt.Errorf("%s: unknown keys %v", path, und)
	}
	if b.StartupMS <= 0 || b.RSSNoProjectMB <= 0 || b.BinaryMB <= 0 || b.IdleCPUPercent < 0 || b.IdleFPS < 0 {
		return b, fmt.Errorf("%s: every budget must be set", path)
	}
	return b, nil
}

// run starts the executable once in a bench mode and returns its report
// and the wall time from start to exit in ms.
func run(bin, reportPath string, timeout time.Duration, mode string) (report, float64, error) {
	var rep report
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, mode, "-bench-report="+reportPath, "-lang=en")
	var stderr bytes.Buffer
	cmd.Stderr = &limitedWriter{w: &stderr, n: 64 << 10}
	t0 := time.Now()
	err := cmd.Run()
	wall := float64(time.Since(t0)) / float64(time.Millisecond)
	if ctx.Err() != nil {
		return rep, 0, fmt.Errorf("%s %s: no exit within %v", bin, mode, timeout)
	}
	if err != nil {
		return rep, 0, fmt.Errorf("%s %s: %v: %s", bin, mode, err, stderr.Bytes())
	}
	rep, err = readReport(reportPath)
	return rep, wall, err
}

// readReport reads and validates the report of the child process.
func readReport(path string) (report, error) {
	var rep report
	f, err := os.Open(path)
	if err != nil {
		return rep, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReportBytes+1))
	if err != nil {
		return rep, err
	}
	if len(data) > maxReportBytes {
		return rep, fmt.Errorf("%s: report larger than %d bytes", path, maxReportBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rep); err != nil {
		return rep, fmt.Errorf("%s: %w", path, err)
	}
	for _, v := range []float64{rep.FirstFrameMS, rep.IdleMS, rep.IdleCPUMS, rep.ProcessCPUMS, float64(rep.PeakRSSBytes), float64(rep.IdleFrames)} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return rep, fmt.Errorf("%s: invalid value in report", path)
		}
	}
	if rep.IdleMS == 0 && rep.IdleFrames > 0 {
		return rep, fmt.Errorf("%s: idle frames without an idle window", path)
	}
	if rep.PeakRSSBytes == 0 {
		return rep, errors.New(path + ": report has no peak RSS")
	}
	return rep, nil
}

// limitedWriter keeps at most n bytes and drops the rest.
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	k := len(p)
	if len(p) > l.n {
		p = p[:l.n]
	}
	l.n -= len(p)
	if _, err := l.w.Write(p); err != nil {
		return 0, err
	}
	return k, nil
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func round(v float64) float64 { return math.Round(v*100) / 100 }

func roundAll(v []float64) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = round(x)
	}
	return out
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}
