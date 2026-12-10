package memdoc

import (
	"testing"
)

// The 1541's data parses, has both languages, names the places drive code
// uses, and the C64's names do not leak in.
func TestDrive1541Data(t *testing.T) {
	s, ok := For(Drive1541ID)
	if !ok {
		_, err := build(Drive1541ID, sources[Drive1541ID], drive1541Profile())
		t.Fatalf("the 1541 data does not parse: %v", err)
	}
	for _, e := range s.Entries() {
		for i, l := range Languages {
			if len(e.text[i]) < 3 {
				t.Errorf("%s: %s text too short", describe(e), l)
			}
		}
	}
	for name, addr := range map[string]uint16{
		"JOBS": 0x0000, "HDRS": 0x0006, "DSKID": 0x0012, "CMDBUF": 0x0200, "BUF0": 0x0300, "BUF4": 0x0700,
		"VIA1PB": 0x1800, "VIA1IFR": 0x180D, "VIA2PB": 0x1C00, "VIA2PA": 0x1C01, "VIA2PCR": 0x1C0C, "IRQVEC": 0xFFFE,
	} {
		hits := s.ByName(name)
		if len(hits) == 0 {
			t.Errorf("%s is not documented", name)
			continue
		}
		if got := hits[0].Addr(); got != addr {
			t.Errorf("%s at %04X, want %04X", name, got, addr)
		}
	}
	for _, n := range []string{"EXTCOL", "CIA1", "CHROUT", "SPENA"} {
		if len(s.ByName(n)) != 0 {
			t.Errorf("C64 name %s found in the 1541 data", n)
		}
	}
	// $1C00 has its bits; its mirror $1C10 folds to it.
	c := s.Cell(0x1C10)
	d, ok := c.Doc(LayerIO)
	if !ok || d.Entry.Name != "VIA2PB" || len(d.Entry.Fields) != 6 || c.Folded != 0x1C00 {
		t.Fatalf("$1C10 = %+v folded %04X", d.Entry, c.Folded)
	}
	// Every address has its documentation, and the CPU sees RAM, the VIAs
	// or the DOS ROM where the 1541 has them.
	for a := 0; a < 0x10000; a++ {
		c := s.Cell(uint16(a))
		if len(c.Docs) == 0 && (a < 0x1800 || a >= 0x2000 && a < 0xC000) {
			t.Fatalf("$%04X is not documented", a)
		}
		want := LayerRAM
		switch {
		case a >= 0x1800 && a < 0x2000:
			want = LayerIO
		case a >= 0xC000:
			want = LayerDOS
		}
		if got := c.Roles[0].Read; got != want {
			t.Fatalf("$%04X reads %s, want %s", a, got, want)
		}
		if a >= 0xC000 {
			if d, ok := c.Doc(LayerDOS); !ok || d.Entry == nil {
				t.Fatalf("$%04X has no DOS ROM documentation", a)
			}
		}
	}
}
