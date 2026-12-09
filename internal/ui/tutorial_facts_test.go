package ui

import (
	"slices"
	"testing"

	"pagezero/internal/tutorial"
)

// The facts a tutorial looks at follow the views and the help panel.
func TestTutorialFactsViewsAndHelpCell(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tlda #1\n\tsta $d020\n"}, "main.asm")
	s := h.s
	f := s.tutFacts()
	if len(f.Views) != 0 || f.HelpCellOK {
		t.Fatalf("facts of a quiet window: %+v", f)
	}
	// F1 on a register opens its page: the cell is known.
	h.at("$d020")
	s.helpSymbol()
	f = s.tutFacts()
	if !f.HelpCellOK || f.HelpCell != 0xD020 || !slices.Contains(f.Views, tutorial.ViewHelp) {
		t.Fatalf("help cell: %+v", f)
	}
	// Another page in the panel is no cell; a hidden panel shows none.
	s.showHelp("x", "text")
	if f = s.tutFacts(); f.HelpCellOK {
		t.Fatal("a page that is no cell counted")
	}
	h.at("$d020")
	s.helpSymbol()
	s.help.visible = false
	if f = s.tutFacts(); f.HelpCellOK {
		t.Fatal("a hidden panel counted")
	}
	// No frame is drawn after this: the panels have nothing to show.
	s.prev.visible, s.mm.visible = true, true
	f = s.tutFacts()
	if !slices.Contains(f.Views, tutorial.ViewPreview) || !slices.Contains(f.Views, tutorial.ViewMemMap) {
		t.Fatalf("views: %v", f.Views)
	}
}

// The panel names of the dock include the tabs the new tutorials ask for.
func TestTutorialPanelNames(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\trts\n"}, "main.asm")
	s := h.s
	s.dbg = newDebugUI()
	for tab, want := range map[dockTab]string{tabMemory: "memory", tabWatch: "watch", tabHeat: "heat", tabDisasm: "disasm",
		tabGfx: "gfx", tabProfile: "profile", tabTimeline: "timeline"} {
		s.dbg.tab = tab
		if got := s.tutPanel(); got != want {
			t.Errorf("tab %d: %q, want %q", tab, got, want)
		}
	}
}
