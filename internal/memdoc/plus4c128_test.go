package memdoc

import (
	"strings"
	"testing"

	c64io "pagezero/internal/c64/io"
	"pagezero/internal/machine"
)

func machineSet(t *testing.T, id string) *Set {
	t.Helper()
	s, ok := For(id)
	if !ok {
		p, _ := machine.Get(id)
		_, err := build(id, sources[id], p)
		t.Fatalf("the %s data does not parse: %v", id, err)
	}
	return s
}

// The checks of the C64's data, for the Plus/4 and the C128: every address
// covered in RAM and in every ROM and I/O layer the memory model shows,
// both languages written out, every register bit documented once.
func TestPlus4AndC128Data(t *testing.T) {
	for _, id := range []string{machine.Plus4ID, machine.C128ID, machine.X16ID} {
		s := machineSet(t, id)
		for a := 0; a < 0x10000; a++ {
			c := s.Cell(uint16(a))
			if _, ok := c.Doc(LayerRAM); !ok {
				t.Fatalf("%s: %s has no RAM entry", id, hex4(uint16(a)))
			}
			if len(c.Roles) != 1 || c.Roles[0].Doc.Entry == nil {
				t.Fatalf("%s: %s: the CPU sees %+v but nothing documents it", id, hex4(uint16(a)), c.Roles)
			}
			for _, area := range s.Profile.Memory.ROMs {
				if uint32(a) >= area.Start && uint32(a) < area.End {
					if _, ok := c.Doc(Layer(area.ID)); !ok {
						t.Fatalf("%s: %s has no %s entry", id, hex4(uint16(a)), area.ID)
					}
				}
			}
		}
		for _, e := range s.Entries() {
			for i, l := range Languages {
				if len(e.text[i]) < 3 {
					t.Errorf("%s %s: %s text too short", id, describe(e), l)
				}
			}
			if e.text[0] == e.text[1] && len(e.text[0]) > 12 {
				t.Errorf("%s %s: the same text in both languages", id, describe(e))
			}
			if e.Access == AccessNone {
				continue
			}
			var seen [8]int
			for _, f := range e.Fields {
				for b := f.Lo; b <= f.Hi; b++ {
					seen[b]++
				}
			}
			for b, n := range seen {
				if n != 1 {
					t.Errorf("%s %s: bit %d covered %d times", id, describe(e), b, n)
				}
			}
		}
	}
}

// The registers of the I/O panel (the machine profile's chips) are the
// registers of the documentation, by name and access.
func TestPlus4AndC128AgreeWithRegisterPanel(t *testing.T) {
	for _, p := range []machine.Profile{machine.Plus4, machine.C128, machine.X16} {
		s := machineSet(t, p.ID)
		for _, chip := range p.IO {
			for i := range chip.Regs {
				r := &chip.Regs[i]
				layer := LayerIO
				if r.Addr < 2 {
					layer = LayerRAM // the processor port
				}
				c := s.Cell(r.Addr)
				d, ok := c.Doc(layer)
				if !ok || d.Addr != r.Addr {
					t.Errorf("%s %s %s: no entry", p.ID, chip.Name, hex4(r.Addr))
					continue
				}
				e := d.Entry
				known := false
				for _, n := range append([]string{e.Name}, e.Aliases...) {
					known = known || strings.EqualFold(n, r.Name)
				}
				if !known && chip.Name != "CIA 2" {
					t.Errorf("%s %s: the panel calls %s %q, the data %q", p.ID, chip.Name, hex4(r.Addr), r.Name, e.Name)
				}
				if layer == LayerIO && ((r.Access == c64io.WriteOnly) != (e.Access == WriteOnly) || (r.Access == c64io.ReadOnly) != (e.Access == ReadOnly)) {
					t.Errorf("%s %s %s: access differs", p.ID, chip.Name, r.Name)
				}
			}
		}
	}
}

func TestPlus4AndC128Names(t *testing.T) {
	for id, names := range map[string]map[string]uint16{
		machine.Plus4ID: {"TXTTAB": 0x2B, "MEMSIZ": 0x37, "TIME": 0xA3, "NDX": 0xEF, "KEYD": 0x0527, "CINV": 0x0314, "IOPEN": 0x0318,
			"EXTCOL": 0xFF19, "BGCOL0": 0xFF15, "TEDIRQ": 0xFF09, "RAMSEL": 0xFF3F, "CHROUT": 0xFFD2, "PRIMM": 0xFF4F, "NMINV": 0, "SP0X": 0},
		machine.C128ID: {"TXTTAB": 0x2D, "TIME": 0xA0, "NDX": 0xD0, "MODE": 0xD7, "KEYD": 0x034A, "NMINV": 0x0318, "EXTCOL": 0xD020,
			"MCR": 0xD505, "VDCADR": 0xD600, "CLKRATE": 0xD030, "JSRFAR": 0xFF6E, "CHROUT": 0xFFD2, "SYSTEM": 0xFFF8, "MEMSIZ": 0},
	} {
		s := machineSet(t, id)
		for name, addr := range names {
			h := s.ByName(name)
			if addr == 0 {
				if len(h) != 0 {
					t.Errorf("%s: %s should be unknown", id, name)
				}
				continue
			}
			if len(h) == 0 || h[0].Addr() != addr {
				t.Errorf("%s: ByName(%s) = %+v, want %s", id, name, h, hex4(addr))
			}
		}
	}
	// The C128's CR answers at $D500 and at $FF00.
	if h := machineSet(t, machine.C128ID).ByName("CR"); len(h) != 2 {
		t.Errorf("CR names %d cells", len(h))
	}
}

// The SID of the C128 repeats up to $D4FF only; $D500 is the MMU, and the
// VDC's two ports repeat up to $D6FF.
func TestC128Mirrors(t *testing.T) {
	s := machineSet(t, machine.C128ID)
	if c := s.Cell(0xD4E4); c.Folded != 0xD404 || c.Chip != "SID" {
		t.Errorf("$D4E4: %+v", c)
	}
	if c := s.Cell(0xD500); c.Mirror != nil || c.Name() != "CR" {
		t.Errorf("$D500: %+v", c)
	}
	if c := s.Cell(0xD6FF); c.Folded != 0xD601 || c.Name() != "VDCDAT" {
		t.Errorf("$D6FF: %+v", c)
	}
	if c := s.Cell(0xD030); c.Name() != "CLKRATE" {
		t.Errorf("$D030: %q", c.Name())
	}
}

// The hover of a Plus/4 or C128 cell has no table of $01 settings: a note
// says how the machine banks instead.
func TestBankingNote(t *testing.T) {
	l := Labels{Tr: func(id string, data map[string]any) string {
		if l, ok := data["Layer"]; ok {
			return id + ":" + l.(string)
		}
		return id
	}}
	for id, addr := range map[string]uint16{machine.Plus4ID: 0x8000, machine.C128ID: 0x4000} {
		s := machineSet(t, id)
		md := s.Markdown(s.Cell(addr), Options{Lang: "en", L: l})
		if !strings.Contains(md, "memdoc_banking_"+id+":memdoc_layer_basic") || strings.Contains(md, "memdoc_roles_title") || strings.Contains(md, "memdoc_always") {
			t.Errorf("%s: %s", id, md)
		}
		if md := s.Markdown(s.Cell(addr), Options{Lang: "pl", L: l, Compact: true}); strings.Contains(md, "memdoc_roles_line") {
			t.Errorf("%s compact: %s", id, md)
		}
	}
}
