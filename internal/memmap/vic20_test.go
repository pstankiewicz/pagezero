package memmap

import (
	"slices"
	"testing"

	"pagezero/internal/machine"
)

// On a VIC-20 the map follows the RAM expansion: a program where the
// expansion has no RAM is flagged, one in expansion RAM is not, and nothing
// is banked.
func TestVIC20Map(t *testing.T) {
	none, _ := machine.VIC20For("none")
	m := Build(Input{Machine: none, LoadAddress: 0x2000, Size: 0x100})
	if len(m.Segments) != 1 || !slices.Equal(m.Segments[0].UnderROM, []string{"nomem"}) {
		t.Fatalf("unexpanded $2000: %+v", m.Segments)
	}
	if m.Machine != "vic20" || m.VIC.Start != 0 || m.VIC.End != 0x10000 || m.Segments[0].OutsideVIC {
		t.Fatalf("map %+v", m)
	}
	exp8, _ := machine.VIC20For("8k")
	m = Build(Input{Machine: exp8, LoadAddress: 0x2000, Size: 0x100})
	if len(m.Segments[0].UnderROM) != 0 {
		t.Fatalf("8k $2000: %+v", m.Segments)
	}
	// BASIC at $1001 on the unexpanded machine is plain RAM; code over the
	// KERNAL is not.
	m = Build(Input{Machine: none, LoadAddress: 0x1001, Size: 0x200})
	if len(m.Segments[0].UnderROM) != 0 {
		t.Fatalf("$1001: %+v", m.Segments)
	}
	m = Build(Input{Machine: none, LoadAddress: 0xE000, Size: 0x10, Port: 0x37, HasPort: true})
	if !slices.Equal(m.Segments[0].UnderROM, []string{"kernal"}) {
		t.Fatalf("$E000: %+v", m.Segments)
	}
	// Any port value shows the same areas: there is no banking.
	for _, port := range []byte{0, 0x35, 0xFF} {
		for _, r := range Banking(none, port) {
			if !r.Visible {
				t.Fatalf("port %02X hides %s", port, r.ID)
			}
		}
	}
}
