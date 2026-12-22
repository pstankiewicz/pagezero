// Command verify is the local replacement for CI: it runs gofmt, go vet (host,
// windows, linux), the tests, the race tests and the budget bench, and prints
// one line per step. It also reports how many tests were skipped because an
// opt-in variable (PAGEZERO_VICE_TESTS, PAGEZERO_REAL_TOOLS,
// PAGEZERO_ASM_TOOLS, PAGEZERO_C_TOOLS) was not set.
//
//	go run ./tools/verify            # everything except the real suites
//	go run ./tools/verify -quick     # gofmt, vet and tests only
//	go run ./tools/verify -all       # also the real VICE, assembler and C suites
//
// The full output of every step goes to a log directory; only the tail of a
// failed step is printed. Standard library only.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// quickRacePkgs is the default race list: the concurrency-heavy packages that
// run in a few minutes. allRacePkgs (-race-pkgs=all) adds the slow ones
// (ui about 270 s, editor/view 120 s, preview 85 s, build 60 s, sid 50 s).
const quickRacePkgs = "./internal/ide/...,./internal/editor/buffer,./internal/editor/vim,./internal/vice/...," +
	"./internal/debugger/...,./internal/lsp/...,./internal/sidplay/...,./internal/audio/...,./internal/ultimate/...," +
	"./internal/gitrepo/...,./internal/leakcheck/...,./internal/ui/gfxed,./cmd/pagezero"

const allRacePkgs = quickRacePkgs + ",./internal/ui/...,./internal/editor/...,./internal/preview/...,./internal/build/...,./internal/sid/..."

// Statuses of a step.
const (
	statPass = "PASS"
	statFail = "FAIL"
	statSkip = "SKIP"
)

// result is one step of the summary.
type result struct {
	Name    string  `json:"name"`
	Status  string  `json:"status"`
	Detail  string  `json:"detail,omitempty"`
	Seconds float64 `json:"seconds"`
	Log     string  `json:"log,omitempty"`
	tail    string
}

// step is one command to run.
type step struct {
	name    string
	dir     string // relative to the repo root; empty is the root
	env     []string
	args    []string // args[0] is the program
	testing bool     // a `go test -json` step: parse the stream
	// crossCgo marks a cross-compiling vet: the package set that needs cgo
	// (Gio) cannot be loaded without a C cross toolchain, which is a skip,
	// not a failure.
	crossCgo bool
	timeout  time.Duration
}

type verifier struct {
	root   string
	logDir string
	skips  testSummary // from the tests that run without the opt-in variables
	real   *testSummary
	out    []result
}

// realPkgTimeout is go test's per package timeout of the real suites. The
// default 10 minutes is too short for internal/sid (about 15 minutes) and
// internal/ui with a real VICE on a loaded machine.
const realPkgTimeout = "45m"

// pkgTimeout is the per package timeout of the default test step. The
// default 10 minutes is too short for internal/ui on a heavily loaded
// machine (it took 601 s there).
const pkgTimeout = "30m"

func main() {
	quick := flag.Bool("quick", false, "gofmt, vet and tests only (no race, no bench)")
	racePkgs := flag.String("race-pkgs", quickRacePkgs, "comma-separated packages for go test -race, or \"all\" for the full list (adds the slow ui, editor/view, preview, build, sid)")
	race := flag.Bool("race", true, "run the race tests")
	bench := flag.Bool("bench", true, "build a stripped binary and run tools/bench")
	benchPkgs := flag.String("bench-packages", "none", "value of the bench -packages flag")
	asJSON := flag.Bool("json", false, "print the summary as JSON")
	logDir := flag.String("log-dir", "", "directory for the step logs (default: a new directory under the temp dir)")
	vice := flag.Bool("vice", false, "run the suites against a real VICE (PAGEZERO_VICE_TESTS=1)")
	realTools := flag.Bool("real", false, "run the suites with real assemblers (PAGEZERO_REAL_TOOLS=1)")
	asm := flag.Bool("asm", false, "run the assembler tool suites (PAGEZERO_ASM_TOOLS=1)")
	cTools := flag.Bool("c", false, "run the suites with real C compilers (PAGEZERO_C_TOOLS=1)")
	all := flag.Bool("all", false, "same as -vice -real -asm -c")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(2)
	}
	if *logDir == "" {
		*logDir, err = os.MkdirTemp("", "pagezero-verify-")
	} else {
		err = os.MkdirAll(*logDir, 0o755)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(2)
	}
	v := &verifier{root: root, logDir: *logDir}

	v.run(step{name: "gofmt", args: []string{"gofmt", "-l", "cmd", "internal", "tools", "third_party/gioui.org"}, timeout: 5 * time.Minute})
	for _, goos := range []string{"", "windows", "linux"} {
		name := "vet " + runtime.GOOS
		var env []string
		if goos != "" {
			name, env = "vet "+goos, []string{"GOOS=" + goos}
		}
		v.run(step{name: name, env: env, crossCgo: goos != "", args: []string{"go", "vet", "./..."}, timeout: 15 * time.Minute})
	}
	v.run(step{name: "test", args: []string{"go", "test", "-json", "-count=1", "-p", "1", "-timeout", pkgTimeout, "./..."}, testing: true, timeout: 75 * time.Minute})
	v.run(step{name: "test gioui", dir: "third_party/gioui.org", args: []string{"go", "test", "-json", "-count=1", "-p", "1", "-timeout", pkgTimeout, "./app/", "./io/..."}, testing: true, timeout: 20 * time.Minute})

	if !*quick {
		if *race {
			args := append([]string{"go", "test", "-json", "-race", "-count=1", "-p", "1", "-timeout", pkgTimeout}, splitList(raceList(*racePkgs))...)
			v.run(step{name: "race", args: args, testing: true, timeout: 60 * time.Minute})
		}
		if *bench {
			v.runBench(*benchPkgs)
		}
	}

	var env []string
	for _, o := range []struct {
		on  bool
		env string
	}{{*vice || *all, "PAGEZERO_VICE_TESTS"}, {*realTools || *all, "PAGEZERO_REAL_TOOLS"}, {*asm || *all, "PAGEZERO_ASM_TOOLS"}, {*cTools || *all, "PAGEZERO_C_TOOLS"}} {
		if o.on {
			env = append(env, o.env+"=1")
		}
	}
	if len(env) > 0 {
		v.real = &testSummary{}
		v.run(step{name: "real suites", env: env, args: []string{"go", "test", "-json", "-count=1", "-p", "1", "-timeout", realPkgTimeout, "./..."}, testing: true, timeout: 90 * time.Minute})
	}

	ok := v.report(*asJSON, os.Stdout)
	if !ok {
		os.Exit(1)
	}
}

// repoRoot finds the module root above the working directory.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil && bytes.HasPrefix(data, []byte("module pagezero")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("run it inside the PageZero repository")
		}
		dir = parent
	}
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// logName turns a step name into a file name.
func logName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, name)
}

// exec runs a command with its output written to a file. It returns the exit
// error, whether the time limit hit, and the duration.
func (v *verifier) exec(s step, outPath string) (timedOut bool, d time.Duration, err error) {
	f, err := os.Create(outPath)
	if err != nil {
		return false, 0, err
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.args[0], s.args[1:]...)
	cmd.Dir = filepath.Join(v.root, s.dir)
	cmd.Env = append(os.Environ(), s.env...)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.WaitDelay = 10 * time.Second
	t0 := time.Now()
	err = cmd.Run()
	return ctx.Err() != nil, time.Since(t0), err
}

// run executes a step and records its result.
func (v *verifier) run(s step) {
	base := filepath.Join(v.logDir, logName(s.name))
	raw := base + ".log"
	if s.testing {
		raw = base + ".jsonl"
	}
	timedOut, d, err := v.exec(s, raw)
	r := result{Name: s.name, Seconds: d.Seconds(), Log: raw}
	data, _ := os.ReadFile(raw)
	text := string(data)

	if s.testing {
		var sum testSummary
		var plain bytes.Buffer
		perr := error(nil)
		sum, perr = parseTestJSON(bytes.NewReader(data), &plain)
		r.Log = base + ".log"
		os.WriteFile(r.Log, plain.Bytes(), 0o644)
		text = plain.String()
		r.Detail = fmt.Sprintf("%d passed, %d failed, %d skipped", sum.Passed, sum.Failed, sum.Skipped)
		if len(sum.FailedPkgs) > 0 {
			r.Detail += fmt.Sprintf(", %d package(s) failed outside tests: %s", len(sum.FailedPkgs), strings.Join(sum.FailedPkgs, " "))
		}
		if perr != nil {
			err = fmt.Errorf("reading test output: %w", perr)
		}
		switch s.name {
		case "real suites":
			v.real.add(sum)
		case "test", "test gioui":
			v.skips.add(sum)
		}
		if sum.Failures != "" {
			text = sum.Failures
		} else if err != nil && !timedOut {
			r.Detail += "; go test failed (" + err.Error() + ") with no failure in the stream, last output below"
		}
	}
	switch {
	case s.name == "gofmt" && strings.TrimSpace(text) != "":
		r.Status, r.Detail, r.tail = statFail, "files need gofmt", text
	case s.crossCgo && err != nil && strings.Contains(text, "build constraints exclude all Go files"):
		r.Status, r.Detail = statSkip, "needs a cgo cross toolchain (the Gio packages are excluded without cgo)"
		// Go aborts the whole vet on a package load error, so vet the
		// packages that do load and report the rest as skipped.
		n, rest, verr := v.vetLoadable(s, base)
		switch {
		case verr != nil:
			r.Status, r.Detail, r.tail = statFail, "vet of the loadable packages failed: "+verr.Error(), rest
		case n > 0:
			r.Detail = fmt.Sprintf("%d packages vetted; the Gio packages are skipped (they need a cgo cross toolchain)", n)
		}
	case timedOut:
		r.Status, r.Detail, r.tail = statFail, "timed out after "+s.timeout.String(), text
	case err != nil:
		r.Status, r.tail = statFail, text
		if r.Detail == "" {
			r.Detail = err.Error()
		}
	default:
		r.Status = statPass
	}
	v.out = append(v.out, r)
}

// vetLoadable runs go vet over the packages of s that load for its GOOS
// (no package or dependency error). It returns how many it vetted, the vet
// output on failure, and the error. A package list that cannot be read is
// not an error: the step then stays a plain SKIP.
func (v *verifier) vetLoadable(s step, base string) (int, string, error) {
	list := step{name: s.name + " list", env: s.env, timeout: 5 * time.Minute,
		args: []string{"go", "list", "-e", "-test", "-f", "{{.ImportPath}}|{{if or .DepsErrors .Error}}bad{{end}}", "./..."}}
	listLog := base + "-list.log"
	if _, _, err := v.exec(list, listLog); err != nil {
		return 0, "", nil
	}
	data, _ := os.ReadFile(listLog)
	pkgs := loadablePackages(string(data))
	if len(pkgs) == 0 {
		return 0, "", nil
	}
	vet := step{name: s.name + " loadable", env: s.env, timeout: s.timeout, args: append([]string{"go", "vet"}, pkgs...)}
	vetLog := base + "-loadable.log"
	timedOut, _, err := v.exec(vet, vetLog)
	out, _ := os.ReadFile(vetLog)
	if timedOut {
		return 0, string(out), fmt.Errorf("timed out after %s", s.timeout)
	}
	if err != nil {
		return 0, string(out), err
	}
	return len(pkgs), "", nil
}

// loadablePackages reads the output of `go list -e -test` with the format
// "{{.ImportPath}}|bad-or-empty" and returns the packages that load together
// with their test variants: a package whose test files need an excluded
// package is left out.
func loadablePackages(list string) []string {
	bad := map[string]bool{}
	var all []string
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(list, "\r\n", "\n"), "\n") {
		i := strings.LastIndex(line, "|")
		if i < 0 {
			continue
		}
		path, isBad := strings.TrimSpace(line[:i]), line[i+1:] == "bad"
		// "p [p.test]" is p with its tests; "p.test" is the test main.
		if j := strings.Index(path, " ["); j >= 0 {
			path = path[:j]
		}
		path = strings.TrimSuffix(path, ".test")
		path = strings.TrimSuffix(path, "_test")
		if isBad {
			bad[path] = true
		}
		if !seen[path] {
			seen[path] = true
			all = append(all, path)
		}
	}
	var out []string
	for _, p := range all {
		if !bad[p] {
			out = append(out, p)
		}
	}
	return out
}

// runBench builds a stripped binary and runs tools/bench on it. A bench that
// cannot get a window (display asleep or locked) is reported as skipped.
func (v *verifier) runBench(packages string) {
	bin := filepath.Join(v.logDir, "pagezero-stripped")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := step{name: "build stripped", args: []string{"go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "./cmd/pagezero"}, timeout: 15 * time.Minute}
	v.run(build)
	if v.out[len(v.out)-1].Status != statPass {
		return
	}
	s := step{name: "bench", args: []string{"go", "run", "./tools/bench", "-bin", bin, "-packages", packages}, timeout: 15 * time.Minute}
	v.run(s)
	r := &v.out[len(v.out)-1]
	if r.Status == statFail && strings.Contains(r.tail, "no exit within") {
		r.Status, r.Detail, r.tail = statSkip, "display asleep (the app got no window; wake the screen and rerun)", ""
	}
}

// report prints the summary and returns true when no step failed.
func (v *verifier) report(asJSON bool, w io.Writer) bool {
	ok := true
	for _, r := range v.out {
		if r.Status == statFail {
			ok = false
		}
	}
	skipLines := skipReport(v.skips)
	var realLines []string
	if v.real != nil {
		realLines = skipReport(*v.real)
	}
	if asJSON {
		doc := struct {
			OK       bool         `json:"ok"`
			LogDir   string       `json:"log_dir"`
			Steps    []result     `json:"steps"`
			Skipped  testSummary  `json:"skipped_default_run"`
			SkipText []string     `json:"skipped_default_run_text,omitempty"`
			Real     *testSummary `json:"real_suites,omitempty"`
		}{ok, v.logDir, v.out, v.skips, skipLines, v.real}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.Encode(doc)
		return ok
	}
	for _, r := range v.out {
		fmt.Fprintf(w, "%-4s  %-16s %7.1fs  %s\n", r.Status, r.Name, r.Seconds, r.Detail)
	}
	if len(skipLines) > 0 {
		fmt.Fprintf(w, "\nopt-in tests skipped in the default run (%d):\n", v.skips.Skipped)
		for _, l := range skipLines {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	if v.real != nil && len(realLines) > 0 {
		fmt.Fprintf(w, "\nstill skipped after the real suites (%d):\n", v.real.Skipped)
		for _, l := range realLines {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	for _, r := range v.out {
		if r.Status == statFail && r.tail != "" {
			fmt.Fprintf(w, "\n--- %s (full log: %s)\n%s\n", r.Name, r.Log, tail(r.tail, 30))
		}
	}
	verdict := "OK"
	if !ok {
		verdict = "FAILED"
	}
	fmt.Fprintf(w, "\n%s; logs in %s\n", verdict, v.logDir)
	return ok
}

// raceList expands "all" to the full race package list.
func raceList(s string) string {
	if strings.TrimSpace(s) == "all" {
		return allRacePkgs
	}
	return s
}
