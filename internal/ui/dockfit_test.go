package ui

import (
	"image"
	"os"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"pagezero/internal/debugger"
)

// A11-P3 and A10-P1: the hints of the profiler, coverage, timeline and VIC
// tabs, and the profiler's counting status, are wrapped by their measured
// width, so no drawn text line is wider than the dock (it would end in an
// ellipsis). With PZ_SHOTS=<dir> the tabs are also written as screenshots.
func TestDockHintsFitMeasured(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir != "" {
		dir = showcaseDir(t)
	}
	tabs := []struct {
		tab  dockTab
		name string
	}{{tabProfile, "profiler"}, {tabCoverage, "coverage"}, {tabTimeline, "timeline"}, {tabVIC, "vic"}}
	for _, lang := range []string{"en", "pl"} {
		t.Run(lang, func(t *testing.T) {
			r := newUXBarRig(t, lang)
			s := r.s
			s.setGuide(false, false)
			r.settle(3)
			r.startDebugging()
			r.fake.StopAt(0x085E, debugger.ReasonBreakpoint, "src/main.asm", 12)
			r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
			for _, w := range []int{1280, 600, 420} {
				r.size = image.Pt(w, 700)
				for _, tb := range tabs {
					var drawn []string
					textSpy = func(x string) { drawn = append(drawn, x) }
					s.dbg.tab = tb.tab
					s.refreshDebug()
					r.settle(4)
					textSpy = nil
					gtx := layout.Context{Metric: r.metric()}
					width := r.size.X - s.mainOrg.X
					long := 0
					for _, x := range drawn {
						if len(x) <= 40 || !strings.Contains(x, " ") {
							continue
						}
						long++
						if got := s.monoW(gtx, x, unit.Sp(12)); got > width {
							t.Errorf("%dpx %s: line is %d px wide, the dock %d: %q", w, tb.name, got, width, x)
						}
					}
					// A button that runs past the right edge is cut off.
					for _, b := range s.dbg.btnRects {
						if b.Max.X > width {
							t.Errorf("%dpx %s: button %v is cut off by the dock edge at %d", w, tb.name, b, width)
						}
					}
					if long == 0 {
						t.Errorf("%dpx %s: no hint drawn", w, tb.name)
					}
					if dir != "" {
						r.shot(t, dir, "dockfit-"+lang+"-"+itoa(w)+"-"+tb.name+".png")
					}
				}
			}
		})
	}
}
