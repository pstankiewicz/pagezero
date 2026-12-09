package prgimport

import (
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/m6502"
	"pagezero/internal/memdoc"
)

// layerRank orders the memdoc layers: the first entry that holds an address
// names it. RAM and the I/O area come first, the ROMs after them.
var layerRank = map[memdoc.Layer]int{
	memdoc.LayerRAM: 0, memdoc.LayerIO: 1, memdoc.LayerColor: 2, memdoc.LayerExpIO: 3,
	memdoc.LayerKERNAL: 4, memdoc.LayerBASIC: 5, memdoc.LayerROMBank: 6, memdoc.LayerChar: 7, memdoc.LayerCart: 8,
}

// namer gives names to addresses outside the program from the memory
// documentation of the machine (EXTCOL, CHROUT, CINV ...).
type namer struct {
	ents []*memdoc.Entry
	// used is every name handed out with the address it stands for; a name
	// is never given to two addresses.
	used map[string]uint16
	// taken are names the program's own labels have (lower case).
	taken map[string]bool
}

// newNamer reads the documentation of a machine; without any it names
// nothing.
func newNamer(machineID string, taken map[string]bool) *namer {
	n := &namer{used: map[string]uint16{}, taken: taken}
	set, ok := memdoc.For(machineID)
	if !ok {
		return n
	}
	for _, e := range set.Entries() {
		if usableName(e.Name) {
			n.ents = append(n.ents, e)
		}
	}
	sort.SliceStable(n.ents, func(i, j int) bool {
		ri, rj := layerRank[n.ents[i].Layer], layerRank[n.ents[j].Layer]
		if ri != rj {
			return ri < rj
		}
		return n.ents[i].Lo < n.ents[j].Lo
	})
	return n
}

// usableName says whether a documentation name can be a label in every
// assembler: letters, digits and underscores, not starting with a digit,
// longer than one character and no mnemonic.
func usableName(s string) bool {
	if len(s) < 2 || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9'
		if !ok {
			return false
		}
	}
	return !m6502.IsMnemonic(strings.ToLower(s))
}

// offsetKinds are the kinds of cell whose names stand for a whole area, so
// that an address inside it is written NAME+offset: registers, pointers,
// vectors, buffers and the screen. A routine does not get such a name.
var offsetKinds = map[string]bool{"reg": true, "ptr": true, "var": true, "vec": true, "buf": true, "screen": true, "color": true, "sprptr": true, "stack": true, "sys": true}

// name returns the expression for an address ("EXTCOL", "SCREEN+40") and
// the names it needs defined.
func (n *namer) name(addr uint16) (expr string, define map[string]uint16, ok bool) {
	for _, e := range n.ents {
		if addr < e.Lo || addr > e.Hi {
			continue
		}
		if n.taken[strings.ToLower(e.Name)] {
			continue
		}
		off := int(addr) - int(e.Lo)
		if off > 0 && !offsetKinds[e.Kind] {
			continue
		}
		if at, used := n.used[e.Name]; used && at != e.Lo {
			continue
		}
		n.used[e.Name] = e.Lo
		if off == 0 {
			return e.Name, map[string]uint16{e.Name: e.Lo}, true
		}
		return fmt.Sprintf("%s+%d", e.Name, off), map[string]uint16{e.Name: e.Lo}, true
	}
	return "", nil, false
}

// equates writes the definitions of the names handed out, in address order.
func (n *namer) equates(machineName string) []byte {
	type kv struct {
		name string
		addr uint16
	}
	var list []kv
	for k, v := range n.used {
		list = append(list, kv{k, v})
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].addr != list[j].addr {
			return list[i].addr < list[j].addr
		}
		return list[i].name < list[j].name
	})
	var b strings.Builder
	fmt.Fprintf(&b, "; Names of %s addresses the program uses. They come from PageZero's\n", machineName)
	b.WriteString("; memory documentation; the program's bytes do not depend on them.\n\n")
	w := 0
	for _, e := range list {
		w = max(w, len(e.name))
	}
	for _, e := range list {
		// ACME takes a value written with four digits for a 16-bit address,
		// even when it is below $100: a zero page name has two.
		val := fmt.Sprintf("$%04X", e.addr)
		if e.addr < 0x100 {
			val = fmt.Sprintf("$%02X", e.addr)
		}
		fmt.Fprintf(&b, "%-*s = %s\n", w, e.name, val)
	}
	return []byte(b.String())
}
