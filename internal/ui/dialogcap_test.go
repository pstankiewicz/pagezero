package ui

import (
	"image"
	"testing"

	"pagezero/internal/i18n"
)

// B40-P3: the Tools and the Settings boxes stay inside the window, as the
// question box does, in low and narrow windows, in both languages, with and
// without a toast. Where a toast fits beside or above the box it stays clear.
func TestToolsAndSettingsAreCappedToTheWindow(t *testing.T) {
	sizes := []image.Point{{420, 300}, {480, 260}, {600, 220}, {420, 360}}
	for _, lang := range []string{"en", "pl"} {
		for _, dlg := range []string{"settings", "tools"} {
			for _, size := range sizes {
				for _, toast := range []bool{false, true} {
					h := ringHarness(t)
					tr, err := i18n.New(lang)
					if err != nil {
						t.Fatal(err)
					}
					h.s.tr = tr
					h.size = size
					s := h.s
					if toast {
						s.notify(notice{kind: toastError, text: "Ultimate failed: nothing accepted the connection at this address. Check the device.", acts: []toastAct{{label: "Test connection", act: func() {}, primary: true}}})
					}
					if dlg == "settings" {
						s.openSettings()
					} else {
						s.openTools("")
						for i := 0; i < 12; i++ {
							s.xt.log.Write([]byte("a line of the log of a tool\n"))
						}
					}
					for range 12 {
						h.frame()
					}
					u := &s.toasts
					box := u.dlgUsed
					name := lang + " " + dlg + " " + size.String()
					if toast {
						name += " toast"
					}
					if box.Empty() {
						t.Fatalf("%s: no box", name)
					}
					if box.Min.Y < 0 || box.Max.Y > size.Y || box.Min.X < 0 || box.Max.X > size.X {
						t.Errorf("%s: box %v leaves the window", name, box)
					}
					if toast && !u.rect.Empty() && u.rect.Overlaps(box) && size.Y >= 360 {
						t.Errorf("%s: toast %v covers the box %v", name, u.rect, box)
					}
				}
			}
		}
	}
}
