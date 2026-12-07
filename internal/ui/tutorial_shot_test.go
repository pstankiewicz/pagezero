package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

// TestTutorialScreenshot renders the tutorial panel and the hint strip with a
// scratch project made from synthetic data. It runs only with PZ_SHOTS=<dir>,
// because it needs a GPU context.
func TestTutorialScreenshot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 rem scratch\n"}, "main.bas")
		h.size = image.Pt(1280, 720)
		h.s.beginTutorial("basic", filepath.Join(t.TempDir(), "tut"))
		if h.s.tut.run == nil {
			t.Fatalf("tutorial not started: %q", h.s.status)
		}
		h.frame()
		h.frame()
		h.shot(t, dir, "tutorial-"+lang+".png")
	}
}
