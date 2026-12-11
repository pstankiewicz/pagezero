package ui

import (
	"image"
	"testing"

	"gioui.org/io/key"
)

// TestNewProjectFitsTheWindow checks that the dialog stays inside the window
// at small and large sizes in both languages, that its buttons are whole and
// do not overlap, and that the keyboard scrolls the chosen template into view.
func TestNewProjectFitsTheWindow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, size := range []image.Point{{800, 600}, {1280, 800}} {
			h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
			h.size = size
			s := h.s
			s.openNewProject()
			h.frame()
			h.frame()
			np := &s.np
			win := image.Rectangle{Max: size}
			check := func(what string) {
				t.Helper()
				for n, r := range map[string]image.Rectangle{"box": np.boxR, "create": np.createR, "cancel": np.cancelR} {
					if r.Empty() || !r.In(win) {
						t.Errorf("%s %s %v %s: %s %v is not inside the window", lang, what, size, n, n, r)
					}
				}
				if np.createR.Overlaps(np.cancelR) {
					t.Errorf("%s %v %s: the buttons overlap", lang, size, what)
				}
				if !np.createR.In(np.boxR) || !np.cancelR.In(np.boxR) {
					t.Errorf("%s %v %s: a button is outside the dialog", lang, size, what)
				}
				for i, vr := range s.npVisualRows() {
					if vr.idx == np.sel && (i*np.rowH < np.top || (i+1)*np.rowH > np.top+np.listH) {
						t.Errorf("%s %v %s: the chosen row %d is out of view (top %d, list %d)", lang, size, what, i, np.top, np.listH)
					}
				}
			}
			check("open")
			for _, k := range []key.Name{key.NameEnd, key.NamePageUp, key.NameUpArrow, key.NameDownArrow, key.NameHome} {
				before := np.sel
				mods := key.Modifiers(0)
				if k == key.NameEnd || k == key.NameHome {
					mods = key.ModShortcut
				}
				h.press(k, mods)
				if np.sel == before && k != key.NameUpArrow && k != key.NameHome {
					t.Errorf("%s %v: %s did not move the selection", lang, size, k)
				}
				check(string(k))
			}
			// Walk to the last template with Down: the list scrolls along.
			for range np.list {
				h.press(key.NameDownArrow, 0)
			}
			if np.sel != len(np.list)-1 {
				t.Errorf("%s %v: the selection stops at %d", lang, size, np.sel)
			}
			check("down")
		}
	}
}
