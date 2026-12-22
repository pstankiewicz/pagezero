package ui

import (
	"strings"
	"testing"

	"pagezero/internal/extools"
	"pagezero/internal/i18n"
)

// The Problem line is a sentence in the UI's language for every reason, with
// a next step; the raw text is only in the tooltip (audit 49, C49-P1).
func TestToolProblemSentences(t *testing.T) {
	codes := []string{extools.ProblemNotAbsolute, extools.ProblemUnreadable, extools.ProblemNotFile,
		extools.ProblemTooLarge, extools.ProblemEmpty, extools.ProblemNotFolder, extools.ProblemNoMarker,
		extools.ProblemNoKernal, extools.ProblemNotRunnable, extools.ProblemOutput, extools.ProblemExec}
	hvsc, _ := extools.ByID("hvsc")
	got := map[string]map[string]string{}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		got[lang] = map[string]string{}
		for _, c := range codes {
			st := extools.State{Tool: hvsc, Status: extools.Broken, Code: c, Detail: "fork/exec /x: permission denied"}
			m := s.xtProblem(hvsc, st)
			if m == "" || strings.Contains(m, "xt_") || strings.Contains(m, "{{") {
				t.Errorf("%s %s: %q", lang, c, m)
			}
			if c != extools.ProblemOutput && strings.Contains(m, "fork/exec") {
				t.Errorf("%s %s: raw error in %q", lang, c, m)
			}
			got[lang][c] = m
			tip := s.xtProblemTip(st)
			if c == extools.ProblemOutput {
				if tip != "" {
					t.Errorf("%s: output is already quoted, tip %q", lang, tip)
				}
			} else if !strings.Contains(tip, "permission denied") {
				t.Errorf("%s %s: tip %q lacks the raw text", lang, c, tip)
			}
		}
	}
	for _, c := range codes {
		if got["pl"][c] == got["en"][c] {
			t.Errorf("%s: Polish equals English: %q", c, got["pl"][c])
		}
	}
}
