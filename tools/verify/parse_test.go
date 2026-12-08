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
