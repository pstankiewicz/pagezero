// Package machine describes the Commodore machines PageZero targets.
//
// Everything that depends on the machine (memory map, BASIC start address,
// emulator binary, video timing) lives in a Profile so the core never
// hard-codes C64 facts. Only the C64 is defined today; C128, VIC-20 and Plus/4
// are added by registering more profiles.
package machine

import "sort"

// Timing is the video timing of one TV standard.
type Timing struct {
	Name          string // "PAL" or "NTSC"
	CyclesPerLine int    // CPU cycles in one raster line
	Lines         int    // raster lines per frame

	// BadlineCycles is the CPU cycles a badline takes away from the line
	// (the VIC-II reads 40 character pointers and the CPU is held back; the
	// 3 cycles before count too, since only write cycles may run in them:
	// a worst-case figure). BadlineEvery is the distance of badlines inside
	// the display window: one line in 8.
	BadlineCycles int
	BadlineEvery  int
}

// BadlineFreeCycles is the CPU cycles per raster line on average inside the
// display window, with the cost of badlines spread over the lines.
func (t Timing) BadlineFreeCycles() float64 {
	if t.BadlineEvery <= 0 {
		return float64(t.CyclesPerLine)
	}
	return float64(t.CyclesPerLine) - float64(t.BadlineCycles)/float64(t.BadlineEvery)
}

// CyclesPerFrame returns the CPU cycles in one video frame.
func (t Timing) CyclesPerFrame() int { return t.CyclesPerLine * t.Lines }

// ToLines converts CPU cycles to raster lines (cycles per line, not rounded).
func (t Timing) ToLines(cycles uint64) float64 {
	if t.CyclesPerLine <= 0 {
		return 0
	}
	return float64(cycles) / float64(t.CyclesPerLine)
}

// ToFrames converts CPU cycles to video frames (not rounded).
func (t Timing) ToFrames(cycles uint64) float64 {
	if f := t.CyclesPerFrame(); f > 0 {
		return float64(cycles) / float64(f)
	}
	return 0
}

// Profile describes one machine.
type Profile struct {
	ID         string // stable identifier used in project files, e.g. "c64"
	Name       string // display name
	ViceBinary string // VICE emulator program name, e.g. "x64sc"
	BasicStart uint16 // load address of a BASIC program
	PAL        Timing
	NTSC       Timing
}

// C64 is the Commodore 64 (VICE x64sc).
var C64 = Profile{
	ID:         "c64",
	Name:       "Commodore 64",
	ViceBinary: "x64sc",
	BasicStart: 0x0801,
	PAL:        Timing{Name: "PAL", CyclesPerLine: 63, Lines: 312, BadlineCycles: 43, BadlineEvery: 8},
	NTSC:       Timing{Name: "NTSC", CyclesPerLine: 65, Lines: 263, BadlineCycles: 43, BadlineEvery: 8},
}

var registry = map[string]Profile{C64.ID: C64}

// Get returns the profile with the given ID.
func Get(id string) (Profile, bool) {
	p, ok := registry[id]
	return p, ok
}

// Default returns the profile used when a project names none.
func Default() Profile { return C64 }

// IDs returns the known machine IDs in sorted order.
func IDs() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
