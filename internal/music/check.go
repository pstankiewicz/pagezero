package music

import (
	"sort"

	"pagezero/internal/machine"
	"pagezero/internal/memmap"
)

// MaxConflicts bounds the list Conflicts returns.
const MaxConflicts = 64

// Conflict is a stretch of the tune's memory that something else uses.
type Conflict struct {
	// With is the name of the other segment, or the ID of the machine region
	// ("zeropage", "stack", "system"); Reserved says it is a region.
	With       string
	Reserved   bool
	Start, End uint32 // [Start, End)
}

// Conflicts lists what the tune's memory overlaps among the other segments
// of the memory map (the program, data, graphics, other tunes) and the
// reserved regions of the machine. A segment that is the tune itself is the
// caller's to leave out (same name and same range).
func (i *Info) Conflicts(others []memmap.Segment, p machine.Profile) []Conflict {
	var out []Conflict
	add := func(c Conflict) {
		if len(out) < MaxConflicts {
			out = append(out, c)
		}
	}
	for _, s := range others {
		if s.Start == i.Load && s.End == i.End && s.Kind == memmap.KindMusic {
			continue
		}
		lo, hi := max(i.Load, s.Start), min(i.End, s.End)
		if lo < hi {
			add(Conflict{With: s.Name, Start: lo, End: hi})
		}
	}
	for _, r := range p.Memory.Reserved {
		lo, hi := max(i.Load, r.Start), min(i.End, r.End)
		if lo < hi {
			add(Conflict{With: r.ID, Reserved: true, Start: lo, End: hi})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Start < out[b].Start })
	return out
}

// UnderROM lists the ROM areas that cover the tune's memory with the
// processor port at its power-on value: a tune there runs only when the ROM
// is banked out.
func (i *Info) UnderROM(p machine.Profile) []string {
	var ids []string
	for _, r := range memmap.Banking(p, p.Memory.DefaultPort) {
		if r.Visible && i.Load < r.End && r.Start < i.End {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// FreePage looks for a page to relocate the tune to: the lowest page from
// $08 whose range for the tune's size is free of the other segments, the
// reserved regions and the ROM areas that are visible at power on. It
// returns the page (the high byte of the new load address) and false when
// there is none. The tune's own current range counts as free.
func (i *Info) FreePage(others []memmap.Segment, p machine.Profile) (byte, bool) {
	n := uint32(i.Pages())
	if n == 0 {
		return 0, false
	}
	size := p.Memory.Size
	if size == 0 || size > 0x10000 {
		size = 0x10000
	}
	var busy []memmap.Segment
	for _, s := range others {
		if s.Start == i.Load && s.End == i.End && s.Kind == memmap.KindMusic {
			continue
		}
		busy = append(busy, s)
	}
	for _, r := range p.Memory.Reserved {
		busy = append(busy, memmap.Segment{Start: r.Start, End: r.End})
	}
	for _, r := range memmap.Banking(p, p.Memory.DefaultPort) {
		if r.Visible {
			busy = append(busy, memmap.Segment{Start: r.Start, End: r.End})
		}
	}
	for page := uint32(0x08); page+n <= size>>8; page++ {
		lo, hi := page<<8, (page+n)<<8
		free := true
		for _, s := range busy {
			if lo < s.End && s.Start < hi {
				free = false
				break
			}
		}
		if free {
			return byte(page), true
		}
	}
	return 0, false
}
