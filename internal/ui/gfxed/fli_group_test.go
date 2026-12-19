package gfxed

import (
	"image"
	"testing"
)

// The FLI switches (Editor view, Bug columns) are framed switches (each wraps on its
// own in a narrow panel, A17-P1), and a switch that is on is the filled part.
func TestFLISwitchesAreFramedAndFilled(t *testing.T) {
	h := chromeHarness(t, "ifli", image.Pt(1200, 800))
	cs := h.ed.fliCtls(nil)
	var ed, bug *ctl
	for i := range cs {
		switch cs[i].id {
		case "fedv":
			ed = &cs[i]
		case "fbug":
			bug = &cs[i]
		}
	}
	if ed == nil || bug == nil {
		t.Fatal("switches missing")
	}
	if ed.kind != cSeg || bug.kind != cSeg {
		t.Fatalf("not framed switches: %v %v", ed.kind, bug.kind)
	}
	if ed.on || !bug.on {
		t.Fatalf("default state: editor view %v, bug columns %v", ed.on, bug.on)
	}
	h.ed.SetEditorView(true)
	for _, c := range h.ed.fliCtls(nil) {
		if c.id == "fedv" && !c.on {
			t.Fatal("editor view not filled after it was turned on")
		}
	}
}
