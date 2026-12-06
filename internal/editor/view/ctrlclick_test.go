package view

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func TestCtrlClickIsARightClickWhereEnabled(t *testing.T) {
	h := newHarness(t, "lda $d020\nsta $d021\n")
	h.frame()
	press := func() {
		h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: h.point(1, 6), Modifiers: key.ModCtrl})
		h.frame()
	}
	h.ed.CtrlClickMenu = false
	press()
	if got := contextEvents(h); len(got) != 0 {
		t.Fatalf("Ctrl+click opened a menu where it is off: %+v", got)
	}
	h.ed.CtrlClickMenu = true
	press()
	got := contextEvents(h)
	if len(got) != 1 || got[0].Offset != h.ed.Buf.LineStart(1)+6 {
		t.Fatalf("events %+v", got)
	}
	// A plain click is still a click.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: h.point(0, 2)})
	h.frame()
	if got := contextEvents(h); len(got) != 0 {
		t.Errorf("a plain click: %+v", got)
	}
}
