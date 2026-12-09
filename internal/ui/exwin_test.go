package ui

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
)

func TestExamplesWindowFiltersAndOpens(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdHelpExamples)
	h.frame()
	w := &s.exw
	if !w.open || len(w.shown) < 10 {
		t.Fatalf("open %v shown %d", w.open, len(w.shown))
	}
	all := len(w.shown)
	w.search.SetText("raster")
	w.refilter()
	if len(w.shown) == 0 || len(w.shown) >= all {
		t.Fatalf("search: %d of %d", len(w.shown), all)
	}
	h.frame()
	if len(s.exPreviewLines()) == 0 {
		t.Error("no README preview")
	}
	w.showSrc = true
	if len(s.exPreviewLines()) == 0 {
		t.Error("no source preview")
	}
	w.search.SetText("")
	w.mach = 99 % len(w.machines)
	w.refilter()
	h.frame()
}

func TestExampleTargetNeverReusesAFullFolder(t *testing.T) {
	d := t.TempDir()
	if got := exampleTarget(d, "x"); got != d {
		t.Errorf("empty folder: %q", got)
	}
	if err := os.WriteFile(filepath.Join(d, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := exampleTarget(d, "x"); got != filepath.Join(d, "pagezero-example-x") {
		t.Errorf("full folder: %q", got)
	}
}
