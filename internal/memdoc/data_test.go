package memdoc

import (
	"testing"

	"pagezero/internal/machine"
)

func c64(t *testing.T) *Set {
	t.Helper()
	s, ok := For(machine.C64.ID)
	if !ok {
		src := sources[machine.C64.ID]
		_, err := build("c64", src, machine.C64)
		t.Fatalf("the C64 data does not parse: %v", err)
	}
	return s
}

func TestDataParses(t *testing.T) { c64(t) }

// TestEveryAddressCovered: every address has an entry in the layer of RAM
// and in each layer the memory model can show there.
func TestEveryAddressCovered(t *testing.T) {
	s := c64(t)
	mem := s.Profile.Memory
	for a := 0; a < 0x10000; a++ {
		c := s.Cell(uint16(a))
		if _, ok := c.Doc(LayerRAM); !ok {
			t.Fatalf("%s has no RAM entry", hex4(uint16(a)))
		}
		for _, r := range c.Roles {
			if r.Doc.Entry == nil {
				t.Fatalf("%s: with $01 = %d the CPU sees %s but nothing documents it", hex4(uint16(a)), r.Port, r.Read)
			}
		}
		// Every layer that has a ROM area at this address is documented.
		for _, area := range mem.ROMs {
			if uint32(a) < area.Start || uint32(a) >= area.End {
				continue
			}
			if _, ok := c.Doc(Layer(area.ID)); !ok {
				t.Fatalf("%s has no %s entry", hex4(uint16(a)), area.ID)
			}
		}
	}
}

// TestEveryEntryHasBothLanguages: the parser rejects a missing text, so
// here we check that the texts are real (not a copy of each other).
func TestEveryEntryHasBothLanguages(t *testing.T) {
	s := c64(t)
	same := 0
	for _, e := range s.Entries() {
		for i, l := range Languages {
			if len(e.text[i]) < 3 {
				t.Errorf("%s %s: %s text too short", e.Layer, describe(e), l)
			}
		}
		for _, f := range e.Fields {
			for i, l := range Languages {
				if len(f.text[i]) < 3 {
					t.Errorf("%s bit %s: %s text too short", describe(e), f.Bits(), l)
				}
			}
		}
		if e.text[0] == e.text[1] && len(e.text[0]) > 12 {
			same++
			t.Logf("same text in both languages: %s", describe(e))
		}
	}
	// A bare name ("CHR$.") may read the same in both; a sentence may not.
	if same > 0 {
		t.Errorf("%d entries have the same English and Polish text", same)
	}
}

// TestEveryRegisterBitDocumented: every I/O register of the first block has
// its eight bits covered by fields, once each.
func TestEveryRegisterBitDocumented(t *testing.T) {
	s := c64(t)
	n := 0
	for _, e := range s.layers[LayerIO] {
		if e.Access == AccessNone {
			continue
		}
		n++
		var seen [8]int
		for _, f := range e.Fields {
			for b := f.Lo; b <= f.Hi; b++ {
				seen[b]++
			}
		}
		for b, c := range seen {
			if c != 1 {
				t.Errorf("%s: bit %d is covered %d times", describe(e), b, c)
			}
		}
		if e.Len() != 1 {
			t.Errorf("%s: a register entry must be one cell", describe(e))
		}
	}
	// 47 VIC-II, 29 SID, 2 x 16 CIA.
	if want := 47 + 29 + 32; n != want {
		t.Errorf("%d register entries, want %d", n, want)
	}
	// The processor port is a register too.
	for _, a := range []uint16{0, 1} {
		if e := s.find(LayerRAM, a); e == nil || e.Name == "" {
			t.Errorf("%s is not documented", hex4(a))
		}
	}
}

// TestIOMirrors: the mirror areas of the chips fold onto registers.
func TestIOMirrors(t *testing.T) {
	s := c64(t)
	c := s.Cell(0xD060) // second 64-byte block of the VIC-II: $D020
	if c.Mirror == nil || c.Folded != 0xD020 || c.Chip != "VIC-II" {
		t.Fatalf("$D060: %+v", c)
	}
	if d, ok := c.Doc(LayerIO); !ok || d.Entry.Name != "EXTCOL" {
		t.Errorf("$D060 io doc = %+v", d)
	}
	if c := s.Cell(0xD4E4); c.Folded != 0xD404 {
		t.Errorf("$D4E4 folds to %s", hex4(c.Folded))
	}
	if c := s.Cell(0xDC3D); c.Folded != 0xDC0D || c.Chip != "CIA 1" {
		t.Errorf("$DC3D: %+v", c)
	}
	if c := s.Cell(0xDD1E); c.Folded != 0xDD0E {
		t.Errorf("$DD1E folds to %s", hex4(c.Folded))
	}
}

func TestRolesByPort(t *testing.T) {
	s := c64(t)
	c := s.Cell(0xD020)
	if len(c.Roles) != 8 || c.DefaultPort != 7 {
		t.Fatalf("roles %d default %d", len(c.Roles), c.DefaultPort)
	}
	want := map[byte]Layer{0: LayerRAM, 1: LayerChar, 2: LayerChar, 3: LayerChar, 4: LayerRAM, 5: LayerIO, 6: LayerIO, 7: LayerIO}
	for _, r := range c.Roles {
		if r.Read != want[r.Port] {
			t.Errorf("$D020 with $01=%d reads %s, want %s", r.Port, r.Read, want[r.Port])
		}
		if r.Read == LayerChar && r.Write != LayerRAM {
			t.Errorf("a write to the character ROM goes to %s", r.Write)
		}
	}
	// BASIC ROM needs LORAM and HIRAM.
	b := s.Cell(0xA000)
	for _, r := range b.Roles {
		if got, want := r.Read == LayerBASIC, r.Port&3 == 3; got != want {
			t.Errorf("$A000 with $01=%d: %s", r.Port, r.Read)
		}
	}
	k := s.Cell(0xFFD2)
	for _, r := range k.Roles {
		if got, want := r.Read == LayerKERNAL, r.Port&2 != 0; got != want {
			t.Errorf("$FFD2 with $01=%d: %s", r.Port, r.Read)
		}
	}
	if d, _ := k.Doc(LayerKERNAL); d.Entry.Name != "CHROUT" {
		t.Errorf("$FFD2 is %q", d.Entry.Name)
	}
	if low := s.Cell(0x0400); len(low.Docs) != 1 || low.Docs[0].Layer != LayerRAM {
		t.Errorf("$0400 docs %+v", low.Docs)
	}
}

// TestNames: the common code names resolve.
func TestNames(t *testing.T) {
	s := c64(t)
	for name, addr := range map[string]uint16{
		"EXTCOL": 0xD020, "extcol": 0xD020, "BGCOL0": 0xD021, "CHROUT": 0xFFD2, "SCROLY": 0xD011,
		"TXTTAB": 0x2B, "CINV": 0x314, "BORDER": 0, "FRELO1": 0xD400, "CIAICR": 0xDC0D, "CI2PRA": 0xDD00,
		"RASTER": 0xD012, "IRQ": 0xFFFE, "CHRGET": 0x73, "SETLFS": 0xFFBA, "SPNTRN": 0x07F8,
	} {
		h := s.ByName(name)
		if addr == 0 {
			if len(h) != 0 {
				t.Errorf("%s should be unknown", name)
			}
			continue
		}
		if len(h) == 0 || h[0].Addr() != addr {
			t.Errorf("ByName(%s) = %+v, want %s", name, h, hex4(addr))
		}
	}
	if h := s.ByName("MEMSIZ"); len(h) != 2 {
		t.Errorf("MEMSIZ should name two cells, got %d", len(h))
	}
	if len(s.ByName("CHROUT")) != 1 {
		t.Errorf("CHROUT is ambiguous")
	}
}

func TestUnknownMachine(t *testing.T) {
	if _, ok := For("nosuchmachine"); ok {
		t.Error("a made-up machine has data")
	}
	if len(IDs()) == 0 {
		t.Error("no machines")
	}
	if Default() == nil {
		t.Error("no default set")
	}
}
