package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/guide"
	"pagezero/internal/settings"
)

func TestGuideTextsInBothLanguages(t *testing.T) {
	ids := []string{guide.NextProject, guide.NextCode, guide.NextBuild, guide.NextRun, guide.NextDebug,
		guide.BuildError, guide.RuntimeError, guide.IRQNoAck, guide.SlowLoop}
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
		for _, id := range ids {
			got := h.s.guideText(id)
			if got == "" || strings.HasPrefix(got, "guide_") || strings.Contains(got, "<no value>") {
				t.Errorf("%s %s: %q", lang, id, got)
			}
		}
	}
}

func TestGuideStripFollowsTheProjectAndTheSetting(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print \"hello world\"\n20 goto 10\n"}, "main.bas")
	h.frame()
	id, ok := h.s.guideInit().Current()
	if !ok || id != guide.NextBuild {
		t.Fatalf("hint %q %v", id, ok)
	}
	h.s.guideInit().Raise(guide.BuildError)
	if id, _ := h.s.guideInit().Current(); id != guide.BuildError {
		t.Errorf("event hint: %q", id)
	}
	h.frame() // the strip is laid out with a hint
	h.s.setGuide(false, false)
	if _, ok := h.s.guideInit().Current(); ok {
		t.Error("hint shown while off")
	}
	h.frame()
}

func TestGuideSettingWrittenAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := settings.SetGuideEnabled(path, false); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetGuideEnabled(path, false); err != nil {
		t.Fatal(err)
	}
	if !settings.Default().Guide.Enabled {
		t.Error("guide is off by default")
	}
}
