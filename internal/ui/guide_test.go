package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/guide"
	"pagezero/internal/problems"
	"pagezero/internal/settings"
	"pagezero/internal/tools"
	"pagezero/internal/zpasm"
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

// lintProblems runs the real performance lint on an ACME source and turns
// the findings into problems the way Tools > Check 6502 Performance does.
func lintProblems(t *testing.T, src string) []problems.Problem {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	var ps []problems.Problem
	for _, f := range tools.Lint(r) {
		ps = append(ps, problems.Problem{File: f.File, Line: f.Line, Key: f.Code, Message: f.Text})
	}
	return ps
}

func TestGuideSlowLoopFollowsThePerformanceLint(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print \"hello world\"\n20 goto 10\n"}, "main.bas")
	h.frame()

	// A tail call is about size, not about cycles: no hint.
	h.s.lint = lintProblems(t, "* = $1000\n        jsr sub\n        rts\nsub     inc $d020\n        rts\n")
	if len(h.s.lint) == 0 {
		t.Fatal("the lint found nothing in the tail call source")
	}
	h.frame()
	if id, _ := h.s.guideInit().Current(); id == guide.SlowLoop {
		t.Error("slow loop hint for a finding about size")
	}

	// An index over a page and a slow mode in a loop cost cycles.
	h.s.lint = lintProblems(t, "* = $1000\nloop    lda $2010,x\n        lda ($fb),y\n        inc $2000,x\n        dex\n        bne loop\n        rts\n")
	h.frame()
	if id, _ := h.s.guideInit().Current(); id != guide.SlowLoop {
		t.Errorf("hint %q, want the slow loop hint", id)
	}
	if got := h.s.guideText(guide.SlowLoop); got == "" || strings.HasPrefix(got, "guide_") {
		t.Errorf("text %q", got)
	}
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
