package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/io/semantic"

	"pagezero/internal/tutorial"
)

// clickButton presses the panel button with a label, as the user would.
func (h *harness) clickButton(label string) bool {
	h.t.Helper()
	d, ok := h.find(semantic.Button, label)
	if !ok {
		return false
	}
	c := d.Bounds.Min.Add(d.Bounds.Max).Div(2)
	h.click(c.X, c.Y)
	return true
}

// Walks every tutorial, in both languages, to the end by pressing the Next
// button of the panel, then checks that the finished panel still draws and
// its buttons still work.
func TestTutorialsWalkToTheEndWithNext(t *testing.T) {
	for _, id := range tutorial.IDs() {
		for _, lang := range []string{"en", "pl"} {
			t.Run(id+"/"+lang, func(t *testing.T) {
				h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
				h.s.beginTutorial(id, filepath.Join(t.TempDir(), "tut"))
				r := h.s.tut.run
				if r == nil {
					t.Fatalf("not started: %q", h.s.status)
				}
				h.frame()
				next, back := h.s.tr.T("tut_next"), h.s.tr.T("tut_back")
				for i := 0; !r.Done(); i++ {
					if i > len(r.T.Steps)+2 {
						t.Fatalf("stuck at step %d", r.Step)
					}
					before := r.Step
					if !h.clickButton(next) {
						t.Fatalf("step %d: no %q button", r.Step+1, next)
					}
					if r.Step != before+1 {
						t.Fatalf("step %d: Next moved to %d", before+1, r.Step+1)
					}
				}
				h.frame()
				h.frame()
				if !h.clickButton(back) || r.Done() {
					t.Fatal("Back from the end does not work")
				}
			})
		}
	}
}
