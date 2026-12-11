package ui

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/examples"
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

func TestExamplesWindowShowsScreenshotOrPlaceholder(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdHelpExamples)
	h.frame()
	w := &s.exw
	var with, without string
	for _, e := range w.all {
		if _, ok := examples.Shot(e.ID); ok && with == "" {
			with = e.ID
		}
		if _, ok := examples.Shot(e.ID); !ok && without == "" {
			without = e.ID
		}
	}
	if with == "" || without == "" {
		t.Fatalf("need one example with and one without a screenshot: %q %q", with, without)
	}
	if p := w.exPicture(with); !p.ok || p.size.X < 160 || p.size.Y < 100 {
		t.Errorf("%s: picture %+v", with, p)
	}
	if p := w.exPicture(without); p.ok {
		t.Errorf("%s: has a picture", without)
	}
	// Both kinds are drawn without a problem, in both languages.
	for _, id := range []string{with, without} {
		w.search.SetText(id)
		w.refilter()
		if len(w.shown) == 0 || w.shown[0].ID != id {
			t.Fatalf("%s is not listed", id)
		}
		h.frame()
	}
	txt := s.tr.TF("examples_no_preview", map[string]any{"Machine": "C64"})
	if txt == "" || txt == "examples_no_preview" {
		t.Errorf("placeholder text %q", txt)
	}
}
