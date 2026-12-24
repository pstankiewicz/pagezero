package ui

import (
	"image"
	"os"
	"strings"
	"testing"

	"gioui.org/layout"
)

// Git below the Problems panel at 600x700 with the debug dock open: the
// Problems panel's room is kept back, so it never covers the Git panel's text.
// With too little room left Git closes and says why (B20-P2).
func TestGitPanelClearOfProblemsPanel(t *testing.T) {
	r := newDockRig(t, image.Pt(600, 700))
	s := r.s
	s.panel.visible = true
	s.gp.visible, s.gp.state = true, gpsUntrusted
	s.gp.dirty = false
	s.gp.root = "/demo"
	r.frame()
	r.frame()
	if dir := os.Getenv("PZ_SHOTS"); dir != "" {
		r.shot(t, dir, "f36b-git-problems.png")
	}
	if s.gp.visible {
		t.Error("Git stayed open with no room for it")
	}
	if !strings.Contains(s.status, s.tr.TF("status_panel_no_room", map[string]any{"Starved": s.tr.T("panel_name_git")})) {
		t.Errorf("status %q", s.status)
	}
}

// capPanels keeps room for a strip drawn after the capped ones.
func TestCapPanelsReserve(t *testing.T) {
	h := quietHarness(t)
	gtx := h.gtxNow()
	_, capped, settle := capPanels(400, 100, 150, nil, nil)
	gtx.Constraints.Max = image.Pt(300, 400)
	var got int
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, capped(cappedPanel{name: "x", close: func() {}, draw: func(g layout.Context) layout.Dimensions {
		got = g.Constraints.Max.Y
		return layout.Dimensions{Size: image.Pt(300, got)}
	}}))
	if want := 400 - 100 - 150; got != want {
		t.Errorf("a capped panel gets %d px, want %d", got, want)
	}
	if old, starved, changed := settle(); old != nil || starved != nil || changed {
		t.Errorf("settle %v %v %v with the panel drawn", old, starved, changed)
	}
}
