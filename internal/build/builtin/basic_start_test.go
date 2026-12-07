package builtin

import "testing"

// A BASIC 7.0 program for the machine with the graphics area allocated
// starts at $4001; the target's basic_start says so.
func TestBasicStartTargetKey(t *testing.T) {
	p := newProject(t, "[[targets]]\ndialect = \"basic7\"\nbasic_start = 0x4001\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "10 end\n"})
	res := buildTarget(t, p)
	if !res.OK {
		t.Fatalf("%v", res.Diagnostics)
	}
	got := readPRG(t, p.Root)
	if got[0] != 0x01 || got[1] != 0x40 || got[2] != 0x07 || got[3] != 0x40 {
		t.Errorf("% x", got)
	}
}
