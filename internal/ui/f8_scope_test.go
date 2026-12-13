package ui

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
)

// F8 is Next Problem (VS Code) or Step Over (JetBrains) in the code, and
// steps through the marked cells in an FLI editor. Each wins only in its own
// focus: the graphics editor takes the key while it has the focus, and the
// code editor keeps the command.
func TestF8WinsOnlyInItsFocus(t *testing.T) {
	for _, c := range []struct {
		preset string
		cmd    ide.Command
	}{{ide.PresetVSCode, ide.CmdNextProblem}, {ide.PresetJetBrains, ide.CmdStepOver}} {
		t.Run(c.preset, func(t *testing.T) {
			h, _ := gfxExportWindow(t)
			s := h.s
			km, _ := ide.PresetFor(c.preset, false)
			s.keymap = km
			s.setFilters()
			hits := 0
			s.disp.On(c.cmd, func() { hits++ })

			// A code tab has the focus: the command runs.
			s.ed.SetCaret(0)
			h.press(key.NameF8, 0)
			if hits != 1 {
				t.Fatalf("%s: F8 in the code ran the command %d times, want 1", c.preset, hits)
			}

			// An FLI picture with marked cells has the focus: the marks
			// step, the command does not run.
			img := make([]uint8, 320*200)
			for _, y := range []int{100, 20, 150} {
				for i := 0; i < 8; i++ {
					img[y*320+40+i] = uint8(i)
				}
			}
			ed, bad, err := gfxed.NewFromColours(s.tr, gfxed.TargetAFLI, img)
			if err != nil || len(bad) < 2 {
				t.Fatalf("%v, %d marks", err, len(bad))
			}
			s.addGfx(ed)
			h.frame()
			h.frame()
			before := ed.Status()
			h.press(key.NameF8, 0)
			if hits != 1 {
				t.Fatalf("%s: F8 in the FLI editor also ran the command (%d)", c.preset, hits)
			}
			if ed.Status() == before {
				t.Fatalf("%s: F8 in the FLI editor did not step the marks", c.preset)
			}

			// Back in the code, the command wins again.
			s.show(s.cur)
			s.focus = true
			h.frame()
			h.frame()
			h.press(key.NameF8, 0)
			if hits != 2 {
				t.Fatalf("%s: F8 back in the code ran the command %d times, want 2", c.preset, hits)
			}
		})
	}
}
