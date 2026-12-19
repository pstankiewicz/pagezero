package ui

import (
	"image"
	"testing"
)

// B38-R2: in a window 420x400 the toast with an action, a warning or an error
// does not cover the buttons of Settings or the Tools window.
func TestToastClearOfSettingsAndToolsAt400(t *testing.T) {
	kinds := map[string]notice{
		"action":  {kind: toastInfo, text: "Table inserted in the code. Open the Tools menu for more.", acts: []toastAct{{label: "Open Tools", act: func() {}, primary: true}}},
		"warning": {kind: toastWarning, text: "The assembler found 3 warnings in the last build and one of them may change the output.", detail: "main.asm line 12"},
		"error":   {kind: toastError, text: "Ultimate failed: nothing accepted the connection at this address. Check the device.", acts: []toastAct{{label: "Test connection", act: func() {}, primary: true}}},
	}
	for _, dlg := range []string{"settings", "tools"} {
		for _, h400 := range []int{400, 440} {
			for name, n := range kinds {
				h := ringHarness(t)
				h.size = image.Pt(420, h400)
				s := h.s
				s.notify(n)
				if dlg == "settings" {
					s.openSettings()
				} else {
					s.openTools("")
				}
				for range 12 {
					h.frame()
				}
				u := &s.toasts
				box := u.dlgUsed
				if box.Empty() {
					t.Fatalf("%s %s %d: no dialog box", dlg, name, h400)
				}
				if u.hidden || u.rect.Empty() {
					t.Errorf("%s %s %d: the toast is hidden", dlg, name, h400)
					continue
				}
				if u.rect.Overlaps(box) {
					t.Errorf("%s %s %d: toast %v covers the dialog %v", dlg, name, h400, u.rect, box)
				}
				if !(image.Rectangle{Max: h.size}).Eq(u.rect.Union(image.Rectangle{Max: h.size})) {
					t.Errorf("%s %s %d: toast %v leaves the window", dlg, name, h400, u.rect)
				}
			}
		}
	}
}
