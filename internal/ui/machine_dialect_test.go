package ui

import "testing"

// BASIC 3.5 and 7.0 address the memory of another machine: the memory cell
// documentation of the C64 project is not offered for them, while the same
// line in BASIC V2 resolves.
func TestMachineDialectHasNoC64Cells(t *testing.T) {
	for _, c := range []struct {
		src  string
		refs bool
	}{
		{"10 poke 53280,0\n", true},
		{"#dialect basic35\n10 poke 53280,0\n", false},
		{"#dialect basic7\n10 poke 53280,0\n", false},
	} {
		h := memProject(t, "en", map[string]string{"main.bas": c.src}, "main.bas")
		if got := len(h.s.memRefs(h.s.cur, h.at("53280"))) > 0; got != c.refs {
			t.Errorf("%q: references %v, want %v", c.src, got, c.refs)
		}
	}
}
