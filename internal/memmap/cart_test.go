package memmap

import (
	"testing"

	"pagezero/internal/machine"
)

func cartSeg(bank int, name string, start, end uint32) CartSegment {
	return CartSegment{Bank: bank, Segment: Segment{Name: name, Kind: KindCode, Start: start, End: end}}
}

func TestCartSegmentsShownPerBank(t *testing.T) {
	in := Input{
		Machine: machine.C64,
		Cart: []CartSegment{
			cartSeg(0, "boot", 0x8000, 0x8100),
			cartSeg(0, "romh", 0xA000, 0xA200),
			cartSeg(1, "level", 0x8000, 0x9000), // another bank: same addresses, no collision
		},
	}
	m := Build(in)
	if len(m.Segments) != 2 || len(m.Collisions) != 0 {
		t.Fatalf("bank 0: %+v", m)
	}
	for _, s := range m.Segments {
		if !s.Cart {
			t.Errorf("%s is not marked as cartridge", s.Name)
		}
	}
	in.CartBank = 1
	m = Build(in)
	if len(m.Segments) != 1 || m.Segments[0].Name != "level" || m.Segments[0].End != 0x9000 {
		t.Fatalf("bank 1: %+v", m.Segments)
	}
}

func TestCartSegmentsCollide(t *testing.T) {
	in := Input{
		Machine: machine.C64,
		Media:   []Segment{{Name: "tune", Kind: KindMusic, Start: 0x8080, End: 0x8090}},
		Cart:    []CartSegment{cartSeg(0, "rom", 0x8000, 0x8100), cartSeg(0, "more", 0x80F0, 0x8200)},
	}
	m := Build(in)
	// tune lies inside rom (a collision), rom and more overlap at $80F0-$80FF.
	if len(m.Collisions) != 2 {
		t.Fatalf("collisions: %+v of %+v", m.Collisions, m.Segments)
	}
	for _, s := range m.Segments {
		if !s.Collides {
			t.Errorf("%s does not collide", s.Name)
		}
	}
}
