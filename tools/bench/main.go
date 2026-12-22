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
	RAMNoProjectMB float64 `toml:"ram_no_project_mb"`
	BinaryMB       float64 `toml:"binary_mb"`
	IdleCPUPercent float64 `toml:"idle_cpu_percent"`
	IdleFPS        float64 `toml:"idle_fps"`
	Open1MBMS      float64 `toml:"open_1mb_ms"`
	KeyP99MS       float64 `toml:"key_p99_ms"`
	RAMProjectMB   float64 `toml:"ram_project_mb"`
	InstallerMB    float64 `toml:"installer_mb"`
}

// budgetFile is budgets.toml: the base budgets plus optional overrides per
// CI runner, for runners whose hardware cannot meet the base budget.
type budgetFile struct {
	budgets
	Runner map[string]override `toml:"runner"`
}

// override replaces single budgets; unset keys keep the base value.
type override struct {
	StartupMS      *float64 `toml:"startup_ms"`
	RAMNoProjectMB *float64 `toml:"ram_no_project_mb"`
	BinaryMB       *float64 `toml:"binary_mb"`
	IdleCPUPercent *float64 `toml:"idle_cpu_percent"`
	IdleFPS        *float64 `toml:"idle_fps"`
	Open1MBMS      *float64 `toml:"open_1mb_ms"`
	KeyP99MS       *float64 `toml:"key_p99_ms"`
	RAMProjectMB   *float64 `toml:"ram_project_mb"`
	InstallerMB    *float64 `toml:"installer_mb"`
	Reason         string   `toml:"reason"`
}

// report mirrors internal/ui.Report.
type report struct {
	FirstFrameMS  float64 `json:"first_frame_ms"`
	OpenMS        float64 `json:"open_ms"`
	MemoryBytes   int64   `json:"memory_bytes"`
	IdleMS        float64 `json:"idle_ms"`
	IdleCPUMS     float64 `json:"idle_cpu_ms"`
	IdleFrames    int64   `json:"idle_frames"`
	Keys          int     `json:"keys"`
	KeyP50MS      float64 `json:"key_p50_ms"`
	KeyP99MS      float64 `json:"key_p99_ms"`
	KeyMaxMS      float64 `json:"key_max_ms"`
	KeyLayoutP50  float64 `json:"key_layout_p50_ms"`
	KeyLayoutP99  float64 `json:"key_layout_p99_ms"`
	KeyHandoffP50 float64 `json:"key_handoff_p50_ms"`
	KeyHandoffP99 float64 `json:"key_handoff_p99_ms"`
	KeyAfterP50   float64 `json:"key_after_p50_ms"`
	KeyAfterP99   float64 `json:"key_after_p99_ms"`
	ProcessCPUMS  float64 `json:"process_cpu_ms"`
	OpenFiles     int     `json:"open_files"`
	GoVersion     string  `json:"go_version"`
}

// Result is one measured value against its budget.
type Result struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Budget float64 `json:"budget"`
	Unit   string  `json:"unit"`
	OK     bool    `json:"ok"`
	Note   string  `json:"note,omitempty"`
}

func main() {
	bin := flag.String("bin", "", "PageZero executable to measure")
	budgetFile := flag.String("budgets", filepath.Join("tools", "bench", "budgets.toml"), "budget file")
	runs := flag.Int("runs", 10, "cold-start runs (the median counts)")
	idle := flag.Duration("idle", 10*time.Second, "idle window to measure")
	keys := flag.Int("keys", 500, "synthetic keystrokes for the key-to-layout latency (no window)")
	frameKeys := flag.Int("frame-keys", 30, "synthetic keystrokes for the in-window key-to-frame latency, reported only; 0 skips it")
	timeout := flag.Duration("timeout", 60*time.Second, "time limit for one run of the executable")
	out := flag.String("out", "", "write results as JSON to this file")
	runner := flag.String("runner", "", "CI runner name; selects [runner.NAME] overrides in the budget file")
	projectRuns := flag.Int("project-runs", 3, "runs with the 50-file project open (the highest RAM counts); 0 skips it")
	packages := flag.String("packages", "", "directory with the release packages whose size is checked (default: the newest under dist/release; none skips)")
	enforce := flag.Bool("enforce", true, "exit with status 1 when a budget is exceeded")
	flag.Parse()

	if *bin == "" || *runs < 1 || *idle <= 0 || *keys < 1 || *frameKeys < 0 || *projectRuns < 0 {
		flag.Usage()
		os.Exit(2)
	}
	b, why, err := loadBudgets(*budgetFile, *runner)
	check(err)
	if why != "" {
		fmt.Printf("budget overrides for runner %s: %s\n", *runner, why)
	}

	var results []Result
	add := func(name string, value, budget float64, unit string) {
		results = append(results, Result{Name: name, Value: round(value), Budget: budget, Unit: unit, OK: value <= budget})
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
		peak = max(peak, rep.MemoryBytes)
	}
	add("cold start (median wall)", median(walls), b.StartupMS, "ms")

	rep, _, err := run(*bin, filepath.Join(dir, "idle.json"), *timeout+*idle, "-bench-idle="+idle.String())
	check(err)
	if rep.IdleMS <= 0 {
		check(errors.New("idle run reported no idle window"))
	}
	peak = max(peak, rep.MemoryBytes)
	add("RAM, no project", float64(peak)/(1<<20), b.RAMNoProjectMB, "MB")
	add("idle CPU", 100*rep.IdleCPUMS/rep.IdleMS, b.IdleCPUPercent, "%")
	add("idle frame rate", 1000*float64(rep.IdleFrames)/rep.IdleMS, b.IdleFPS, "fps")

	// A generated 1 MB assembly file: open and fully colour it, then type
	// in its middle.
	big := filepath.Join(dir, "big.asm")
	check(os.WriteFile(big, generateSource(1<<20), 0o644))
	var opens []float64
	for i := 0; i < 3; i++ {
		rep, _, err := run(*bin, filepath.Join(dir, fmt.Sprintf("open-%d.json", i)), *timeout, "-bench-startup", big)
		check(err)
		if rep.OpenMS <= 0 {
			check(errors.New("open run reported no open time"))
		}
		opens = append(opens, rep.OpenMS)
	}
	add("open 1 MB + colour (median)", median(opens), b.Open1MBMS, "ms")

	rep, _, err = run(*bin, filepath.Join(dir, "layout.json"), *timeout, fmt.Sprintf("-bench-layout=%d", *keys), big)
	check(err)
	if rep.Keys != *keys {
		check(fmt.Errorf("layout run reported %d keystrokes, want %d", rep.Keys, *keys))
	}
	add("key to layout p99, 1 MB", rep.KeyLayoutP99, b.KeyP99MS, "ms")
	fmt.Printf("key to layout (no window): p50 %.2f ms, p99 %.2f ms, max %.2f ms\n", rep.KeyLayoutP50, rep.KeyLayoutP99, rep.KeyMaxMS)

	if *frameKeys > 0 {
		rep, _, err = run(*bin, filepath.Join(dir, "keys.json"), *timeout+time.Duration(*frameKeys)*time.Second, fmt.Sprintf("-bench-keys=%d", *frameKeys), big)
		check(err)
		fmt.Printf("key to frame (window, includes the GPU wait, not budgeted): p50 %.2f ms, p99 %.2f ms, max %.2f ms\n", rep.KeyP50MS, rep.KeyP99MS, rep.KeyMaxMS)
		fmt.Printf("  of it, layout (not budgeted): p50 %.2f ms, p99 %.2f ms\n", rep.KeyLayoutP50, rep.KeyLayoutP99)
		fmt.Printf("  of it, Frame() (not budgeted): p50 %.2f ms, p99 %.2f ms\n", rep.KeyHandoffP50, rep.KeyHandoffP99)
		fmt.Printf("  of it, after Frame() (not budgeted): p50 %.2f ms, p99 %.2f ms\n", rep.KeyAfterP50, rep.KeyAfterP99)
	}

	if *projectRuns > 0 {
		mb, files, err := measureProject(*bin, dir, *projectRuns, *timeout)
		check(err)
		add(fmt.Sprintf("RAM, %d-file project", files), mb, b.RAMProjectMB, "MB")
	}

	pkgDir := *packages
	if pkgDir == "" {
		pkgDir = latestReleaseDir(".")
		if pkgDir == "" {
			fmt.Println("package sizes: no dist/release directory, skipped")
		}
	}
	if pkgDir != "" && pkgDir != "none" {
		pkgs, missing, err := findPackages(pkgDir)
		check(err)
		fmt.Printf("package sizes from %s\n", pkgDir)
		if len(pkgs) == 0 {
			fmt.Println("package sizes: no packages found, skipped")
		}
		results = append(results, packageResults(pkgs, b.InstallerMB)...)
		if len(pkgs) > 0 {
			if note := skipNote(missing); note != "" {
				fmt.Println(note)
			}
		}
	}

	failed := false
	fmt.Printf("%-26s %10s %10s\n", "measure", "value", "budget")
	for _, r := range results {
		mark := "ok"
		if !r.OK {
			mark = "OVER"
			failed = true
		}
		note := ""
		if r.Note != "" {
			note = "  " + r.Note
		}
		fmt.Printf("%-26s %10.2f %10.2f %-3s %s%s\n", r.Name, r.Value, r.Budget, r.Unit, mark, note)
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

// loadBudgets reads the budget file and applies the overrides of runner,
// if any. It also returns the reason given for the overrides.
func loadBudgets(path, runner string) (budgets, string, error) {
	var f budgetFile
	md, err := toml.DecodeFile(path, &f)
	if err != nil {
		return budgets{}, "", err
	}
	if und := md.Undecoded(); len(und) > 0 {
		return budgets{}, "", fmt.Errorf("%s: unknown keys %v", path, und)
	}
	if err := f.budgets.validate(); err != nil {
		return budgets{}, "", fmt.Errorf("%s: %w", path, err)
	}
	for name, o := range f.Runner {
		if o.Reason == "" {
			return budgets{}, "", fmt.Errorf("%s: [runner.%s] needs a reason", path, name)
		}
	}
	b := f.budgets
	o, ok := f.Runner[runner]
	if !ok {
		return b, "", nil
	}
	for _, p := range []struct {
		dst *float64
		src *float64
	}{
		{&b.StartupMS, o.StartupMS},
		{&b.RAMNoProjectMB, o.RAMNoProjectMB},
		{&b.BinaryMB, o.BinaryMB},
		{&b.IdleCPUPercent, o.IdleCPUPercent},
		{&b.IdleFPS, o.IdleFPS},
		{&b.Open1MBMS, o.Open1MBMS},
		{&b.KeyP99MS, o.KeyP99MS},
		{&b.RAMProjectMB, o.RAMProjectMB},
		{&b.InstallerMB, o.InstallerMB},
	} {
		if p.src != nil {
			*p.dst = *p.src
		}
	}
	if err := b.validate(); err != nil {
		return budgets{}, "", fmt.Errorf("%s: [runner.%s]: %w", path, runner, err)
	}
	return b, o.Reason, nil
}

func (b budgets) validate() error {
	if b.StartupMS <= 0 || b.RAMNoProjectMB <= 0 || b.BinaryMB <= 0 || b.IdleCPUPercent < 0 || b.IdleFPS < 0 ||
		b.Open1MBMS <= 0 || b.KeyP99MS <= 0 || b.RAMProjectMB <= 0 || b.InstallerMB <= 0 {
		return errors.New("every budget must be set and positive")
	}
	return nil
}

// projectIdle is how long a project run stays idle after the files are open;
// the run also waits the app's own settle time first.
const projectIdle = 2 * time.Second

// measureProject generates the 50-file project, runs the executable runs
// times with every file open in a tab and returns the highest memory use in
// MB (the same measure as the no-project RAM) and the number of files.
func measureProject(bin, dir string, runs int, timeout time.Duration) (float64, int, error) {
	proj := filepath.Join(dir, "project")
	files, err := generateProject(proj)
	if err != nil {
		return 0, 0, err
	}
	var peak int64
	var each []float64
	for i := 0; i < runs; i++ {
		rep, _, err := run(bin, filepath.Join(dir, fmt.Sprintf("project-%d.json", i)), timeout+projectIdle+10*time.Second,
			"-bench-idle="+projectIdle.String(), "-bench-project", proj)
		if err != nil {
			return 0, 0, err
		}
		if rep.OpenFiles != files {
			return 0, 0, fmt.Errorf("project run opened %d files, want %d", rep.OpenFiles, files)
		}
		peak = max(peak, rep.MemoryBytes)
		each = append(each, float64(rep.MemoryBytes)/(1<<20))
	}
	fmt.Printf("project runs (MB): %v\n", roundAll(each))
	return float64(peak) / (1 << 20), files, nil
}

// run starts the executable once in a bench mode and returns its report
// and the wall time from start to exit in ms.
func run(bin, reportPath string, timeout time.Duration, mode string, file ...string) (report, float64, error) {
	var rep report
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	args := append([]string{mode, "-bench-report=" + reportPath, "-lang=en"}, file...)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = 10 * time.Second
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
	for _, v := range []float64{rep.FirstFrameMS, rep.OpenMS, rep.IdleMS, rep.IdleCPUMS, rep.ProcessCPUMS,
		float64(rep.MemoryBytes), float64(rep.IdleFrames), float64(rep.Keys), rep.KeyP50MS, rep.KeyP99MS, rep.KeyMaxMS, rep.KeyLayoutP50, rep.KeyLayoutP99, rep.KeyHandoffP50, rep.KeyHandoffP99, rep.KeyAfterP50, rep.KeyAfterP99, float64(rep.OpenFiles)} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return rep, fmt.Errorf("%s: invalid value in report", path)
		}
	}
	if rep.IdleMS == 0 && rep.IdleFrames > 0 {
		return rep, fmt.Errorf("%s: idle frames without an idle window", path)
	}
	if rep.MemoryBytes == 0 {
		return rep, errors.New(path + ": report has no memory value")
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
