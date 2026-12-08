package machine

import (
	"sort"

	"pagezero/internal/vic20"
)

// VIC20ID is the ID of the VIC-20 profile.
const VIC20ID = "vic20"

// VIC20 is the Commodore VIC-20 without a RAM expansion (VICE xvic). Use
// VIC20For for the other expansions.
var VIC20 = vic20Profile(vic20.Unexpanded)

// vic20Profile builds the VIC-20 profile of an expansion that
// vic20.LayoutOf knows.
func vic20Profile(e vic20.Expansion) Profile {
	l, ok := vic20.LayoutOf(e)
	if !ok {
		panic("machine: unknown VIC-20 expansion " + string(e))
	}
	p := Profile{
		ID:              VIC20ID,
		Name:            "Commodore VIC-20",
		ShortName:       "VIC-20",
		Runs:            true,
		ViceBinary:      "xvic",
		ViceModel:       "vic20pal",
		ViceModelNTSC:   "vic20ntsc",
		Expansion:       string(l.Expansion),
		ViceMemory:      l.ViceMemory,
		BasicStart:      l.BasicStart,
		BasicEnd:        l.BasicEnd,
		BasicPointersLo: 0x2B, // TXTTAB
		BasicPointersHi: 0x38, // MEMSIZ, high byte
		ScreenLineChars: 88,   // four screen lines of 22 characters
		BasicDialect:    "v2",
		IO:              vic20.Chips(),
		Describe:        l.Describe,
		// The 6561 (PAL) and the 6560 (NTSC). The VIC reads memory in the
		// other half of the clock cycle, so no line steals CPU cycles.
		PAL:  Timing{Name: "PAL", CyclesPerLine: 71, Lines: 312},
		NTSC: Timing{Name: "NTSC", CyclesPerLine: 65, Lines: 261},
	}
	const always = 1 // visible with the only port value, 0
	m := Memory{
		Size:  0x10000,
		Fixed: true,
		ROMs: []ROMArea{
			{ID: "char", Start: 0x8000, End: 0x9000, Visible: always},
			{ID: "io", Start: 0x9000, End: 0x9400, Visible: always},
			{ID: "color", Start: 0x9400, End: 0x9800, Visible: always},
			{ID: "expio", Start: 0x9800, End: 0xA000, Visible: always},
			{ID: "basic", Start: 0xC000, End: 0xE000, Visible: always},
			{ID: "kernal", Start: 0xE000, End: 0x10000, Visible: always},
		},
		Reserved: []Region{
			{ID: "zeropage", Start: 0x0000, End: 0x0100},
			{ID: "stack", Start: 0x0100, End: 0x0200},
			{ID: "system", Start: 0x0200, End: 0x0400},
			{ID: "screen", Start: uint32(l.Screen), End: uint32(l.Screen) + 0x200},
		},
		ScreenDefault: uint32(l.Screen),
		ScreenSize:    vic20.ScreenSize,
		CharsetSize:   2048,
	}
	// Where the expansion has no RAM, nothing the program puts there stays.
	for _, r := range l.Empty() {
		m.ROMs = append(m.ROMs, ROMArea{ID: "nomem", Start: r.Start, End: r.End, Visible: always})
	}
	sort.SliceStable(m.ROMs, func(i, j int) bool { return m.ROMs[i].Start < m.ROMs[j].Start })
	p.Memory = m
	return p
}

// VIC20For returns the VIC-20 profile with a RAM expansion: "none" (or ""),
// "3k", "8k", "16k", "24k" or "32k". False for any other value.
func VIC20For(expansion string) (Profile, bool) {
	if expansion == "" {
		expansion = string(vic20.Unexpanded)
	}
	if _, ok := vic20.LayoutOf(vic20.Expansion(expansion)); !ok {
		return Profile{}, false
	}
	return vic20Profile(vic20.Expansion(expansion)), true
}

// Expansions returns the RAM expansions of the machine with the given ID,
// smallest first, or nil when it has none.
func Expansions(id string) []string {
	if id != VIC20ID {
		return nil
	}
	var out []string
	for _, e := range vic20.Expansions() {
		out = append(out, string(e))
	}
	return out
}

// TargetFor returns the profile of a machine a project may name, with its
// RAM expansion (see VIC20For). A machine without expansions takes only "".
func TargetFor(id, expansion string) (Profile, bool) {
	if id == VIC20ID {
		return VIC20For(expansion)
	}
	if expansion != "" {
		return Profile{}, false
	}
	return Target(id)
}

// IsC64 reports whether the profile is the C64's: what only a C64 has (the
// SID, sprites, the VIC-II's graphics modes, cartridges, BASIC extensions,
// the Ultimate) is offered for it alone.
func (p Profile) IsC64() bool { return p.ID == C64.ID }
