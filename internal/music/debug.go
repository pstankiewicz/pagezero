package music

import (
	"fmt"
	"sort"

	"pagezero/internal/vice"
)

// MaxChips bounds the SID chips shown at a stop.
const MaxChips = 4

// ChipAddrs lists the SID chip addresses the tunes use, $D400 always first
// and each address once, at most MaxChips. They are the chips whose
// registers the debugger shows at a stop. more are further chips the project
// lists itself (sid_chips).
func ChipAddrs(infos []*Info, more ...uint16) []uint16 {
	seen := map[uint16]bool{0xD400: true}
	extra := []uint16{}
	for _, a := range more {
		if !seen[a] {
			seen[a] = true
			extra = append(extra, a)
		}
	}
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

// PlayerTune is a tune as the profiler sees it: its memory and its entry
// points, under the name the project gives it.
type PlayerTune struct {
	Name       string
	Range      Range
	Init, Play uint16
}

// PlayerTunes returns the tunes for the profiler and the raster timeline:
// time spent in a tune's memory is attributed to the tune. names[i] names
// infos[i] (the project's name of the entry); an empty or missing name falls
// back to the tune's file name. Nil tunes and tunes with no memory are
// skipped.
func PlayerTunes(infos []*Info, names []string) []PlayerTune {
	var out []PlayerTune
	for i, in := range infos {
		if in == nil || in.End <= in.Load {
			continue
		}
		name := in.Name
		if i < len(names) && names[i] != "" {
			name = names[i]
		}
		out = append(out, PlayerTune{Name: name, Range: Range{in.Load, in.End}, Init: in.Init, Play: in.Play})
	}
	return out
}

// PlayEntry returns the address of the tune's play routine, the one to
// measure for the player's time in raster lines; false when the tune has none.
func (i *Info) PlayEntry() (uint16, bool) { return i.Play, i.Play != 0 }

// ChipError says why the SID chips of a run cannot be set up for VICE.
type ChipError struct {
	// Many: more extra chips than VICE has (Count of them, Max allowed).
	Many       bool
	Count, Max int
	// Otherwise: Addr, named by the tune Tune, is not an address VICE takes.
	Addr uint16
	Tune string
}

func (e *ChipError) Error() string {
	if e.Many {
		return fmt.Sprintf("music: %d extra SID chips, VICE has at most %d", e.Count, e.Max)
	}
	return fmt.Sprintf("music: the SID chip at $%04X (%s) is not an address VICE takes", e.Addr, e.Tune)
}

// ExtraChips returns the SID chips VICE needs besides the one at $D400 for a
// run of a project: the addresses the project lists (sid_chips) first, then
// the extra chips of its tunes in the order of their headers, each once. It
// refuses an address VICE does not take (a header can name any multiple of
// $10) and more chips than VICE has, with a *ChipError.
func ExtraChips(setting []uint16, infos []*Info) ([]uint16, error) {
	var out []uint16
	seen := map[uint16]bool{0xD400: true}
	add := func(a uint16, tune string) error {
		if seen[a] {
			return nil
		}
		seen[a] = true
		if !vice.ValidSIDAddress(a) {
			return &ChipError{Addr: a, Tune: tune}
		}
		out = append(out, a)
		return nil
	}
	for _, a := range setting {
		if err := add(a, "sid_chips"); err != nil {
			return nil, err
		}
	}
	for _, in := range infos {
		if in == nil {
			continue
		}
		for _, a := range in.SIDs {
			if err := add(a, in.Name); err != nil {
				return nil, err
			}
		}
	}
	if len(out) > vice.MaxExtraSIDs {
		return nil, &ChipError{Many: true, Count: len(out), Max: vice.MaxExtraSIDs}
	}
	return out, nil
}
