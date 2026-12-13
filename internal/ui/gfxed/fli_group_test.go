package gfxed

import (
	"image"
	"testing"
)

// The FLI switches (Editor view, Bug columns) form one framed group like the
// frame buttons do, and a switch that is on is the filled part.
func TestFLISwitchesAreOneSegmentedGroup(t *testing.T) {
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
	if ed.kind != cSeg || bug.kind != cSeg || ed.seg != bug.seg {
		t.Fatalf("not one group: %v/%d %v/%d", ed.kind, ed.seg, bug.kind, bug.seg)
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
