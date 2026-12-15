package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ui/icons"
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

// A11-P1: the icon buttons of a narrow VIC tab keep the reason of a button
// that is off, after its name; an enabled one is named by its label only.
func TestVicNarrowButtonsKeepReason(t *testing.T) {
	btns := []dockBtn{
		offBtn("Capture", true, "", nil),
		offBtn("Cancel", false, "Nothing is running to cancel.", nil),
		offBtn("Clear", false, "No frame.", nil),
		offBtn("All", true, "No frame.", nil),
		offBtn("Copy", false, "", nil),
	}
	vicNarrowButtons(btns, true)
	want := []string{"Capture", "Cancel: Nothing is running to cancel.", "Clear: No frame.", "All", "Copy"}
	for i, b := range btns {
		if b.tip != want[i] {
			t.Errorf("button %d: tip %q, want %q", i, b.tip, want[i])
		}
		// An icon button is named by its tip (drawDockBtn).
		if b.icon == icons.None {
			t.Errorf("button %d: not an icon button", i)
		}
	}
}

// A11-P2: the texts for the other tab's capture exist in both languages and
// differ from the plain reason; Cancel shows them when given.
func TestCancelOffReasonOtherCapture(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, _ := i18n.New(lang)
		s := &state{tr: tr}
		tl, vic := tr.T("off_other_running_tl"), tr.T("off_other_running_vic")
		if tl == "off_other_running_tl" || vic == "off_other_running_vic" || tl == vic || tl == tr.T("off_nothing_running") {
			t.Errorf("%s: texts %q %q", lang, tl, vic)
		}
		if g := s.cancelOffReason(true, tl); g != tl {
			t.Errorf("%s: other busy %q", lang, g)
		}
		if g := s.cancelOffReason(false, tl); g != tr.T("prof_off_nosession") {
			t.Errorf("%s: no session %q", lang, g)
		}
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
		if s.cancelOffReason(false, "") != tr.T("prof_off_nosession") || s.cancelOffReason(true, "") != tr.T("off_nothing_running") {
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
