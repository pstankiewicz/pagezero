package ui

import (
	"image"
	"testing"
)

// V60C-R4: the Graphics tab's settings are buttons; each one has a tooltip
// that says what a click does.
func TestGraphicsTabSettingsHaveTooltips(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.dbg.tab = tabGfx
	r.frame()
	r.frame()
	d := r.s.dbg
	if len(d.btnRects) < 5 {
		t.Fatalf("expected the setting buttons, got %d", len(d.btnRects))
	}
	for _, b := range d.btnRects[len(d.btnRects)-5:] {
		d.mouse = b.Min.Add(image.Pt(3, 3))
		r.frame()
		if d.tipRect != b {
			t.Errorf("no tooltip on %v: tip %v", b, d.tipRect)
		}
	}
}
