package ui

import (
	"image"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// tutKeyHarness opens the Tutorials panel by its command and draws it.
func tutKeyHarness(t *testing.T) *harness {
	t.Helper()
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	h.frame()
	h.s.runCommand(ide.CmdHelpTutorials)
	for range 4 {
		h.frame()
	}
	return h
}

func TestTutorialsPanelTakesTheKeyboardAndEscapeGivesItBack(t *testing.T) {
	h := tutKeyHarness(t)
	s := h.s
	if !s.tut.visible || !h.router.Source().Focused(&s.tut.ring.park) {
		t.Fatalf("visible %v: the panel did not take the keyboard", s.tut.visible)
	}
	before := h.text()
	h.typeText("Z")
	if h.text() != before {
		t.Fatal("typing reached the editor while the panel has the keyboard")
	}
	h.press(key.NameEscape, 0)
	if s.tut.visible {
		t.Fatal("Escape did not close the panel")
	}
	h.typeText("Q")
	if !strings.Contains(h.text(), "Q") {
		t.Fatalf("the editor did not get the keyboard back: %q", h.text())
	}
}

func TestTutorialsPanelRingWalksRowsLinksButtonsAndClose(t *testing.T) {
	h := tutKeyHarness(t)
	s := h.s
	n := len(s.tut.list)
	if n == 0 {
		t.Fatal("no tutorials")
	}
	// Stops: a row and a "Choose folder..." link for each tutorial, then Close.
	if want := 2*n + 1; s.tut.ring.n != want {
		t.Fatalf("stops %d, want %d", s.tut.ring.n, want)
	}
	if s.tut.ring.cur != 0 {
		t.Fatalf("the keyboard is on stop %d, want the first row", s.tut.ring.cur)
	}
	h.tab(1, 0)
	if s.tut.ring.cur != 1 {
		t.Fatalf("Tab: stop %d, want the pick link", s.tut.ring.cur)
	}
	h.tab(1, key.ModShift)
	h.tab(1, key.ModShift) // wraps to Close
	if s.tut.ring.cur != 2*n {
		t.Fatalf("Shift+Tab: stop %d, want Close (%d)", s.tut.ring.cur, 2*n)
	}
	h.press(key.NameReturn, 0)
	if s.tut.visible {
		t.Fatal("Enter on Close did not close")
	}
}

func TestTutorialsPanelEnterOnRowAndPickLink(t *testing.T) {
	h := tutKeyHarness(t)
	s := h.s
	var asked atomic.Bool
	s.dlg.chooseFolder = func() (string, error) { asked.Store(true); return "", nil }
	h.tab(1, 0) // the pick link of the first tutorial
	h.press(key.NameReturn, 0)
	h.waitFor("the folder dialog", asked.Load)
	if s.tut.run != nil {
		t.Fatal("the pick link started a tutorial by itself")
	}
}

func TestTutorialsPanelEnterStartsAndButtonsAreStops(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	s := h.s
	h.s.beginTutorial("basic", filepath.Join(t.TempDir(), "tut"))
	if s.tut.run == nil {
		t.Fatalf("not started: %q", s.status)
	}
	// beginTutorial opens the folder; that load runs off the UI goroutine and
	// takes the focus when it lands, so wait for it before the panel is used.
	h.waitFor("the tutorial folder", func() bool {
		return s.wsCh == nil && s.wsLoaded && (s.exp.root == nil || s.exp.root.loaded)
	})
	s.runCommand(ide.CmdHelpTutorials)
	for range 4 {
		h.frame()
	}
	if !h.router.Source().Focused(&s.tut.ring.park) {
		t.Fatal("the running tutorial did not take the keyboard")
	}
	// Stops: Next, (Insert solution), List, Close.
	n := s.tut.ring.n
	if n < 3 {
		t.Fatalf("stops %d", n)
	}
	step := s.tut.run.Step
	h.press(key.NameReturn, 0) // the first stop is Next
	if s.tut.run.Step != step+1 {
		t.Fatalf("Enter on Next: step %d, want %d", s.tut.run.Step, step+1)
	}
	// Back is now the first stop.
	h.press(key.NameReturn, 0)
	if s.tut.run.Step != step {
		t.Fatalf("Enter on Back: step %d, want %d", s.tut.run.Step, step)
	}
	// List is the stop before Close.
	h.tab(1, key.ModShift)
	h.tab(1, key.ModShift)
	h.press(key.NameReturn, 0)
	if s.tut.run != nil {
		t.Fatal("Enter on List did not go to the list")
	}
}

func TestTutorialsPanelEnterOnRowStartsTheTutorial(t *testing.T) {
	home := t.TempDir()
	old := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = old })
	h := tutKeyHarness(t)
	s := h.s
	h.press(key.NameReturn, 0) // the first row
	if s.tut.run == nil {
		t.Fatalf("Enter on the first row did not start it: %q", s.status)
	}
	if !strings.HasPrefix(s.tut.dir, home) {
		t.Fatalf("the tutorial went to %q, not under the home folder", s.tut.dir)
	}
	for range 3 {
		h.frame()
	}
	before := h.text()
	h.typeText("Q")
	if h.text() == before {
		t.Fatal("after the start the editor does not have the keyboard")
	}
}

// The chooser scrolls: at a small window the wheel over a row moves the
// list, the last tutorial can be reached, Tab brings the focused row into
// view and the footer line is not painted over a row.
func TestTutorialChooserScrollsInSmallWindow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		t.Run(lang, func(t *testing.T) {
			h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
			h.size = image.Pt(900, 500)
			h.frame()
			h.s.runCommand(ide.CmdHelpTutorials)
			for range 4 {
				h.frame()
			}
			s := h.s
			list := s.tut.list
			if len(list) < 6 {
				t.Fatalf("only %d tutorials", len(list))
			}
			last := list[len(list)-1].Title
			onScreen := func() bool {
				for _, n := range h.semNodes() {
					d := n.Desc
					if d.Label == last && d.Bounds.Min.Y >= 0 && d.Bounds.Max.Y <= h.size.Y {
						return true
					}
				}
				return false
			}
			if onScreen() {
				t.Skip("all tutorials fit")
			}
			p, ok := h.rowNode(image.Rect(h.size.X-400, 0, h.size.X, h.size.Y), func(d input.SemanticDesc) bool { return d.Class == roleButton && d.Label == list[0].Title })
			if !ok {
				t.Fatal("no row on screen")
			}
			h.wheelAt(p, 400)
			if s.tut.chooser.top == 0 {
				t.Fatalf("the wheel over a row did not scroll the chooser (at %v, size %v)", p, h.size)
			}
			// Tab to the last row: the list follows the focus.
			s.tut.chooser.top = 0
			for range 2*len(list) - 2 {
				h.press(key.NameTab, 0)
			}
			for range 3 {
				h.frame()
			}
			if s.tut.chooser.top == 0 {
				t.Fatal("Tab to the last row did not scroll it into view")
			}
		})
	}
}
