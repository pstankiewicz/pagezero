package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

func basicHarness(t *testing.T, toml string) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": toml, "src/main.bas": "10 print 1\n"})
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	opts := Options{Tr: tr, Path: root, Deps: &deps, Config: &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(opts, func() {})
	h.frame()
	h.frame()
	if !strings.HasSuffix(h.s.doc.Path, "main.bas") {
		t.Fatalf("shown %q", h.s.doc.Path)
	}
	return h
}

func TestPreviewOptionsForMoSpeedTarget(t *testing.T) {
	h := basicHarness(t, "name = \"d\"\n[[targets]]\nlanguage = \"basic\"\ncompiler = \"mospeed\"\nmospeed_options = [\"nlangopt=false\", \"compactlevel=4\"]\nsources = [\"src/main.bas\"]\n")
	o := h.s.previewOptions(h.s.cur, "src/main.bas")
	if o["compiler"] != "mospeed" || o["mospeed_options"] != "nlangopt=false\ncompactlevel=4" {
		t.Errorf("options: %v", o)
	}
}

func TestPreviewOptionsPlainBasicStaysBuiltin(t *testing.T) {
	h := basicHarness(t, "name = \"d\"\n[[targets]]\nlanguage = \"basic\"\nsources = [\"src/main.bas\"]\n")
	if o := h.s.previewOptions(h.s.cur, "src/main.bas"); o != nil {
		t.Errorf("options: %v", o)
	}
}
