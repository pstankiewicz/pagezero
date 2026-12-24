package ui

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func npShownIDs(s *state) []string {
	var out []string
	for _, i := range s.npShownList() {
		out = append(out, s.np.list[i].ID)
	}
	return out
}

func TestNewProjectFilterMatchesNameMachineAndTool(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if len(npShownIDs(s)) != len(s.np.list) {
		t.Fatal("an empty filter hides templates")
	}
	for text, want := range map[string]string{"PROG8": "prog8", "commander": "x16-asm", "cc65": "c-cc65", "vic-20": "vic20-asm", "SPIRAL": "logo"} {
		s.np.flt.SetText(text)
		found := false
		for _, id := range npShownIDs(s) {
			found = found || id == want
		}
		if !found || len(npShownIDs(s)) >= len(s.np.list) {
			t.Fatalf("filter %q shows %v, want it to hold %q", text, npShownIDs(s), want)
		}
	}
	s.np.flt.SetText("zzzz")
	if len(npShownIDs(s)) != 0 || len(s.npVisualRows()) != 0 {
		t.Fatal("nonsense filter shows rows")
	}
}

func TestNewProjectFilterKeysAndSelection(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	// Tab from the name puts the keyboard on the filter; typing filters and
	// moves the selection to the first match when the old one drops out.
	h.press(key.NameTab, 0)
	h.frame()
	if !h.gtxNow().Focused(&s.np.flt) {
		t.Fatal("the filter does not have the keyboard")
	}
	h.typeText("c128")
	if got := npShownIDs(s); len(got) != 2 || s.np.list[s.np.sel].ID != got[0] {
		t.Fatalf("shown %v, selected %q", got, s.np.list[s.np.sel].ID)
	}
	h.press(key.NameDownArrow, 0)
	if s.np.list[s.np.sel].ID != "c128-asm" || !h.gtxNow().Focused(&s.np.flt) {
		t.Fatalf("Down: selected %q", s.np.list[s.np.sel].ID)
	}
	h.press(key.NameDownArrow, 0)
	if s.np.list[s.np.sel].ID != "c128-asm" {
		t.Fatalf("Down at the end: selected %q", s.np.list[s.np.sel].ID)
	}
	// Escape clears the text first, then closes the dialog.
	h.press(key.NameEscape, 0)
	if !s.np.open || s.np.flt.Text() != "" || len(npShownIDs(s)) != len(s.np.list) {
		t.Fatalf("Escape: open %v text %q", s.np.open, s.np.flt.Text())
	}
	if s.np.list[s.np.sel].ID != "c128-asm" {
		t.Fatalf("selection lost: %q", s.np.list[s.np.sel].ID)
	}
	h.press(key.NameEscape, 0)
	if s.np.open {
		t.Fatal("second Escape did not close the dialog")
	}
}

func TestNewProjectFilterNoMatchAndNameKeepsKeys(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	// In the name field the letters go to the name, not the filter.
	h.typeText("demo")
	if s.np.ed.Text() != "demo" || s.np.flt.Text() != "" {
		t.Fatalf("name %q filter %q", s.np.ed.Text(), s.np.flt.Text())
	}
	s.np.flt.SetText("nothing like it")
	h.frame()
	if len(s.npVisualRows()) != 0 {
		t.Fatal("rows for no match")
	}
	// Create refuses while the chosen template is hidden.
	s.createProject()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("create with no match: open %v err %q", s.np.open, s.np.err)
	}
	s.npClearFilter()
	h.frame()
	if len(s.npVisualRows()) == 0 || s.np.err != "" {
		t.Fatal("clearing did not bring the list back")
	}
}
