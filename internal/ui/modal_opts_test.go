package ui

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
)

// The choice rows of a question wrap instead of running off the box
// (A13-P4, ux-principles 5.3): at 600 dp and narrower, in both languages,
// every choice button lies inside the box and a row that does not fit takes
// a second line.
func TestModalOptsWrapInsideBox(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 420, 1280} {
			h := flowHarness(t, lang)
			h.size = image.Pt(w, 760)
			h.s.showAnimQuestion()
			h.frame()
			m := h.s.modal
			if m == nil || len(m.opts) == 0 {
				t.Fatal("no question")
			}
			gtx := layout.Context{Metric: h.metric(), Constraints: layout.Exact(h.size)}
			boxW := min(gtx.Dp(unit.Dp(600)), w-2*gtx.Dp(20))
			innerW := boxW - 2*gtx.Dp(16)
			labelW := h.s.modalOptLabelW(gtx, m)
			wrapped := false
			for _, o := range m.opts {
				pl := h.s.modalOptLines(gtx, o, labelW, innerW)
				wrapped = wrapped || pl.rows > 1
				for i, c := range o.choices {
					right := pl.x[i] + h.s.textW(gtx, c, unit.Sp(13)) + 2*gtx.Dp(12)
					if right > innerW {
						t.Errorf("%s %d: %q ends at %d, box inner width %d", lang, w, c, right, innerW)
					}
				}
			}
			if w == 420 && !wrapped {
				t.Errorf("%s %d: nothing wrapped", lang, w)
			}
		}
	}
}

// A message taller than the window scrolls inside the box: the box stays in
// the window and the buttons are reachable.
func TestModalBoxIsCappedToTheWindow(t *testing.T) {
	h := flowHarness(t, "en")
	h.size = image.Pt(700, 320)
	long := ""
	for i := 0; i < 60; i++ {
		long += "a-long-stash-name-number-" + string(rune('a'+i%26)) + " "
	}
	h.s.showModal("Question", long, modalBtn{label: "OK", act: func() {}, def: true})
	for i := 0; i < 3; i++ {
		h.frame()
	}
	box := h.s.toasts.dlgUsed
	if box.Empty() || box.Min.Y < 0 || box.Max.Y > h.size.Y {
		t.Fatalf("box %v in a window of %v", box, h.size)
	}
}

// B40-R1: a message taller than the capped box scrolls by Up, Down, PageUp
// and PageDown too, and a cue says that more text is below.
func TestModalMessageScrollsByKeys(t *testing.T) {
	h := flowHarness(t, "en")
	h.size = image.Pt(700, 320)
	long := ""
	for i := 0; i < 60; i++ {
		long += "a-long-stash-name-number-" + string(rune('a'+i%26)) + " "
	}
	h.s.showModal("Question", long, modalBtn{label: "OK", act: func() {}, def: true})
	for i := 0; i < 3; i++ {
		h.frame()
	}
	m := h.s.modal
	if m.msgTop != 0 {
		t.Fatalf("starts at %d", m.msgTop)
	}
	h.press(key.NameDownArrow, 0)
	h.frame()
	one := m.msgTop
	if one <= 0 {
		t.Fatalf("Down did not scroll: %d", one)
	}
	h.press(key.NamePageDown, 0)
	h.frame()
	if m.msgTop <= one {
		t.Errorf("PageDown scrolled %d after %d", m.msgTop, one)
	}
	h.press(key.NamePageUp, 0)
	h.press(key.NameUpArrow, 0)
	h.frame()
	if m.msgTop != 0 {
		t.Errorf("Up and PageUp left %d", m.msgTop)
	}
	if h.s.modal == nil {
		t.Fatal("a scroll key closed the box")
	}
}
