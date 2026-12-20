package ui

import "testing"

// TestMemoryTabClickablesAreNamed: every clickable node of the Memory dock
// tab has an accessible name and a role (B45-R2).
func TestMemoryTabClickablesAreNamed(t *testing.T) {
	r := memRig(t)
	r.frame()
	if n := r.checkClickable("memory tab"); n == 0 {
		t.Fatal("no clickable node in the Memory tab")
	}
}
