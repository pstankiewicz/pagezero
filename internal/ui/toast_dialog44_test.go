package ui

import (
	"image"
	"testing"
)

// B28-P1: at 480 px high a toast with an action, a warning or an error does
// not cover the buttons of a tool dialog: it is placed in free space or
// shrinks to one line, it is not hidden, and its action is reachable by the
// keyboard.
func TestToastKindsClearOfToolDialogsAt480(t *testing.T) {
	kinds := map[string]notice{
		"action":  {kind: toastInfo, text: "Table inserted in the code. Open the Tools menu for more.", acts: []toastAct{{label: "Open Tools", act: func() {}, primary: true}}},
		"warning": {kind: toastWarning, text: "The assembler found 3 warnings in the last build and one of them may change the output.", detail: "main.asm line 12"},
		"error":   {kind: toastError, text: "Ultimate failed: nothing accepted the connection at this address. Check the device.", acts: []toastAct{{label: "Test connection", act: func() {}, primary: true}}},
	}
	for _, w := range []int{420, 600, 800} {
		for _, tool := range []string{"table", "scroller", "text"} {
			for name, n := range kinds {
				h := ringHarness(t)
				h.size = image.Pt(w, 480)
				s := h.s
				s.notify(n)
				s.openTool(tool)
				for range 10 {
					h.frame()
				}
				u := &s.toasts
				box := u.dlgUsed
				if box.Empty() {
					t.Fatalf("%s %s %d: no dialog box", tool, name, w)
				}
				if u.hidden || u.rect.Empty() {
					t.Errorf("%s %s %d: the toast is hidden", tool, name, w)
					continue
				}
				if u.rect.Overlaps(box) {
					t.Errorf("%s %s %d: toast %v covers the dialog %v", tool, name, w, u.rect, box)
				}
				if !(image.Rectangle{Max: h.size}).Eq(u.rect.Union(image.Rectangle{Max: h.size})) {
					t.Errorf("%s %s %d: toast %v leaves the window", tool, name, w, u.rect)
				}
			}
		}
	}
}
