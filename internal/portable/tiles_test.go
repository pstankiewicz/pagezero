package portable

import "testing"

// TestTilesEntryIsChecked checks that a clean [[tiles]] entry has no issue
// (its keys are not program names) and that bad paths in one are found.
func TestTilesEntryIsChecked(t *testing.T) {
	const good = "name = \"demo\"\n[[tiles]]\nfile = \"gfx/level.ctm\"\nout = \"gfx/level\"\nmap = \"rows\"\ntiles = \"planar\"\ninclude = \"acme\"\n"
	root := t.TempDir()
	put(t, root, "pagezero.toml", good)
	if is, err := Check(root); err != nil || len(is) != 0 {
		t.Errorf("%v %+v", err, is)
	}
	bad := t.TempDir()
	put(t, bad, "pagezero.toml", "[[tiles]]\nfile = \"../level.ctm\"\nout = \"C:/x/level\"\n")
	is, err := Check(bad)
	if err != nil {
		t.Fatal(err)
	}
	if find(is, KindEscape, "pagezero.toml") == nil || find(is, KindDrive, "pagezero.toml") == nil {
		t.Errorf("%+v", is)
	}
}
