package memdoc

import (
	"strings"
	"testing"

	"pagezero/internal/machine"
)

// The VIC-20 data parses, both languages are written out, and the places a
// program looks up are documented by their own names, not the C64's.
func TestVIC20Data(t *testing.T) {
	s := machineSet(t, machine.VIC20ID)
	for _, e := range s.Entries() {
		for i, l := range Languages {
			if len(e.text[i]) < 3 {
				t.Errorf("%s: %s text too short", describe(e), l)
			}
		}
	}
	for name, addr := range map[string]uint16{
		"TXTTAB": 0x2B, "TIME": 0xA0, "NDX": 0xC6, "KEYD": 0x0277, "CINV": 0x0314,
		"VICCRF": 0x900F, "VICCR5": 0x9005, "VIA1PA": 0x9111, "VIA2PA": 0x9121, "VIA2T1CL": 0x9124,
		"CHROUT": 0xFFD2, "IRQ": 0xFFFE, "IO2": 0x9800,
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
	// The C64 names must not leak in.
	for _, n := range []string{"EXTCOL", "BGCOL0", "SPENA", "CIA1"} {
		if len(s.ByName(n)) != 0 {
			t.Errorf("C64 name %s found in the VIC-20 data", n)
		}
	}
	// $900F is a VIC register, with bit fields.
	c := s.Cell(0x900F)
	d, ok := c.Doc(LayerIO)
	if !ok || d.Entry.Name != "VICCRF" || len(d.Entry.Fields) != 3 {
		t.Fatalf("$900F = %+v", d.Entry)
	}
	// Every ROM and I/O address the memory model shows is documented, and the
	// CPU always sees the same layer (no banking).
	for a := 0; a < 0x10000; a++ {
		c := s.Cell(uint16(a))
		if len(c.Roles) != 1 {
			t.Fatalf("%04X: %d roles, want one", a, len(c.Roles))
		}
		r := c.Roles[0]
		if r.Read == LayerRAM {
			continue // RAM that an expansion may leave empty has entries only where there is some
		}
		if r.Doc.Entry == nil {
			t.Fatalf("%04X: the CPU sees %s but nothing documents it", a, r.Read)
		}
	}
	if _, ok := c.Doc(LayerRAM); ok {
		t.Error("$900F has RAM documentation")
	}
}

func TestVIC20RenderUsesOwnLayers(t *testing.T) {
	s := machineSet(t, machine.VIC20ID)
	l := Labels{Tr: func(id string, _ map[string]any) string { return id }}
	md := s.Markdown(s.Cell(0x9400), Options{Lang: "en", L: l})
	if !strings.Contains(md, "memdoc_layer_color") {
		t.Errorf("colour RAM cell does not name its layer:\n%s", md)
	}
	if strings.Contains(md, "memdoc_roles_title") {
		t.Errorf("the VIC-20 has no processor port table:\n%s", md)
	}
}
