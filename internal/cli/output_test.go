package cli

import "testing"

// Cutting a long list keeps every error and drops warnings first.
func TestCapProblemsKeepsErrors(t *testing.T) {
	var ps []Problem
	for i := 0; i < maxProblems+50; i++ {
		ps = append(ps, Problem{Severity: "warning", Message: "w"})
	}
	ps = append(ps, Problem{Severity: "error", Message: "last"})
	got := capProblems(ps)
	if len(got) != maxProblems || got[0].Message != "last" || got[0].Severity != "error" {
		t.Fatalf("%d %+v", len(got), got[0])
	}
	if len(capProblems(nil)) != 0 {
		t.Error("nil")
	}
}
