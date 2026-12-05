package music

import (
	"errors"
	"testing"
)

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

func TestChipAddrsWithTheProjectsChips(t *testing.T) {
	a := &Info{SIDs: []uint16{0xD400, 0xD420}}
	got := ChipAddrs([]*Info{a}, 0xDE00, 0xD420)
	if len(got) != 3 || got[0] != 0xD400 || got[1] != 0xD420 && got[1] != 0xDE00 {
		t.Errorf("%x", got)
	}
}

func TestExtraChips(t *testing.T) {
	two := &Info{Name: "two.sid", SIDs: []uint16{0xD400, 0xD420}}
	three := &Info{Name: "three.sid", SIDs: []uint16{0xD400, 0xD420, 0xD440}}
	// The project's own chips come first; each address once.
	got, err := ExtraChips([]uint16{0xDE00}, []*Info{two, nil, three})
	want := []uint16{0xDE00, 0xD420, 0xD440}
	if err != nil || len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("%x %v", got, err)
	}
	if got, err := ExtraChips(nil, nil); err != nil || len(got) != 0 {
		t.Errorf("%x %v", got, err)
	}
	// $D400 named again is no extra chip.
	if got, err := ExtraChips([]uint16{0xD400}, nil); err != nil || len(got) != 0 {
		t.Errorf("%x %v", got, err)
	}
	// A header may name $D430 (a multiple of $10), VICE cannot place it.
	odd := &Info{Name: "odd.sid", SIDs: []uint16{0xD400, 0xD430}}
	_, err = ExtraChips(nil, []*Info{odd})
	var ce *ChipError
	if !errors.As(err, &ce) || ce.Many || ce.Addr != 0xD430 || ce.Tune != "odd.sid" {
		t.Errorf("%v", err)
	}
	// More than VICE has.
	_, err = ExtraChips([]uint16{0xDE00}, []*Info{{Name: "x.sid", SIDs: []uint16{0xD400, 0xD420, 0xD440, 0xD460}}})
	if !errors.As(err, &ce) || !ce.Many || ce.Count != 4 || ce.Max != 3 {
		t.Errorf("%v", err)
	}
}

func TestPlayerTunes(t *testing.T) {
	in, _ := Analyze("a.sid", goodTune().bytes())
	got := PlayerTunes([]*Info{in, nil, {Load: 5, End: 5}, in}, []string{"Intro"})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got[0].Name != "Intro" || got[0].Range.Start != in.Load || got[0].Range.End != in.End || got[0].Init != in.Init || got[0].Play != in.Play {
		t.Errorf("%+v", got[0])
	}
	if got[1].Name != "a.sid" { // no name given: the file name
		t.Errorf("%+v", got[1])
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
