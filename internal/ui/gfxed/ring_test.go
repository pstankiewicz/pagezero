package gfxed

import (
	"image"
	"testing"

	"gioui.org/io/key"
)

// Tab walks the chrome controls, Enter presses one, Escape leaves the ring
// (audit 27 B27-N2).
func TestChromeRingTabAndEnter(t *testing.T) {
	h := newCharsetHarness(t, true)
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1)))
	h.key("1", 0) // slot 1 (background)
	if len(h.ed.ringList) == 0 {
		t.Fatal("no controls in the ring")
	}
	if h.ed.ring != -1 {
		t.Fatalf("ring %d before Tab", h.ed.ring)
	}
	h.key(key.NameTab, 0)
	if h.ed.ring != 0 {
		t.Fatalf("ring %d after Tab", h.ed.ring)
	}
	h.key(key.NameTab, key.ModShift)
	if h.ed.ring != -1 {
		t.Fatalf("ring %d after Shift+Tab", h.ed.ring)
	}
	// Walk to the first colour swatch and press it: the slot takes the colour.
	want := -1
	for i := 0; i < len(h.ed.ringList)+1 && want < 0; i++ {
		if c := h.ed.ringList[max(h.ed.ring, 0)]; h.ed.ring >= 0 && c.kind == cSwatch {
			h.key(key.NameRightArrow, 0) // inside the group of the swatches
		} else {
			h.key(key.NameTab, 0)
		}
		if c := h.ed.ringList[h.ed.ring]; c.kind == cSwatch && c.colour == 5 {
			want = 5
		}
	}
	if want < 0 {
		t.Fatal("no swatch reached by Tab")
	}
	h.key(key.NameReturn, 0)
	if got := h.ed.slotGet(h.ed.currentTarget()); got != 5 {
		t.Errorf("slot colour %d after Enter on swatch 5", got)
	}
	h.key(key.NameEscape, 0)
	if h.ed.ring != -1 {
		t.Errorf("ring %d after Escape", h.ed.ring)
	}
}

// The commands behind the shift buttons, the colour step and the
// multicolour switch work without the mouse.
func TestChromeCommandsStepColourAndMulti(t *testing.T) {
	h := newCharsetHarness(t, false)
	before := h.ed.slotGet(h.ed.currentTarget())
	h.ed.StepColour(1)
	if got := h.ed.slotGet(h.ed.currentTarget()); got != (before+1)%16 {
		t.Errorf("colour %d after +1 from %d", got, before)
	}
	h.ed.StepColour(-2)
	if got := h.ed.slotGet(h.ed.currentTarget()); got != ((before-1)%16+16)%16 {
		t.Errorf("colour %d after -2", got)
	}
	m := h.ed.cs.Multi()
	if !h.ed.ToggleMulti() || h.ed.cs.Multi() == m {
		t.Error("ToggleMulti did not switch the character set")
	}
	h.ed.ShiftBy(0) // must not panic
}
