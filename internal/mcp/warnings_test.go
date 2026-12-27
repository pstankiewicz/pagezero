package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/cli"
)

func sampleProblems() []cli.Problem {
	return []cli.Problem{
		{File: "a.sbas", Line: 3, Severity: "error", Message: "bad thing"},
		{File: "a.sbas", Line: 10, Severity: "warning", Message: "DIM after its use in line 5: this stops"},
		{File: "a.sbas", Line: 11, Severity: "warning", Message: "DIM after its use in line 77: this stops"},
		{File: "a.sbas", Line: 12, Severity: "warning", Message: "unused label"},
		{File: "a.sbas", Line: 13, Severity: "info", Message: "for loop runs once"},
	}
}

func TestKindOf(t *testing.T) {
	if a, b := kindOf("DIM after its use in line 5: x"), kindOf("DIM after its use in line 120: y"); a != b || a != "DIM after its use in line N" {
		t.Errorf("%q %q", a, b)
	}
	if got := kindOf("the handler never reads $DC0D at line 12 and $D019: x"); got != "the handler never reads $DC0D at line N and $D019" {
		t.Errorf("hex kept whole: %q", got)
	}
	if got := kindOf(strings.Repeat("é", 200)); len(got) > maxKindText || strings.ContainsRune(got, '\uFFFD') {
		t.Errorf("cut %d", len(got))
	}
}

func TestWarningsSummaryByDefault(t *testing.T) {
	out := map[string]any{}
	applyWarnings(out, sampleProblems(), warnOpts{})
	if l := out["problems"].([]cli.Problem); len(l) != 1 || l[0].Severity != "error" {
		t.Fatalf("problems %v", l)
	}
	sum := out["warning_summary"].([]map[string]any)
	if len(sum) != 3 || sum[0]["count"] != 2 || sum[0]["kind"] != "DIM after its use in line N" {
		t.Fatalf("summary %v", sum)
	}
	if c := out["warning_counts"].(map[string]int); c["warning"] != 3 || c["info"] != 1 {
		t.Fatalf("counts %v", c)
	}
	if out["warnings_hint"] == nil {
		t.Error("no hint")
	}
}

func TestWarningsNoneAllAndSeverity(t *testing.T) {
	out := map[string]any{}
	applyWarnings(out, sampleProblems(), warnOpts{Warnings: "none"})
	if out["warning_summary"] != nil || len(out["problems"].([]cli.Problem)) != 1 || out["warning_counts"] == nil {
		t.Fatalf("none %v", out)
	}
	out = map[string]any{}
	applyWarnings(out, sampleProblems(), warnOpts{Warnings: "all"})
	if len(out["problems"].([]cli.Problem)) != 5 || out["warning_summary"] != nil {
		t.Fatalf("all %v", out)
	}
	out = map[string]any{}
	applyWarnings(out, sampleProblems(), warnOpts{Warnings: "all", Severity: "warning"})
	if len(out["problems"].([]cli.Problem)) != 4 {
		t.Fatalf("warning+ %v", out["problems"])
	}
	out = map[string]any{}
	applyWarnings(out, sampleProblems(), warnOpts{Warnings: "all", Severity: "error"})
	if len(out["problems"].([]cli.Problem)) != 1 {
		t.Fatalf("error only %v", out["problems"])
	}
	// no warnings: no summary keys
	out = map[string]any{}
	applyWarnings(out, sampleProblems()[:1], warnOpts{})
	if out["warning_summary"] != nil || out["warnings_hint"] != nil {
		t.Fatalf("clean %v", out)
	}
}

func TestBuildWarningsParameter(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if b := r.ok("build", map[string]any{"warnings": "all", "severity": "warning"}); b["ok"] != true || b["problems"] == nil {
		t.Fatalf("%v", b)
	}
	if _, isErr, _ := r.tool("build", map[string]any{"warnings": "some"}); !isErr {
		t.Error("bad warnings accepted")
	}
	if _, isErr, _ := r.tool("build", map[string]any{"severity": "fatal"}); !isErr {
		t.Error("bad severity accepted")
	}
}
