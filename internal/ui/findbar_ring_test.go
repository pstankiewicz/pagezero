package ui

import (
	"testing"

	"gioui.org/io/key"
)

// The find bar joins the focus ring: Tab reaches the replace field and the
// Replace in Files button by keyboard alone (audit 24 B24-P1).
func TestFindBarRingReachesReplaceAndButtons(t *testing.T) {
	h := ringHarness(t)
	s := h.s
	s.openFind(true, true)
	for range 4 {
		h.frame()
	}
	b := &s.fb
	b.find.SetText("rts")
	s.startFiles()
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done && len(b.ff.files) > 0 })
	h.frame()
	// Stops: find, 3 options, Find, Close, file filter, replace field,
	// Replace in Files, Preserve case.
	if b.ring.n < 10 {
		t.Fatalf("stops %d, want at least 10", b.ring.n)
	}
	src := h.router.Source()
	n := 0
	for ; n < b.ring.n && !src.Focused(&b.rep); n++ {
		h.tab(1, 0)
	}
	if !src.Focused(&b.rep) {
		t.Fatal("Tab never reaches the replace field")
	}
	h.typeText("zz")
	if b.rep.Text() != "zz" {
		t.Fatalf("replacement %q, want zz", b.rep.Text())
	}
	if b.find.Text() != "rts" {
		t.Fatalf("typed text leaked into the find field: %q", b.find.Text())
	}
	h.tab(1, 0) // Replace in Files
	if !src.Focused(&b.ring.park) {
		t.Fatal("the ring is not on a button after the replace field")
	}
	h.press(key.NameReturn, 0)
	if s.modal == nil {
		t.Fatal("Enter on Replace in Files did not ask")
	}
	h.press(key.NameEscape, 0)
	if s.modal != nil {
		t.Fatal("question still open")
	}
	// Shift+Tab walks back to the replace field; Escape closes the bar.
	h.tab(1, key.ModShift)
	for range 4 {
		h.frame()
	}
	h.press(key.NameEscape, 0)
	if b.open {
		t.Fatal("Escape did not close the bar")
	}
}

// Without a replace row the ring walks find, options and buttons, and Enter
// on Next steps.
func TestFindBarRingPlainFind(t *testing.T) {
	h := ringHarness(t)
	s := h.s
	s.openFind(false, false)
	for range 4 {
		h.frame()
	}
	b := &s.fb
	b.find.SetText("rts")
	for range 4 {
		h.frame()
	}
	// find, Aa, word, regex, in selection, Previous, Next, All, Close.
	if b.ring.n != 9 {
		t.Fatalf("stops %d, want 9", b.ring.n)
	}
	h.press(key.NameEscape, 0)
	if b.open {
		t.Fatal("Escape did not close the bar")
	}
}
