package ui

import (
	"image"
	"testing"
)

// In a window 480 px high the toast stack stays clear of the tool dialogs
// and the Table dialog keeps a preview line (audit 27 B27-N3).
func TestToastClearOfToolDialogsAtSmallHeight(t *testing.T) {
	for _, kind := range []string{"table", "text", "scroller", "gradient", "calc"} {
		h := ringHarness(t)
		h.size = image.Pt(600, 480)
		s := h.s
		s.notify(notice{kind: toastInfo, text: s.tr.TF("guide_next_code", map[string]any{"Help": "F1"}), sticky: true, hint: "x", acts: []toastAct{{label: "Never", act: func() {}}}})
		s.openTool(kind)
		for range 8 {
			h.frame()
		}
		box, tr := s.toasts.dlgUsed, s.toasts.rect
		if box.Empty() {
			t.Fatalf("%s: no dialog box", kind)
		}
		if tr.Overlaps(box) {
			t.Errorf("%s: toast %v covers the dialog %v", kind, tr, box)
		}
		if box.Max.Y > 480 {
			t.Errorf("%s: dialog %v leaves the window", kind, box)
		}
		// With no hint toast under the dialog (R7 holds it back), the note may
		// fit clear of the box instead of waiting.
		if !s.toasts.hidden && tr.Empty() {
			t.Errorf("%s: the plain note does not wait", kind)
		}
		if kind == "table" && s.td != nil && len(s.td.out) > 0 && s.td.shown < 1 {
			t.Errorf("table preview lines shown: %d", s.td.shown)
		}
	}
}
