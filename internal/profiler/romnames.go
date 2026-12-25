package profiler

import (
	"fmt"
	"sort"
	"sync"

	"pagezero/internal/memdoc"
)

// ROM routine names for a profile: code outside the project is named after
// the documented ROM routine that holds it (PTRGET, CHRGET), from the memory
// cell documentation (internal/memdoc). The routines are the documented code
// ranges; an unnamed range that follows a named one directly (only code in
// between, at most $100 bytes from its start) is part of that routine, as
// "PTRGET" covers its name reader at $B092 (a pointer or variable cell in
// between, like TXTPTR inside CHRGET, does not end it). A range with no such name is
// called by its first address ("$EA31").

// ROMNamer is a [Source] that also names code outside the project.
type ROMNamer interface {
	// ROMRoutine gives the name and the first address of the ROM routine
	// that holds addr.
	ROMRoutine(addr uint16) (name string, start uint16, ok bool)
}

// ROMNames names the routines of one machine's ROMs (and of the code the
// ROMs copy to RAM, such as CHRGET at $0073).
type ROMNames struct {
	layer func(addr uint16) memdoc.Layer // the layer the CPU sees at addr by default
	by    map[memdoc.Layer][]romRange
}

type romRange struct {
	lo, hi uint16
	name   string
	start  uint16
}

// maxROMInherit is how far an unnamed range may lie from the start of the
// named routine it joins.
const maxROMInherit = 0x100

var (
	c64ROMOnce  sync.Once
	c64ROMNames *ROMNames
)

// C64ROMNames returns the names of the C64's BASIC and KERNAL routines with
// the default banking ($A000-$BFFF BASIC, $E000-$FFFF KERNAL); nil when the
// documentation cannot be read.
func C64ROMNames() *ROMNames {
	c64ROMOnce.Do(func() {
		set, ok := memdoc.For("c64")
		if !ok {
			return
		}
		c64ROMNames = newROMNames(set.Entries(), func(a uint16) memdoc.Layer {
			switch {
			case a >= 0xA000 && a <= 0xBFFF:
				return memdoc.LayerBASIC
			case a >= 0xE000:
				return memdoc.LayerKERNAL
			}
			return memdoc.LayerRAM
		})
	})
	return c64ROMNames
}

func codeKind(k string) bool { return k == "code" || k == "jmp" }

func newROMNames(entries []*memdoc.Entry, layer func(uint16) memdoc.Layer) *ROMNames {
	r := &ROMNames{layer: layer, by: map[memdoc.Layer][]romRange{}}
	per := map[memdoc.Layer][]*memdoc.Entry{}
	for _, e := range entries {
		per[e.Layer] = append(per[e.Layer], e)
	}
	for l, es := range per {
		sort.Slice(es, func(i, j int) bool { return es[i].Lo < es[j].Lo })
		var out []romRange
		curName, curStart, have := "", uint16(0), false
		prevHi, prevCode := -2, false
		for _, e := range es {
			if !codeKind(e.Kind) {
				// A pointer or variable cell inside code (TXTPTR is the
				// operand inside CHRGET) does not end the routine.
				if e.Kind != "ptr" && e.Kind != "var" {
					have, prevCode = false, false
				}
				prevHi = int(e.Hi)
				continue
			}
			switch {
			case e.Name != "":
				curName, curStart, have = e.Name, e.Lo, true
			case have && prevCode && prevHi+1 == int(e.Lo) && int(e.Lo)-int(curStart) <= maxROMInherit:
				// part of the named routine before it
			default:
				curName, curStart, have = fmt.Sprintf("$%04X", e.Lo), e.Lo, false
			}
			out = append(out, romRange{lo: e.Lo, hi: e.Hi, name: curName, start: curStart})
			prevHi, prevCode = int(e.Hi), true
		}
		r.by[l] = out
	}
	return r
}

// ROMRoutine implements [ROMNamer].
func (r *ROMNames) ROMRoutine(addr uint16) (string, uint16, bool) {
	if r == nil {
		return "", 0, false
	}
	rs := r.by[r.layer(addr)]
	i := sort.Search(len(rs), func(i int) bool { return rs[i].hi >= addr })
	if i < len(rs) && rs[i].lo <= addr {
		return rs[i].name, rs[i].start, true
	}
	return "", 0, false
}

// WithROM sets the ROM names and returns the source.
func (s *InfoSource) WithROM(r *ROMNames) *InfoSource {
	s.ROM = r
	return s
}

// ROMRoutine implements [ROMNamer].
func (s *InfoSource) ROMRoutine(addr uint16) (string, uint16, bool) {
	if s == nil || s.ROM == nil {
		return "", 0, false
	}
	return s.ROM.ROMRoutine(addr)
}
