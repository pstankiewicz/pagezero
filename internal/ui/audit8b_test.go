package ui

import (
	"fmt"
	"gioui.org/io/key"
	"gioui.org/layout"
	"image"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
)

func testProblems() []problems.Problem {
	return []problems.Problem{
		{Severity: toolchain.Info, Tool: "6502 test", Key: "t65_pass"},
		{Severity: toolchain.Error, Tool: "6502 test", Key: "t65_fail"},
		{Severity: toolchain.Error, Tool: "acme"},
	}
}

// The test badge of the Problems header stays in view in a narrow window: the
// long text is swapped for the short one, never cut off.
func TestProblemsHeaderKeepsTestBadgeNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{1280, 640, 420} {
			r := newDebugRig(t)
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			r.s.tr = tr
			r.size = image.Pt(w, 800)
			r.s.probs.Set(testProblems())
			r.s.toggleProblems()
			r.frame()
			r.frame()
			got := r.s.panel.counts
			long := r.s.problemCounts(false)
			short := r.s.problemCounts(true)
			if got != long && got != short {
				t.Fatalf("%s %d px: header counts %q, want %q or %q", lang, w, got, long, short)
			}
			if w == 1280 && got != long {
				t.Errorf("%s %d px: %q, want the long form", lang, w, got)
			}
			if !strings.Contains(got, "1") || got == tr.T("problems_counts") {
				t.Errorf("%s %d px: no test badge in %q", lang, w, got)
			}
			// The shown text fits the room (no ellipsis needed).
			gtx := layout.Context{Ops: &r.ops, Constraints: layout.Exact(r.size), Metric: r.metric()}
			if tw := textWidth(gtx, r.s.th, 12, got); w <= 640 && tw > w-130-120 {
				t.Errorf("%s %d px: %q is %d px wide", lang, w, got, tw)
			}
		}
	}
}

// A full ask queue refuses a new question and keeps the shown and waiting ones.
func TestAskQueueOverflowKeepsQuestions(t *testing.T) {
	r := newDebugRig(t)
	s := r.s
	for _, l := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		s.ask("q"+l, "", []askButton{{label: "OK", act: func() {}}}, nil)
	}
	if s.gfx.ask == nil || s.gfx.ask.label != "qa" || len(s.gfx.askQueue) != maxAskQueue {
		t.Fatalf("shown %v, queue %d", s.gfx.ask, len(s.gfx.askQueue))
	}
	if s.status != s.tr.T("ask_overflow_ignored") {
		t.Errorf("status %q", s.status)
	}
}

// Two questions with the same label but other buttons are both asked.
func TestAskDedupeComparesButtons(t *testing.T) {
	r := newDebugRig(t)
	s := r.s
	s.ask("Same?", "", []askButton{{label: "A", act: func() {}}}, nil)
	s.ask("Same?", "", []askButton{{label: "B", act: func() {}}}, nil)
	if len(s.gfx.askQueue) != 1 {
		t.Fatalf("queue %d, want 1", len(s.gfx.askQueue))
	}
}

// Debug to Here drops its one-shot breakpoint when the program stops on
// another breakpoint first.
func TestDebugToHereDropsOneShotOnOtherStop(t *testing.T) {
	r := newDebugRig(t)
	r.s.ctl.ToggleBreakpoint("a.bas", 3)
	items := labelsOf(r.s.gutterMenu(r.s.cur, 1))
	items[r.s.tr.T("dbg_ctx_debug_to")].act()
	r.waitFor("debug session", func() bool { return r.s.dbg != nil && !r.s.ctl.Status().Busy })
	r.stopAt(3)
	r.waitFor("one-shot removed", func() bool { r.frame(); return r.s.oneShot == nil })
	if !sameInts(r.bpLines(), []int{3}) {
		t.Fatalf("breakpoints %v, want only line 3", r.bpLines())
	}
}

// The wording: a paused program is "Paused", never "Stopped", and the Polish
// Pause is "Wstrzymaj" in the toolbar and the dock.
func TestPauseWording(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		if lang == "pl" && (tr.T("dbg_act_pause") != tr.T("dbgbar_pause") || tr.T("cmd_pause") != tr.T("dbgbar_pause")) {
			t.Errorf("Polish Pause names differ: %q %q %q", tr.T("dbg_act_pause"), tr.T("dbgbar_pause"), tr.T("cmd_pause"))
		}
		for _, k := range []string{"dbgbar_state_stopped", "dbgbar_state_stopped_plain", "dbgbar_state_stopped_drive"} {
			if g := tr.T(k); strings.Contains(g, "Stopped") || strings.Contains(g, "Zatrzymano") {
				t.Errorf("%s %s = %q", lang, k, g)
			}
		}
	}
}

// Escape, like Enter, is ignored for a moment on a question that just came
// from the queue.
func TestAskEscapeGuardOnPromoted(t *testing.T) {
	r := newDebugRig(t)
	s := r.s
	btn := []askButton{{label: "OK", act: func() {}}}
	s.ask("one", "", btn, nil)
	s.ask("two", "", btn, nil)
	r.frame()
	r.press(key.NameEscape, 0) // closes "one", "two" appears
	if s.gfx.ask == nil || s.gfx.ask.label != "two" {
		t.Fatalf("shown %v", s.gfx.ask)
	}
	r.frame()
	r.press(key.NameEscape, 0) // a double tap: ignored
	if s.gfx.ask == nil || s.gfx.ask.label != "two" {
		t.Fatal("the second Escape closed the promoted question")
	}
}

// TestProblemsBadgeScreenshots renders the Problems header with a test result
// in narrow windows. It runs only with PZ_SHOTS=<dir>.
func TestProblemsBadgeScreenshots(t *testing.T) {
	dir := showcaseDir(t)
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{420, 640} {
			r := newDebugRig(t)
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			r.s.tr = tr
			r.size = image.Pt(w, 700)
			r.s.probs.Set(testProblems())
			r.s.toggleProblems()
			r.frame()
			r.frame()
			r.shot(t, dir, fmt.Sprintf("problems-badge-%s-%d.png", lang, w))
		}
	}
}
