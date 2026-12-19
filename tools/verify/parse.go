package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Limits that keep the parsing of test output bounded.
const (
	maxLineBytes  = 4 << 20 // one go test -json line
	maxTestOutput = 8 << 10 // output kept per running test (for skip reasons)

	maxFailureText = 64 << 10 // output of failed tests kept for the summary
	maxPkgTail     = 8 << 10  // last output kept per package (for failures outside tests)
)

// testEvent is one line of `go test -json`.
type testEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
	Output  string `json:"Output"`
	// ImportPath is set on build-output and build-fail events (Go 1.24+).
	ImportPath string `json:"ImportPath"`
}

// testSummary is what a `go test -json` stream says.
type testSummary struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	// Skips counts skipped tests by the first PAGEZERO_ or PZ_ variable named
	// in their skip message ("other" when none is named).
	Skips map[string]int `json:"skips,omitempty"`
	// FailedPkgs names the packages that failed or did not finish without a
	// failed test: a build failure, a panic or os.Exit in TestMain, a leak
	// check, a timeout, a killed child process.
	FailedPkgs []string `json:"failed_packages,omitempty"`
	// Failures holds the output of the failed tests and packages (capped);
	// not in JSON.
	Failures string `json:"-"`
}

func (s *testSummary) add(o testSummary) {
	s.Passed += o.Passed
	s.Failed += o.Failed
	s.Skipped += o.Skipped
	s.FailedPkgs = append(s.FailedPkgs, o.FailedPkgs...)
	if len(s.Failures) < maxFailureText {
		s.Failures += o.Failures
	}
	for k, v := range o.Skips {
		if s.Skips == nil {
			s.Skips = map[string]int{}
		}
		s.Skips[k] += v
	}
}

// parseTestJSON reads a `go test -json` stream. It returns the summary and
// writes a plain-text rendering of the output (what `go test` would have
// printed) to text. Lines that are not JSON are copied through as they are.
func parseTestJSON(r io.Reader, text io.Writer) (testSummary, error) {
	var sum testSummary
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), maxLineBytes)
	out := map[string]string{}       // package + test -> output so far
	pkgTail := map[string]string{}   // package -> last output of the package
	buildTail := map[string]string{} // package -> build output
	pkgFailedTests := map[string]int{}
	pkgDone := map[string]bool{}
	var pkgOrder []string
	running := map[string]map[string]bool{} // package -> tests started, not finished
	var plain []string                      // last lines that are not JSON
	note := func(pkg string) {
		if _, ok := pkgTail[pkg]; !ok {
			pkgTail[pkg] = ""
			pkgOrder = append(pkgOrder, pkg)
		}
	}
	appendTail := func(pkg, o string) {
		note(pkg)
		t := pkgTail[pkg] + o
		if len(t) > maxPkgTail {
			t = t[len(t)-maxPkgTail:]
		}
		pkgTail[pkg] = t
	}
	failPkg := func(pkg, why string) {
		sum.FailedPkgs = append(sum.FailedPkgs, pkg)
		if len(sum.Failures) < maxFailureText {
			sum.Failures += fmt.Sprintf("--- package %s %s\n%s\n", pkg, why, tail(buildTail[pkg]+pkgTail[pkg], 40))
		}
	}
	for sc.Scan() {
		line := sc.Bytes()
		var ev testEvent
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
			fmt.Fprintf(text, "%s\n", line)
			if len(line) > 0 {
				plain = append(plain, string(line))
				if len(plain) > 40 {
					plain = plain[1:]
				}
			}
			continue
		}
		if ev.Package == "" && ev.ImportPath != "" {
			// Build events name the package as "p [p.test]".
			ev.Package, _, _ = strings.Cut(ev.ImportPath, " [")
			ev.Package = strings.TrimSuffix(ev.Package, ".test")
		}
		if ev.Test != "" {
			switch ev.Action {
			case "run":
				if running[ev.Package] == nil {
					running[ev.Package] = map[string]bool{}
				}
				running[ev.Package][ev.Test] = true
			case "pass", "fail", "skip":
				delete(running[ev.Package], ev.Test)
			}
		}
		key := ev.Package + "\x00" + ev.Test
		switch ev.Action {
		case "build-output":
			// Linker warnings of a passing package come here too: keep the
			// text, but do not make the package known by it.
			io.WriteString(text, ev.Output)
			t := buildTail[ev.Package] + ev.Output
			if len(t) > maxPkgTail {
				t = t[len(t)-maxPkgTail:]
			}
			buildTail[ev.Package] = t
		case "output":
			io.WriteString(text, ev.Output)
			appendTail(ev.Package, ev.Output)
			if ev.Test != "" && len(out[key]) < maxTestOutput {
				out[key] += ev.Output
			}
		case "pass":
			if ev.Test != "" {
				sum.Passed++
			} else {
				pkgDone[ev.Package] = true
			}
			delete(out, key)
		case "fail":
			if ev.Test != "" {
				sum.Failed++
				pkgFailedTests[ev.Package]++
				if len(sum.Failures) < maxFailureText {
					sum.Failures += out[key]
				}
			} else if !pkgDone[ev.Package] {
				pkgDone[ev.Package] = true
				if pkgFailedTests[ev.Package] == 0 {
					failPkg(ev.Package, "failed without a failed test (build failure, panic or exit in TestMain, leak check, timeout)")
				}
			}
			delete(out, key)
		case "skip":
			if ev.Test == "" {
				pkgDone[ev.Package] = true
			}
			if ev.Test != "" {
				sum.Skipped++
				if sum.Skips == nil {
					sum.Skips = map[string]int{}
				}
				sum.Skips[skipVariable(out[key])]++
			}
			delete(out, key)
		}
	}
	err := sc.Err()
	// A package that never got a result: the run was killed or timed out.
	for _, pkg := range pkgOrder {
		if pkgDone[pkg] {
			continue
		}
		var names []string
		for t := range running[pkg] {
			names = append(names, t)
		}
		sort.Strings(names)
		why := "did not finish (killed or timed out)"
		if len(names) > 0 {
			why += "; running: " + strings.Join(names, ", ")
		}
		failPkg(pkg, why)
	}
	// Nothing named, but lines that are not JSON came: build errors and the like.
	if len(sum.FailedPkgs) == 0 && sum.Failed == 0 && len(plain) > 0 {
		sum.Failures += "--- output outside the JSON stream\n" + strings.Join(plain, "\n") + "\n"
	}
	return sum, err
}

// skipVariable returns the first PAGEZERO_ or PZ_ variable named in a skip
// message, or "other". Hand-written scan, linear.
func skipVariable(s string) string {
	for i := 0; i < len(s); i++ {
		if i > 0 && isVarByte(s[i-1]) {
			continue
		}
		rest := s[i:]
		if !strings.HasPrefix(rest, "PAGEZERO_") && !strings.HasPrefix(rest, "PZ_") {
			continue
		}
		j := i
		for j < len(s) && isVarByte(s[j]) {
			j++
		}
		return s[i:j]
	}
	return "other"
}

func isVarByte(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// optIn describes one opt-in switch of the real suites.
type optIn struct {
	Env  string // the variable that switches the suite on
	Flag string // the verify flag that sets it
	Why  string
}

var optIns = []optIn{
	{"PAGEZERO_VICE_TESTS", "-vice", "real VICE (x64sc, with -sounddev dummy)"},
	{"PAGEZERO_REAL_TOOLS", "-real", "real assemblers"},
	{"PAGEZERO_ASM_TOOLS", "-asm", "real assembler tool suites"},
	{"PAGEZERO_C_TOOLS", "-c", "real C compilers (cc65, Oscar64, llvm-mos)"},
}

// skipReport renders the skip counts as lines: the opt-in switches first,
// then the other variables by count. Zero counts are not listed.
func skipReport(sum testSummary) []string {
	var lines []string
	known := map[string]bool{}
	for _, o := range optIns {
		known[o.Env] = true
		if n := sum.Skips[o.Env]; n > 0 {
			lines = append(lines, fmt.Sprintf("%d skipped: %s not set (%s; run with %s)", n, o.Env, o.Why, o.Flag))
		}
	}
	var rest []string
	for k := range sum.Skips {
		if !known[k] {
			rest = append(rest, k)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		if sum.Skips[rest[i]] != sum.Skips[rest[j]] {
			return sum.Skips[rest[i]] > sum.Skips[rest[j]]
		}
		return rest[i] < rest[j]
	})
	for _, k := range rest {
		why := "tool or data not configured"
		if k == "other" {
			why = "no variable named in the skip message"
		}
		lines = append(lines, fmt.Sprintf("%d skipped: %s (%s)", sum.Skips[k], k, why))
	}
	return lines
}

// tail returns the last n lines of s.
func tail(s string, n int) string {
	s = strings.TrimRight(s, "\r\n")
	end := len(s)
	for ; n > 0; n-- {
		i := strings.LastIndexByte(s[:end], '\n')
		if i < 0 {
			return s
		}
		end = i
	}
	return s[end+1:]
}
