package memdoc

import (
	"testing"

	"pagezero/internal/machine"
)

// The X16's documentation answers the names of its registers, its KERNAL
// calls and its zero page, and documents the banked windows.
func TestX16Names(t *testing.T) {
	s := machineSet(t, machine.X16ID)
	for name, addr := range map[string]uint16{
		"RAM_BANK": 0x00, "ROM_BANK": 0x01, "r0": 0x02, "r15": 0x20,
		"CTRL": 0x9F25, "DC_VIDEO": 0x9F29, "L1_CONFIG": 0x9F34, "YM_DATA": 0x9F41, "IER": 0x9F0E,
		"BSOUT": 0xFFD2, "JSRFAR": 0xFF6E, "memory_fill": 0xFEE4, "KVERSION": 0xFF80, "EMU_ID1": 0x9FBE,
	} {
		h := s.ByName(name)
		if len(h) == 0 || h[0].Addr() != addr {
			t.Errorf("ByName(%s) = %+v, want %s", name, h, hex4(addr))
		}
	}
	if h := s.ByName("TXTTAB"); len(h) != 0 {
		t.Errorf("TXTTAB is claimed: %+v", h)
	}
	for _, a := range []uint16{0xA000, 0xBFFF} {
		c := s.Cell(a)
		if d, ok := c.Doc(LayerRAM); !ok || d.Entry.Kind != "buf" {
			t.Errorf("%s: %+v", hex4(a), d)
		}
	}
	c := s.Cell(0xC000)
	if d, ok := c.Doc(LayerROMBank); !ok || d.Entry.Kind != "code" {
		t.Errorf("$C000: %+v", d)
	}
}
