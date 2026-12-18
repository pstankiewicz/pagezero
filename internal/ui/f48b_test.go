package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

// panelFocusedRig opens two problems (lines 1 and 3) and puts the keyboard in
// the Problems panel on row 2.
func panelFocusedRig(t *testing.T) *harness {
	h := assistHarness(t, "10 poke 1024,300\n20 print\n30 poke 1025,400\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 1 })
	h.s.panel.visible, h.s.panel.focusReq = true, true
	h.frame()
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Fatal("panel not focused")
	}
	h.press(key.NameDownArrow, 0)
	if h.s.probs.Selected() < 0 {
		t.Fatal("no row selected")
	}
	if h.s.probs.Selected() == 0 {
		h.press(key.NameDownArrow, 0)
	}
	return h
}

// Ctrl+. in the Problems panel offers the fixes of the selected row (B32-B1),
// and the keyboard returns to the panel when the menu closes (B32-B2).
func TestPanelQuickFixUsesSelectedRowAndKeepsFocus(t *testing.T) {
	h := panelFocusedRig(t)
	if p, _ := h.s.probs.Current(); p.Line != 3 {
		t.Fatalf("selected row is line %d", p.Line)
	}
	h.press(".", key.ModShortcut)
	pop := h.s.menu.pop
	if pop == nil || len(pop.items) == 0 || pop.items[0].label != "Use 144 (the low byte)" {
		t.Fatalf("menu %+v", pop)
	}
	for _, it := range pop.items {
		if strings.Contains(it.label, "300") {
			t.Fatalf("fix of line 1 offered: %q", it.label)
		}
	}
	before := string(h.s.doc.Buf.Bytes())
	h.press(key.NameEscape, 0)
	if h.s.menu.pop != nil {
		t.Fatal("menu still open")
	}
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Fatal("focus did not return to the panel")
	}
	h.press(key.NameReturn, 0)
	if got := string(h.s.doc.Buf.Bytes()); got != before {
		t.Fatalf("Enter changed the document: %q", got)
	}
}

// After the last toast closes, the keyboard goes back to the panel (B32-P3).
func TestToastCloseReturnsFocusToPanel(t *testing.T) {
	h := panelFocusedRig(t)
	h.s.notify(notice{text: "hello"})
	h.frame()
	h.s.focusToasts()
	h.frame()
	h.frame()
	if h.router.Source().Focused(&h.s.panel) {
		t.Fatal("toasts did not take the keyboard")
	}
	for i := 0; i < 10 && len(h.s.toasts.list) > 0; i++ {
		h.press(key.NameEscape, 0)
	}
	if len(h.s.toasts.list) != 0 {
		t.Fatal("toasts did not close")
	}
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Fatal("focus did not return to the panel")
	}
	before := h.s.probs.Selected()
	h.press(key.NameUpArrow, 0)
	if h.s.probs.Selected() == before {
		t.Fatal("Up did not move the panel selection")
	}
}
