package music

import "sort"

// MaxChips bounds the SID chips shown at a stop.
const MaxChips = 4

// ChipAddrs lists the SID chip addresses the tunes use, $D400 always first
// and each address once, at most MaxChips. They are the chips whose
// registers the debugger shows at a stop.
func ChipAddrs(infos []*Info) []uint16 {
	seen := map[uint16]bool{0xD400: true}
	extra := []uint16{}
	for _, in := range infos {
		if in == nil {
			continue
		}
		for _, a := range in.SIDs {
			if !seen[a] {
				seen[a] = true
				extra = append(extra, a)
			}
		}
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i] < extra[j] })
	out := append([]uint16{0xD400}, extra...)
	if len(out) > MaxChips {
		out = out[:MaxChips]
	}
	return out
}

// Range is a stretch of memory, [Start, End).
type Range struct{ Start, End uint32 }

// PlayerRanges returns the memory of the tunes: the code there is the music
// player, which the profiler and the raster timeline count apart from the
// rest of the program (a routine in a music segment of the memory map is the
// player whatever it is called).
func PlayerRanges(infos []*Info) []Range {
	var out []Range
	for _, in := range infos {
		if in != nil && in.End > in.Load {
			out = append(out, Range{in.Load, in.End})
		}
	}
	return out
}

// PlayEntry returns the address of the tune's play routine, the one to
// measure for the player's time in raster lines; false when the tune has none.
func (i *Info) PlayEntry() (uint16, bool) { return i.Play, i.Play != 0 }
