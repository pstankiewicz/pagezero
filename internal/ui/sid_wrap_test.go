package ui

import (
	"gioui.org/io/key"
	"image"
	"testing"
	"unicode/utf8"

	"pagezero/internal/sid"
)

// A register line is never split over two rows: every line is one text of at
// most the columns of a full-width card, and a narrow card cuts it with an
// ellipsis instead.
func TestSIDRegistersOneRowEachLine(t *testing.T) {
	h := newHarness(t, "", nil)
	var regs [32]byte
	regs[0], regs[1], regs[2], regs[3], regs[4] = 0x00, 0x1F, 0x00, 0x08, 0x41
	lines := h.s.sidRegLines(nil, regs, 0x55, 0x66, 0xD400, 0, []sid.Model{sid.MOS6581}, true, func(v int) bool { return v == 1 })
	for _, l := range lines {
		if n := utf8.RuneCountInString(l.text); n > sidRegCols {
			t.Errorf("line %q is %d columns, a card has %d", l.text, n, sidRegCols)
		}
	}
}

// In a narrow panel the cards stack and the body scrolls: the wheel, Page
// Down and Tab move it, and a control scrolled out of sight is not hit.
func TestSIDPlayerScrollsWhenNarrow(t *testing.T) {
	r := newSIDRig(t)
	r.size = image.Pt(720, 640)
	p := writeTune(t, t.TempDir(), "Tune.sid", uiSID("Synthetic Tune", "Test Author", 3))
	if !r.s.openPath(p) {
		t.Fatalf("openPath failed: %q", r.s.status)
	}
	u := &r.s.sid
	r.frame()
	r.frame()
	if u.contentH <= u.bodyR.Dy() {
		t.Fatalf("content %d px fits the body %d px: the test needs a narrow panel", u.contentH, u.bodyR.Dy())
	}
	if u.ctlByID("view") != nil {
		t.Error("the Scope toggle of the side-by-side layout is shown in the stacked one")
	}
	if c := u.ctlByID("mono"); c == nil || !c.scrolled {
		t.Fatalf("no scrolled control mono: %v", c)
	}
	u.scroll = 0
	r.key(key.NamePageDown, 0)
	if u.scroll == 0 {
		t.Fatal("Page Down did not scroll")
	}
	r.key(key.NameEnd, 0)
	if u.scroll != u.contentH-u.bodyR.Dy() {
		t.Errorf("End: scroll %d, want %d", u.scroll, u.contentH-u.bodyR.Dy())
	}
	r.key(key.NameHome, 0)
	if u.scroll != 0 {
		t.Errorf("Home: scroll %d", u.scroll)
	}
	// A control under the strip (scrolled out) is not hit by the pointer.
	r.key(key.NameEnd, 0)
	c := u.ctlByID("addproj")
	if c == nil || u.ctlAt(image.Pt(c.r.Min.X+2, c.r.Min.Y+2)) == c {
		t.Errorf("a scrolled-out control is hit: %v", c)
	}
}
