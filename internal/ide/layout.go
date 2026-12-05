package ide

import "pagezero/internal/debuginfo"

// SameLayout reports whether two builds put the same source lines at the same
// addresses. A profile or timeline made with one is valid for the other then;
// when the code moved, its addresses mean something else. Two nil values are
// the same; one nil is not.
func SameLayout(a, b *debuginfo.Info) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.NumLines() != b.NumLines() {
		return false
	}
	ra, rb := a.LineRanges(), b.LineRanges()
	if len(ra) != len(rb) {
		return false
	}
	for i := range ra {
		x, y := ra[i], rb[i]
		if x.Start != y.Start || x.End != y.End || x.File != y.File || x.Line != y.Line {
			return false
		}
	}
	return true
}
