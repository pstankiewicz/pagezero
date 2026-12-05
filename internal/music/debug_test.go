package music

import "testing"

func TestChipAddrs(t *testing.T) {
	a := &Info{SIDs: []uint16{0xD400, 0xD420}}
	b := &Info{SIDs: []uint16{0xD400, 0xD500, 0xD420, 0xD600, 0xD700}}
	got := ChipAddrs([]*Info{a, nil, b})
	want := []uint16{0xD400, 0xD420, 0xD500, 0xD600}
	if len(got) != len(want) {
		t.Fatalf("%x", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%x, want %x", got, want)
		}
	}
	if g := ChipAddrs(nil); len(g) != 1 || g[0] != 0xD400 {
		t.Errorf("%x", g)
	}
}

func TestPlayerRanges(t *testing.T) {
	in, _ := Analyze("a.sid", goodTune().bytes())
	r := PlayerRanges([]*Info{in, nil, {Load: 5, End: 5}})
	if len(r) != 1 || r[0].Start != 0x1000 || r[0].End != in.End {
		t.Errorf("%+v", r)
	}
	if e, ok := in.PlayEntry(); !ok || e != 0x1004 {
		t.Errorf("%x %v", e, ok)
	}
	np := *in
	np.Play = 0
	if _, ok := np.PlayEntry(); ok {
		t.Error("a tune without play has an entry")
	}
}
