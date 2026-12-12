package view

import "testing"

func TestCoverageHookRunsForVisibleLinesAndDefaultsOff(t *testing.T) {
	h := newHarness(t, "lda #0\nsta $d020\nrts")
	h.frame()
	if h.ed.Coverage != nil {
		t.Fatal("coverage is on by default")
	}
	seen := map[int]bool{}
	h.ed.Coverage = func(line int) CoverMark {
		seen[line] = true
		return []CoverMark{CoverHit, CoverMiss, CoverNone}[line]
	}
	h.frame()
	if len(seen) != 3 {
		t.Fatalf("lines asked for: %v", seen)
	}
	if DefaultStyle.CoverHit == DefaultStyle.CoverMiss || DefaultStyle.CoverHit.A != 255 {
		t.Fatal("coverage colours")
	}
}
