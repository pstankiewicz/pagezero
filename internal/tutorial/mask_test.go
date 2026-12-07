package tutorial

import "testing"

// A register with unused bits that read as 1 ($D01A reads $F1 with the
// raster interrupt on) is compared under a mask.
func TestMemGoalMask(t *testing.T) {
	tu := &Tutorial{ID: "x", Kind: KindAsm, Title: "x", Steps: []Step{
		{Goal: Goal{Kind: GoalMem, Addr: 0xD01A, Value: 1, Mask: 0x0F}}}}
	for _, c := range []struct {
		read int
		want bool
	}{{0xF1, true}, {0x01, true}, {0xF0, false}, {0xF3, false}} {
		r := Start(tu, Facts{})
		f := Facts{MemActive: true, Mem: func(int) (int, bool) { return c.read, true }}
		if got := r.Met(f); got != c.want {
			t.Errorf("read %#x: met %v, want %v", c.read, got, c.want)
		}
	}
	// Without a mask all eight bits count.
	r := Start(&Tutorial{ID: "x", Kind: KindAsm, Title: "x", Steps: []Step{{Goal: Goal{Kind: GoalMem, Addr: 0xD015, Value: 1}}}}, Facts{})
	if r.Met(Facts{MemActive: true, Mem: func(int) (int, bool) { return 0xF1, true }}) {
		t.Error("an unmasked goal ignored the high bits")
	}
}
