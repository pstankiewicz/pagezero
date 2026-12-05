package memdoc

import (
	"sort"

	"pagezero/internal/machine"
)

// LayerDoc is what one layer says about a cell.
type LayerDoc struct {
	Layer Layer
	Entry *Entry
	// Addr is the address the entry is looked up at: the address itself, or
	// the register it repeats when the address is in a mirror area.
	Addr uint16
}

// Offset is the position of the cell inside the entry's range.
func (d LayerDoc) Offset() int { return int(d.Addr) - int(d.Entry.Lo) }

// Role is what the CPU sees at a cell for one setting of the processor port.
type Role struct {
	// Port is the processor port value that counts (only the bits of the
	// machine's PortMask): 0-7 on the C64.
	Port byte
	// Read is the layer a CPU read comes from, and Write the layer a write
	// goes to (a write to a ROM goes to the RAM under it).
	Read, Write Layer
	// Doc is the documentation of the Read layer; its Entry is nil when the
	// data has none (a bug that a test looks for).
	Doc LayerDoc
}

// Cell is the documentation of one address.
type Cell struct {
	Addr uint16
	// Mirror is set when the address is in a mirror area and is not the
	// first block of it.
	Mirror *Mirror
	// Folded is the address of the register Addr repeats (Addr itself when
	// it is not a mirror).
	Folded uint16
	// Chip names the device of a mirror area ("VIC-II"), "" otherwise.
	Chip string
	// Docs has one item for each layer that documents the cell, in layer
	// order. The layers of the I/O area use Folded, the others Addr.
	Docs []LayerDoc
	// Roles has one item for each setting of the processor port, in port
	// order; DefaultPort is the setting after power-on.
	Roles       []Role
	DefaultPort byte
}

// Doc returns the documentation of a layer at the cell.
func (c *Cell) Doc(l Layer) (LayerDoc, bool) {
	for _, d := range c.Docs {
		if d.Layer == l {
			return d, true
		}
	}
	return LayerDoc{}, false
}

// Name is the code name of the cell: the name of the entry the CPU sees at
// the power-on setting, else of the first layer that has one.
func (c *Cell) Name() string {
	for _, r := range c.Roles {
		if r.Port == c.DefaultPort && r.Doc.Entry != nil && r.Doc.Entry.Name != "" {
			return r.Doc.Entry.Name
		}
	}
	for _, d := range c.Docs {
		if d.Entry.Name != "" {
			return d.Entry.Name
		}
	}
	return ""
}

// find returns the entry of a layer that holds addr.
func (s *Set) find(l Layer, addr uint16) *Entry {
	es := s.layers[l]
	i := sort.Search(len(es), func(i int) bool { return es[i].Hi >= addr })
	if i < len(es) && es[i].Lo <= addr {
		return es[i]
	}
	return nil
}

// mirrorOf returns the mirror area of the I/O layer that holds addr.
func (s *Set) mirrorOf(addr uint16) *Mirror {
	for i := range s.mirrors {
		m := &s.mirrors[i]
		if m.Layer == LayerIO && addr >= m.Lo && addr <= m.Hi {
			return m
		}
	}
	return nil
}

// visible returns the layer the CPU reads at addr for a setting of the
// processor port, from the machine's memory model.
func visible(p machine.Profile, port byte, addr uint16) Layer {
	for _, a := range p.Memory.ROMs {
		if uint32(addr) >= a.Start && uint32(addr) < a.End && a.VisibleAt(port, p.Memory.PortMask) {
			return Layer(a.ID)
		}
	}
	return LayerRAM
}

// Cell documents an address.
func (s *Set) Cell(addr uint16) Cell {
	c := Cell{Addr: addr, Folded: addr}
	if m := s.mirrorOf(addr); m != nil {
		c.Chip = m.Chip
		if f := m.Fold(addr); f != addr {
			c.Mirror, c.Folded = m, f
		}
	}
	for _, l := range layerOrder {
		a := addr
		if l == LayerIO {
			a = c.Folded
		}
		if e := s.find(l, a); e != nil {
			c.Docs = append(c.Docs, LayerDoc{Layer: l, Entry: e, Addr: a})
		}
	}
	mem := s.Profile.Memory
	c.DefaultPort = mem.DefaultPort & mem.PortMask
	for port := 0; port <= int(mem.PortMask); port++ {
		r := Role{Port: byte(port)}
		r.Read = visible(s.Profile, byte(port), addr)
		r.Write = r.Read
		if r.Read != LayerIO && r.Read != LayerRAM {
			r.Write = LayerRAM
		}
		if d, ok := c.Doc(r.Read); ok {
			r.Doc = d
		}
		c.Roles = append(c.Roles, r)
	}
	return c
}
