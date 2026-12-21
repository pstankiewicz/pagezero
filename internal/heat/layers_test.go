package heat

import "testing"

func TestExactWritesLayer(t *testing.T) {
	var m Map
	if c := m.At(0xC000); c.InExactWrites {
		t.Fatal("range on an empty map")
	}
	m.SetExactWrites(0xC000, []uint64{100, 0, 5})
	if c := m.At(0xC000); !c.InExactWrites || c.ExactWrite != 100 {
		t.Errorf("%+v", c)
	}
	if c := m.At(0xC002); !c.InExactWrites || c.ExactWrite != 5 {
		t.Errorf("%+v", c)
	}
	if c := m.At(0xC003); c.InExactWrites || c.ExactWrite != 0 {
		t.Errorf("outside: %+v", c)
	}
	if m.ExactWritesTotal() != 105 {
		t.Errorf("total %d", m.ExactWritesTotal())
	}
	img := m.Image(ModeExactWrites)
	hot, zero, out := img.NRGBAAt(0, 0xC0), img.NRGBAAt(1, 0xC0), img.NRGBAAt(3, 0xC0)
	if hot.R <= zero.R || zero.R == 0 || out.R != 0 {
		t.Errorf("pixels hot %v zero %v outside %v", hot, zero, out)
	}
	// the range is cut at the end of memory; a count above 32 bits is kept (A47-R2)
	m.SetExactWrites(0xFFFF, []uint64{1 << 40, 7})
	if c := m.At(0xFFFF); c.ExactWrite != 1<<40 || m.At(0).InExactWrites || m.ExactWritesTotal() != 1<<40 {
		t.Errorf("%+v", c)
	}
	m.SetExactWrites(0xC000, nil)
	if c := m.At(0xC000); c.InExactWrites {
		t.Error("not cleared")
	}
	m.SetExactWrites(0xC000, []uint64{1})
	m.Reset()
	if c := m.At(0xC000); c.InExactWrites || m.ExactWritesTotal() != 0 {
		t.Error("reset")
	}
}

func TestExactLayer(t *testing.T) {
	var m Map
	m.SetExact([]uint16{0x0810, 0x0813, 0x0810}, []uint64{1000, 5, 24})
	if c := m.At(0x0810); c.Exact != 1024 || c.Exec != 0 {
		t.Errorf("$0810: %+v", c)
	}
	if m.ExactTotal() != 1029 {
		t.Errorf("total %d", m.ExactTotal())
	}
	// a second set replaces the first
	m.SetExact([]uint16{0x0900}, []uint64{1 << 40})
	if c := m.At(0x0810); c.Exact != 0 {
		t.Errorf("old counts stayed: %+v", c)
	}
	if c := m.At(0x0900); c.Exact != 1<<32-1 {
		t.Errorf("a huge count is not capped: %+v", c)
	}
	img := m.Image(ModeExactExecs)
	o := (0x09)*img.Stride + 0x00*4
	if img.Pix[o+2] == 0 || img.Pix[o+0] != img.Pix[o+2]/3 {
		t.Errorf("exact pixel %v", img.Pix[o:o+4])
	}
	// the exact layer is not in the sampled modes
	if all := m.Image(ModeAll); all.Pix[o+2] != 0 {
		t.Error("exact counts show in the sampled view")
	}
	// a damaged call (fewer counts than addresses) does not panic
	m.SetExact([]uint16{1, 2, 3}, []uint64{1})
}

func TestChangedLayer(t *testing.T) {
	var m Map
	a, b := make([]byte, 0x10000), make([]byte, 0x10000)
	b[0x0400], b[0x0401], b[0xFFFF] = 1, 2, 3
	if n := m.AddChanges(a, b); n != 3 {
		t.Fatalf("%d changes", n)
	}
	copy(a, b)
	b[0x0400] = 9
	m.AddChanges(a, b)
	if c := m.At(0x0400); c.Changed != 2 {
		t.Errorf("$0400: %+v", c)
	}
	if c := m.At(0x0401); c.Changed != 1 {
		t.Errorf("$0401: %+v", c)
	}
	if m.ChangedTotal() != 4 {
		t.Errorf("total %d", m.ChangedTotal())
	}
	if n := m.AddChanges(a[:100], b); n != 0 {
		t.Error("a short snapshot was compared")
	}
	m.Fade(1, 2)
	if c := m.At(0x0400); c.Changed != 1 {
		t.Errorf("fade: %+v", c)
	}
	img := m.Image(ModeChanges)
	o := 0x04 * img.Stride
	if img.Pix[o] == 0 || img.Pix[o+2] != img.Pix[o] {
		t.Errorf("changes pixel %v", img.Pix[o:o+4])
	}
	m.Reset()
	if m.ChangedTotal() != 0 || m.At(0x0400).Changed != 0 {
		t.Error("reset kept changes")
	}
}
