package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pagezero/internal/leakcheck"
)

// soakChildEnv marks the re-executed test binary that performs a soak.
const soakChildEnv = "PAGEZERO_SOAK_CHILD"

// soakIsolate runs the calling soak test in a fresh process and reports
// whether it did (the caller then returns). The soak judges the heap against
// its own first cycles; in the shared test process the heap holds what
// hundreds of earlier tests left and their background work still moves it.
// In the child (soakChildEnv set) it returns false and the test runs.
func soakIsolate(t *testing.T) (done bool) {
	t.Helper()
	if testing.Short() {
		t.Skip("soak test")
	}
	if os.Getenv(soakChildEnv) != "" {
		return false
	}
	out, err := runSoakChild(t.Name(), nil)
	if err != nil {
		// The cause (panic, FAIL line, leak message) is at the end of the
		// child's output, and the harness keeps only the start of a test's
		// output, so the message carries the tail.
		t.Fatalf("%s failed in its own process (%v); last output of the child:\n%s", t.Name(), err, tail(out, 3000))
	}
	t.Logf("soak passed in its own process:\n%s", tail(out, 1500))
	return true
}

// runSoakChild re-executes this test binary for one test.
func runSoakChild(name string, env []string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	args := []string{"-test.run=^" + name + "$", "-test.v", "-test.count=1", "-test.timeout=20m"}
	// Keep the parent's coverage-free flags out; the race detector is a
	// build property and carries over by itself.
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), soakChildEnv+"=1")
	cmd.Env = append(cmd.Env, env...)
	b, err := cmd.CombinedOutput()
	return string(b), err
}

func tail(s string, n int) string {
	if len(s) > n {
		return "..." + s[len(s)-n:]
	}
	return s
}

// A synthetic leak: the child grows its heap by 1 MB in every cycle.
var soakLeaked [][]byte

func TestSoakSyntheticLeak(t *testing.T) {
	if os.Getenv("PAGEZERO_SOAK_SYNTHETIC") == "" {
		t.Skip("runs only as the child of TestSoakDetectorFailsOnLeak")
	}
	leakcheck.Soak(t, soakLimits("synthetic leak"), 8, 0, func(int) leakcheck.Sample {
		b := make([]byte, 1<<20)
		for i := range b {
			b[i] = byte(i)
		}
		soakLeaked = append(soakLeaked, b)
		return leakcheck.Take()
	})
}

// The leak detector still fails a leak when the soak runs in a child.
func TestSoakDetectorFailsOnLeak(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	start := time.Now()
	out, err := runSoakChild("TestSoakSyntheticLeak", []string{"PAGEZERO_SOAK_SYNTHETIC=1"})
	if err == nil {
		t.Fatalf("the child passed with a leak of 1 MB per cycle:\n%s", out)
	}
	if !strings.Contains(out, "heap grew") {
		t.Fatalf("the child failed, but not on the leak:\n%s", tail(out, 2000))
	}
	t.Logf("leak found in the child after %v", time.Since(start))
}
