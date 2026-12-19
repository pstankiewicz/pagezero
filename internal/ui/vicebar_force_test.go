package ui

import (
	"testing"

	"pagezero/internal/extools"
)

// forceViceBar shows (shown) or hides the missing-VICE bar whatever this
// machine has installed, so a layout test runs the same on a box with VICE
// and on a container without it (B44 lesson 1).
func forceViceBar(h *harness, shown bool) {
	vb := &h.s.vb
	vb.started, vb.pinned, vb.missing, vb.dismissed = true, true, shown, false
	h.frame()
}

// Both states of the bar draw and the pin survives a check.
func TestForceViceBar(t *testing.T) {
	h := ringHarness(t)
	forceViceBar(h, true)
	if !h.s.viceBarShown() {
		t.Fatal("the bar is not shown")
	}
	h.s.viceChecked(extools.State{Status: extools.Found})
	if !h.s.viceBarShown() {
		t.Fatal("a check unpinned the bar")
	}
	forceViceBar(h, false)
	h.s.viceChecked(extools.State{Status: extools.Missing})
	if h.s.viceBarShown() {
		t.Fatal("a check showed the bar")
	}
}
