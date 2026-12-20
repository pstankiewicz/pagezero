package main

import (
	"bytes"
	"strings"
	"testing"
)

const sample = `{"Action":"run","Package":"p","Test":"TestA"}
{"Action":"output","Package":"p","Test":"TestA","Output":"    real_test.go:24: set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE\n"}
{"Action":"skip","Package":"p","Test":"TestA"}
{"Action":"run","Package":"p","Test":"TestB"}
{"Action":"output","Package":"p","Test":"TestB","Output":"    x_test.go:3: set PAGEZERO_DASM and PAGEZERO_VICE_TESTS\n"}
{"Action":"skip","Package":"p","Test":"TestB"}
{"Action":"run","Package":"p","Test":"TestC"}
{"Action":"output","Package":"p","Test":"TestC","Output":"    y_test.go:3: not on this OS\n"}
{"Action":"skip","Package":"p","Test":"TestC"}
{"Action":"pass","Package":"p","Test":"TestD"}
{"Action":"run","Package":"p","Test":"TestE"}
{"Action":"output","Package":"p","Test":"TestE","Output":"    e_test.go:9: boom\n"}
{"Action":"fail","Package":"p","Test":"TestE"}
{"Action":"output","Package":"p","Output":"FAIL\n"}
{"Action":"fail","Package":"p"}
not json
`

func TestParseTestJSON(t *testing.T) {
	var text bytes.Buffer
	sum, err := parseTestJSON(strings.NewReader(sample), &text)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Passed != 1 || sum.Failed != 1 || sum.Skipped != 3 {
		t.Fatalf("summary %+v", sum)
	}
	if sum.Skips["PAGEZERO_VICE_TESTS"] != 1 || sum.Skips["PAGEZERO_DASM"] != 1 || sum.Skips["other"] != 1 {
		t.Fatalf("skips %+v", sum.Skips)
	}
	if !strings.Contains(sum.Failures, "boom") || strings.Contains(sum.Failures, "PAGEZERO") {
		t.Fatalf("failures %q", sum.Failures)
	}
	if !strings.Contains(text.String(), "FAIL\n") || !strings.Contains(text.String(), "not json\n") {
		t.Fatalf("text %q", text.String())
	}
}

func TestSkipVariable(t *testing.T) {
	for in, want := range map[string]string{
		"set PAGEZERO_REAL_TOOLS=1 to run": "PAGEZERO_REAL_TOOLS",
		"set PZ_SHOTS=<dir>":               "PZ_SHOTS",
		"XPAGEZERO_A then PAGEZERO_B":      "PAGEZERO_B",
		"nothing here":                     "other",
		"":                                 "other",
	} {
		if got := skipVariable(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestSkipReport(t *testing.T) {
	sum := testSummary{Skips: map[string]int{"PAGEZERO_VICE_TESTS": 15, "PAGEZERO_C_TOOLS": 2, "PAGEZERO_DASM": 4, "other": 1}}
	got := strings.Join(skipReport(sum), "\n")
	for _, want := range []string{"15 skipped: PAGEZERO_VICE_TESTS not set", "run with -vice", "2 skipped: PAGEZERO_C_TOOLS", "run with -c", "4 skipped: PAGEZERO_DASM", "1 skipped: other"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "PAGEZERO_REAL_TOOLS") {
		t.Errorf("zero count listed:\n%s", got)
	}
}

func TestSummaryAdd(t *testing.T) {
	a := testSummary{Passed: 1, Skipped: 1, Skips: map[string]int{"x": 1}}
	a.add(testSummary{Passed: 2, Failed: 1, Skipped: 2, Skips: map[string]int{"x": 1, "y": 1}})
	if a.Passed != 3 || a.Failed != 1 || a.Skipped != 3 || a.Skips["x"] != 2 || a.Skips["y"] != 1 {
		t.Fatalf("%+v", a)
	}
}

func TestTail(t *testing.T) {
	if got := tail("a\nb\nc\nd\n", 2); got != "c\nd" {
		t.Fatalf("%q", got)
	}
	if got := tail("a\nb", 5); got != "a\nb" {
		t.Fatalf("%q", got)
	}
}

func TestRaceList(t *testing.T) {
	if raceList("all") != allRacePkgs || raceList("./a") != "./a" {
		t.Fatal("raceList")
	}
	if !strings.Contains(allRacePkgs, "./internal/ui/...") || strings.Contains(quickRacePkgs, "./internal/ui/...") {
		t.Fatal("race lists")
	}
}

// parse runs the parser over a synthetic stream.
func parse(t *testing.T, stream string) testSummary {
	t.Helper()
	sum, err := parseTestJSON(strings.NewReader(stream), &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestPackageFailWithoutTest(t *testing.T) {
	// TestMain leak check: every test passes, the package fails.
	sum := parse(t, `{"Action":"start","Package":"p/leak"}
{"Action":"run","Package":"p/leak","Test":"TestA"}
{"Action":"pass","Package":"p/leak","Test":"TestA"}
{"Action":"output","Package":"p/leak","Output":"PASS\n"}
{"Action":"output","Package":"p/leak","Output":"leakcheck: 2 goroutines leaked\n"}
{"Action":"output","Package":"p/leak","Output":"FAIL\tp/leak\t1.2s\n"}
{"Action":"fail","Package":"p/leak"}
`)
	if sum.Failed != 0 || len(sum.FailedPkgs) != 1 || sum.FailedPkgs[0] != "p/leak" {
		t.Fatalf("summary %+v", sum)
	}
	if !strings.Contains(sum.Failures, "goroutines leaked") || !strings.Contains(sum.Failures, "package p/leak") {
		t.Fatalf("failures %q", sum.Failures)
	}
}

func TestPackageFailAfterFailedTestIsNotRepeated(t *testing.T) {
	sum := parse(t, `{"Action":"run","Package":"p","Test":"TestE"}
{"Action":"output","Package":"p","Test":"TestE","Output":"boom\n"}
{"Action":"fail","Package":"p","Test":"TestE"}
{"Action":"fail","Package":"p"}
`)
	if sum.Failed != 1 || len(sum.FailedPkgs) != 0 || !strings.Contains(sum.Failures, "boom") {
		t.Fatalf("summary %+v failures %q", sum, sum.Failures)
	}
}

func TestBuildFailure(t *testing.T) {
	sum := parse(t, `{"ImportPath":"p/b [p/b.test]","Action":"build-output","Output":"# p/b [p/b.test]\n"}
{"ImportPath":"p/b [p/b.test]","Action":"build-output","Output":"b_test.go:5:2: undefined: x\n"}
{"ImportPath":"p/b [p/b.test]","Action":"build-fail"}
{"Action":"start","Package":"p/b"}
{"Action":"output","Package":"p/b","Output":"FAIL\tp/b [build failed]\n"}
{"Action":"fail","Package":"p/b","Elapsed":0}
`)
	if len(sum.FailedPkgs) != 1 || !strings.Contains(sum.Failures, "[build failed]") || !strings.Contains(sum.Failures, "undefined: x") {
		t.Fatalf("summary %+v failures %q", sum, sum.Failures)
	}
}

func TestPanicInTestMain(t *testing.T) {
	sum := parse(t, `{"Action":"start","Package":"p/m"}
{"Action":"output","Package":"p/m","Output":"panic: setup broke\n"}
{"Action":"output","Package":"p/m","Output":"goroutine 1 [running]:\n"}
{"Action":"output","Package":"p/m","Output":"FAIL\tp/m\t0.1s\n"}
{"Action":"fail","Package":"p/m"}
`)
	if len(sum.FailedPkgs) != 1 || !strings.Contains(sum.Failures, "panic: setup broke") {
		t.Fatalf("summary %+v failures %q", sum, sum.Failures)
	}
}

func TestTimeoutKilledStream(t *testing.T) {
	// The stream ends mid-test: the process was killed, no package result.
	sum := parse(t, `{"Action":"start","Package":"p/slow"}
{"Action":"run","Package":"p/slow","Test":"TestSlow"}
{"Action":"output","Package":"p/slow","Test":"TestSlow","Output":"working\n"}
{"Action":"start","Package":"p/ok"}
{"Action":"pass","Package":"p/ok"}
`)
	if len(sum.FailedPkgs) != 1 || sum.FailedPkgs[0] != "p/slow" {
		t.Fatalf("summary %+v", sum)
	}
	if !strings.Contains(sum.Failures, "running: TestSlow") || !strings.Contains(sum.Failures, "working") {
		t.Fatalf("failures %q", sum.Failures)
	}
}

func TestChildProcessFailureNamesTheTest(t *testing.T) {
	// soakIsolate fails the parent test with the tail of the child's output.
	sum := parse(t, `{"Action":"run","Package":"p/ui","Test":"TestSoakX"}
{"Action":"output","Package":"p/ui","Test":"TestSoakX","Output":"    soak_isolate_test.go:30: TestSoakX failed in its own process (exit status 2); last output of the child:\n"}
{"Action":"output","Package":"p/ui","Test":"TestSoakX","Output":"panic: child died\n"}
{"Action":"fail","Package":"p/ui","Test":"TestSoakX"}
{"Action":"fail","Package":"p/ui"}
`)
	if sum.Failed != 1 || len(sum.FailedPkgs) != 0 || !strings.Contains(sum.Failures, "child died") {
		t.Fatalf("summary %+v failures %q", sum, sum.Failures)
	}
}

func TestNonJSONOutputIsKept(t *testing.T) {
	sum := parse(t, "go: downloading x\ncannot find package\n{\"Action\":\"pass\",\"Package\":\"p\"}\n")
	if sum.Failed != 0 || !strings.Contains(sum.Failures, "cannot find package") {
		t.Fatalf("failures %q", sum.Failures)
	}
}

func TestLinkerWarningDoesNotFailAPackage(t *testing.T) {
	sum := parse(t, `{"ImportPath":"p/ok.test","Action":"build-output","Output":"ld: warning: ignoring duplicate libraries\n"}
{"Action":"start","Package":"p/ok"}
{"Action":"pass","Package":"p/ok"}
`)
	if len(sum.FailedPkgs) != 0 || sum.Failures != "" {
		t.Fatalf("summary %+v failures %q", sum, sum.Failures)
	}
}

func TestLoadablePackages(t *testing.T) {
	list := "m/a|\nm/a [m/a.test]|\nm/a.test|\nm/b|\nm/b [m/b.test]|bad\nm/c|bad\nm/d_test [m/d.test]|\n"
	got := strings.Join(loadablePackages(list), " ")
	if got != "m/a m/d" {
		t.Errorf("loadablePackages = %q, want %q", got, "m/a m/d")
	}
}
