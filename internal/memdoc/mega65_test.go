package memdoc

import (
	"strings"
	"testing"

	"pagezero/internal/machine"
	"pagezero/internal/mega65"
)

// The MEGA65's documentation answers the names of its registers and KERNAL
// calls, documents every I/O and KERNAL address, and agrees with the I/O
// panel's registers (package mega65).
func TestMEGA65Data(t *testing.T) {
	s := machineSet(t, machine.MEGA65ID)
	for _, e := range s.Entries() {
		for i, l := range Languages {
			if len(e.text[i]) < 3 {
				t.Errorf("%s: %s text too short", describe(e), l)
			}
		}
	}
	for name, addr := range map[string]uint16{
		"KEY": 0xD02F, "VIC3_CTRLB": 0xD031, "VIC4_CTRLC": 0xD054, "PALSEL": 0xD070, "EXTCOL": 0xD020,
		"ADDRLSBTRIG": 0xD700, "ETRIG": 0xD705, "MATHBUSY": 0xD70F, "MULTINA0": 0xD770, "MULTOUT0": 0xD778, "DIVOUT0": 0xD768,
		"CHROUT": 0xFFD2, "RESET": 0xFFFC, "D6510": 0x0000,
	} {
		h := s.ByName(name)
		if len(h) == 0 || h[0].Addr() != addr {
			t.Errorf("ByName(%s) = %+v, want %s", name, h, hex4(addr))
		}
	}
	if h := s.ByName("TXTTAB"); len(h) != 0 {
		t.Errorf("C64 zero page name TXTTAB is claimed: %+v", h)
	}
	for a := 0xD000; a < 0x10000; a++ {
		c := s.Cell(uint16(a))
		layer := LayerIO
		if a >= 0xE000 {
			layer = LayerKERNAL
		}
		if d, ok := c.Doc(layer); !ok || d.Entry == nil {
			t.Fatalf("%s: no %s entry", hex4(uint16(a)), layer)
		}
	}
	for _, chip := range mega65.Chips() {
		for i := range chip.Regs {
			r := &chip.Regs[i]
			e := s.find(LayerIO, r.Addr)
			if e == nil || e.Lo != r.Addr {
				t.Errorf("%s %s: no register entry at %s", chip.Name, r.Name, hex4(r.Addr))
				continue
			}
			known := false
			for _, n := range append([]string{e.Name}, e.Aliases...) {
				known = known || strings.EqualFold(n, r.Name)
			}
			if !known && chip.Name != "CIA 2" {
				t.Errorf("%s: the panel calls %s %q, the data %q", chip.Name, hex4(r.Addr), r.Name, e.Name)
			}
			for _, pf := range r.Fields {
				lo, hi := int(pf.Shift), int(pf.Shift)+int(pf.Width)-1
				covered := false
				for _, f := range e.Fields {
					if int(f.Lo) <= lo && hi <= int(f.Hi) || lo <= int(f.Lo) && int(f.Hi) <= hi {
						covered = true
					}
				}
				if !covered {
					t.Errorf("%s %s: panel field %s has no documented bits", chip.Name, r.Name, pf.Name)
				}
			}
		}
	}
}
