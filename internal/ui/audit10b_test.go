package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// A10-1, A10-P2: a disabled button carries its reason as tip and accessible
// name; an enabled one keeps its own tip.
func TestOffBtnReason(t *testing.T) {
	b := offBtn("Record", false, "Needs a debug session.", nil)
	if b.tip != "Needs a debug session." {
		t.Errorf("tip %q", b.tip)
	}
	if g := dockBtnA11yName(b, b.label); g != "Record: Needs a debug session." {
		t.Errorf("name %q", g)
	}
	if on := offBtn("Clear", true, "reason", nil); on.tip != "" {
		t.Errorf("enabled tip %q", on.tip)
	}
}

func TestOffReasonsAllLanguages(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		if s.captureOffReason(false, false) != tr.T("prof_off_nosession") {
			t.Errorf("%s: no session", lang)
		}
		if s.captureOffReason(true, true) != tr.T("prof_busy") {
			t.Errorf("%s: busy", lang)
		}
		if s.captureOffReason(true, false) != "" {
			t.Errorf("%s: capture should be on", lang)
		}
		if s.cancelOffReason(false) != tr.T("prof_off_nosession") || s.cancelOffReason(true) != tr.T("off_nothing_running") {
			t.Errorf("%s: cancel reasons", lang)
		}
		for _, k := range []string{"cov_off_sampling", "cov_off_nodata", "vic_off_nodata", "tl_off_nodata", "off_nothing_running"} {
			if g := tr.T(k); g == "" || g == k {
				t.Errorf("%s: %s missing (%q)", lang, k, g)
			}
		}
	}
}

// A10-P1: the counting status is short enough for a 1280 px dock and keeps
// the Profile (on) instruction; the hint wraps whole.
func TestProfilerCountingTextsFit(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, _ := i18n.New(lang)
		st := tr.T("prof_mode_counting")
		if n := len([]rune(st)); n > 95 {
			t.Errorf("%s: status %d chars", lang, n)
		}
		if strings.Contains(strings.ToLower(st), "heat") || strings.Contains(strings.ToLower(st), "ciepła") {
			t.Errorf("%s: Heat map sentence still in the status", lang)
		}
		hint := tr.T("prof_none")
		var got []string
		for _, l := range wrapCols(hint, 60) {
			if len([]rune(l)) > 60 {
				t.Errorf("%s: line too long %q", lang, l)
			}
			got = append(got, l)
		}
		if strings.Join(got, " ") != hint {
			t.Errorf("%s: wrapped hint lost text", lang)
		}
	}
}
