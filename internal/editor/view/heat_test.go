package view

import "testing"

func TestHeatHookRunsForVisibleLinesAndDefaultsOff(t *testing.T) {
	h := newHarness(t, "lda #0\nsta $d020\nrts")
	h.frame()
	if h.ed.Heat != nil {
		t.Fatal("heat is on by default")
	}
	seen := map[int]bool{}
	h.ed.Heat = func(line int) float32 {
		seen[line] = true
		return []float32{0, 0.5, 1}[line]
	}
	h.frame()
	if !seen[0] || !seen[1] || !seen[2] || len(seen) != 3 {
		t.Fatalf("lines asked for: %v", seen)
	}
}

func TestHeatColorScale(t *testing.T) {
	var e Editor
	e.Style = DefaultStyle
	if c := e.heatColor(0, 1); c.R != DefaultStyle.HeatCold.R || c.G != DefaultStyle.HeatCold.G || c.A != 255 {
		t.Fatalf("cold %+v", c)
	}
	if c := e.heatColor(1, 0.5); c.R != DefaultStyle.HeatHot.R || c.B != DefaultStyle.HeatHot.B || c.A != 128 && c.A != 127 {
		t.Fatalf("hot %+v", c)
	}
	// Out of range values are clamped, not wrapped.
	if a, b := e.heatColor(7, 1), e.heatColor(1, 1); a != b {
		t.Fatalf("%+v %+v", a, b)
	}
	if a, b := e.heatColor(-3, 9), e.heatColor(0, 1); a != b {
		t.Fatalf("%+v %+v", a, b)
	}
}
