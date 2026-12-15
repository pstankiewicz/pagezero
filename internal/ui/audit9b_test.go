package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// A9-1, A9-P2: Polish pause hints say "wstrzymaj", never the Stop name.
func TestPausePolishHints(t *testing.T) {
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"dbg_target_running", "status_rewind_running", "dbg_mem_ro_running", "status_debug_stopped_plain"} {
		g := strings.ToLower(pl.T(k))
		if strings.Contains(g, "zatrzym") || !strings.Contains(g, "wstrzym") {
			t.Errorf("pl %s = %q", k, g)
		}
	}
	en, _ := i18n.New("en")
	if g := en.T("status_debug_stopped_plain"); !strings.Contains(g, "paused") {
		t.Errorf("en stopped_plain = %q", g)
	}
}

// A9-P1: the short Problems header is readable words, no letter codes.
func TestProblemsShortFormReadable(t *testing.T) {
	data := map[string]any{"Errors": 2, "Warnings": 0, "Pass": 1, "Fail": 1, "Total": 2}
	want := map[string][]string{"en": {"Errors 2  Warn 0", "Tests ok 1/2"}, "pl": {"Błędy 2  Ostrz. 0", "Testy ok 1/2"}}
	for lang, w := range want {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		if g := tr.TF("problems_counts_short", data); g != w[0] {
			t.Errorf("%s counts %q", lang, g)
		}
		if g := tr.TF("problems_tests_badge_short", data); g != w[1] {
			t.Errorf("%s tests %q", lang, g)
		}
	}
}

// A9-P3: a disabled profiler button names its reason to assistive tech.
func TestDisabledDockButtonNamesReason(t *testing.T) {
	b := dockBtn{label: "Reset", tip: "Needs a debug session."}
	if g := dockBtnA11yName(b, b.label); g != "Reset: Needs a debug session." {
		t.Errorf("%q", g)
	}
	b.enabled = true
	if g := dockBtnA11yName(b, b.label); g != "Reset" {
		t.Errorf("enabled: %q", g)
	}
}
