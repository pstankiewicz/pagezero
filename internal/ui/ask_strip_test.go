package ui

import (
	"image"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// A question with long text keeps all its buttons inside the strip at every
// window width, in English and in Polish: the label wraps and the buttons go
// on rows below it.
func TestAskStripButtonsStayInside(t *testing.T) {
	r := newDebugRig(t)
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		r.s.tr = tr
		info := ide.ReloadInfo{Reason: ide.ReloadWritable, At: 0x0820}
		for _, w := range []int{640, 900, 1280} {
			r.s.askApplyRefused(info)
			a := r.s.gfx.ask
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(w, 400)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
			stacked, pos, h := r.s.askButtonsLayout(gtx, a, gtx.Dp(28))
			if !stacked {
				if w < 1280 {
					t.Errorf("%s %d: long text not stacked", lang, w)
				}
				continue
			}
			if len(pos) != len(a.buttons) {
				t.Fatalf("%s %d: %d positions for %d buttons", lang, w, len(pos), len(a.buttons))
			}
			for i, p := range pos {
				bw := r.s.askBtnW(gtx, a.buttons[i])
				rc := image.Rect(p.X, p.Y, p.X+bw, p.Y+gtx.Dp(28))
				if rc.Min.X < 0 || rc.Max.X > w || rc.Max.Y > h {
					t.Errorf("%s %d: button %d at %v outside strip %dx%d", lang, w, i, rc, w, h)
				}
			}
			// The strip itself lays out at that height without a panic.
			gtx.Constraints = layout.Exact(image.Pt(w, 400))
			if d := r.s.layoutAsk(gtx); d.Size.Y != h {
				t.Errorf("%s %d: strip height %d, want %d", lang, w, d.Size.Y, h)
			}
			r.s.closeAsk()
		}
	}
}

// "Problems: Tests Only" opens the panel with the filter on, says "No test
// results" when there are none, and a failed build turns the filter off so
// the errors show.
func TestProblemsTestsOnlyCommand(t *testing.T) {
	r := newDebugRig(t)
	r.s.disp.Do(ide.CmdProblemsTestsOnly)
	if !r.s.panel.visible || !r.s.probs.Filtered() {
		t.Fatalf("visible %v filtered %v", r.s.panel.visible, r.s.probs.Filtered())
	}
	if r.s.panelText().EmptyTests != r.s.tr.T("problems_empty_tests") || r.s.panelText().EmptyTests == r.s.panelText().Empty {
		t.Fatal("no separate empty text for the filter")
	}
	r.s.disp.Do(ide.CmdProblemsTestsOnly)
	if r.s.probs.Filtered() {
		t.Fatal("second use must turn the filter off")
	}
}

// The status of a debug stop is worded again after a language switch.
func TestDebugStatusFollowsLanguage(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.s.poll()
	st := r.s.ctl.Status().Debug
	r.s.status = r.s.describeDebug(st)
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	r.s.applyLanguage(pl)
	if got := r.s.status; strings.Contains(got, "Reason:") || got != r.s.describeDebug(st) {
		t.Fatalf("status %q", got)
	}
}

// The Problems header counts the test results, filter or not.
func TestProblemsHeaderCountsTests(t *testing.T) {
	r := newDebugRig(t)
	r.s.probs.Set([]problems.Problem{
		{Severity: toolchain.Info, Tool: "6502 test", Key: "t65_pass"},
		{Severity: toolchain.Info, Tool: "6502 test", Key: "t65_pass"},
		{Severity: toolchain.Error, Tool: "6502 test", Key: "t65_fail"},
		{Severity: toolchain.Error, Tool: "acme"},
	})
	want := r.s.tr.TF("problems_tests_badge", map[string]any{"Pass": 2, "Fail": 1})
	for _, on := range []bool{false, true} {
		if on {
			r.s.probs.SetFilter(isTestProblem)
		}
		if got := r.s.problemCounts(); !strings.Contains(got, want) {
			t.Fatalf("filter %v: %q lacks %q", on, got, want)
		}
	}
}

// A second question waits for the first instead of replacing it.
func TestAskQueuesSecondQuestion(t *testing.T) {
	r := newDebugRig(t)
	var got []string
	mk := func(name string) []askButton {
		return []askButton{{label: name, act: func() { got = append(got, name) }}}
	}
	r.s.ask("one", "", mk("A"), nil)
	r.s.ask("two", "", mk("B"), nil)
	if r.s.gfx.ask.label != "one" {
		t.Fatalf("shown %q", r.s.gfx.ask.label)
	}
	r.s.closeAsk()
	if r.s.gfx.ask == nil || r.s.gfx.ask.label != "two" {
		t.Fatal("the second question did not follow")
	}
	r.s.closeAsk()
	if r.s.gfx.ask != nil {
		t.Fatal("a question is left")
	}
}
