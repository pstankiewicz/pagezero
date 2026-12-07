package ui

import (
	"image"
	"os"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/tutorial"
)

// TestFirstTutorialScreenshots renders the first-project tutorial at the
// step that asks for the code and at the step with the sprite editor open,
// from synthetic data, in both languages. It runs only with PZ_SHOTS=<dir>.
func TestFirstTutorialScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	for _, lang := range []string{"en", "pl"} {
		h, _ := beginFirst(t, lang)
		h.size = image.Pt(1280, 720)
		s := h.s
		r := s.tut.run
		h.frame()
		h.shot(t, dir, "tutorial-first-1-"+lang+".png")
		for r.Cur().Goal.Kind != tutorial.GoalText {
			r.Next(s.tutFacts())
		}
		s.tutInsertSolution()
		s.tutPoll(s.ctl.Status())
		s.tutInsertSolution()
		s.tutPoll(s.ctl.Status())
		h.frame()
		h.at("!binary")
		s.editAtCaret()
		tab := s.curGfx()
		if tab == nil {
			t.Fatalf("no sprite editor: %q", s.status)
		}
		ss := tab.ed.Model().(*gfx.SpriteSet)
		for y := 3; y < 18; y++ {
			for x := 6; x < 18; x++ {
				if dx, dy := x-12, y-10; dx*dx+dy*dy > 20 && dx*dx+dy*dy < 40 {
					_ = tab.ed.Edit(func() error { return ss.Sprite(0).Set(x, y, 1) })
				}
			}
		}
		s.tutPoll(s.ctl.Status())
		h.frame()
		h.shot(t, dir, "tutorial-first-2-"+lang+".png")
	}
}
