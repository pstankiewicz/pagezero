package ui

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
)

func exHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, "", nil)
	if h.s.sess == nil {
		t.Skip("no session in the harness")
	}
	return h
}

func (h *harness) clickSem(class semantic.ClassOp, label string) {
	h.t.Helper()
	d, ok := h.find(class, label)
	if !ok {
		h.t.Fatalf("no %q on screen", label)
	}
	c := d.Bounds.Min.Add(d.Bounds.Max).Div(2)
	h.click(c.X, c.Y)
}

// The filters are lists that open under their buttons, not buttons that
// cycle; a pick filters the examples and is kept in the session.
func TestExamplesFilterDropdowns(t *testing.T) {
	h := exHarness(t)
	s := h.s
	s.openExamples()
	h.frame()
	h.frame()
	all := len(s.exw.shown)
	h.clickSem(semantic.Button, "Machine: all")
	if !s.exw.ddOn || s.exw.dd != 0 {
		t.Fatal("the machine list did not open")
	}
	if s.exw.mach != 0 {
		t.Fatal("a click on the button changed the filter, as the old cycling button did")
	}
	want := s.exw.machines[len(s.exw.machines)-1]
	h.clickSem(semantic.RadioButton, want)
	if s.exw.ddOn || s.exw.mach != len(s.exw.machines)-1 {
		t.Fatalf("pick: open=%v mach=%d", s.exw.ddOn, s.exw.mach)
	}
	if len(s.exw.shown) == 0 || len(s.exw.shown) > all {
		t.Fatalf("shown %d of %d", len(s.exw.shown), all)
	}
	if s.sess.ExamplesMachine != want {
		t.Fatalf("session machine %q, want %q", s.sess.ExamplesMachine, want)
	}
	// Keyboard: Alt+L opens the language list, Down and Enter pick, Escape closes.
	h.press("L", key.ModAlt)
	if !s.exw.ddOn || s.exw.dd != 1 {
		t.Fatal("Alt+L did not open the language list")
	}
	h.press(key.NameEscape, 0)
	if s.exw.ddOn || !s.exw.open {
		t.Fatalf("Escape: list open=%v window open=%v", s.exw.ddOn, s.exw.open)
	}
}

// A new run of the window starts with the filters and the example of the
// session; a value that does not exist any more is ignored.
func TestExamplesRestoredFromSession(t *testing.T) {
	h := exHarness(t)
	s := h.s
	s.openExamples()
	if len(s.exw.shown) < 2 {
		t.Skip("needs two examples")
	}
	id := s.exw.shown[1].ID
	m := s.exw.shown[1].Machine
	s.closeExamples()
	// A fresh window state, as after a restart, with the saved session.
	s.sess.ExamplesMachine, s.sess.ExamplesSelected = m, id
	s.exw = exWin{}
	s.openExamples()
	if s.exw.machines[s.exw.mach] != m {
		t.Fatalf("machine %q, want %q", s.exw.machines[s.exw.mach], m)
	}
	if s.exw.shown[s.exw.sel].ID != id {
		t.Fatalf("selected %q, want %q", s.exw.shown[s.exw.sel].ID, id)
	}
	s.closeExamples()
	s.sess.ExamplesLanguage = "no-such-language"
	s.exw = exWin{}
	s.openExamples()
	if s.exw.lang != 0 {
		t.Fatal("an unknown value was taken")
	}
}

// The window says in one line that Run works on a temporary copy.
func TestExamplesTempCopyNotice(t *testing.T) {
	h := exHarness(t)
	h.size.X = 1100
	h.s.openExamples()
	h.frame()
	if h.s.tr.T("examples_temp_note") == "examples_temp_note" {
		t.Fatal("the notice has no text")
	}
}
