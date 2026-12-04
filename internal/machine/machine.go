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
	Memory     Memory
}

// ROMArea is a ROM or I/O area that can cover RAM in the CPU's view.
type ROMArea struct {
	ID         string // stable identifier: "basic", "kernal", "char", "io"
	Start, End uint32 // [Start, End)
	// Visible has bit n set when the area is visible to the CPU with the
	// masked processor port equal to n (see Memory.PortMask).
	Visible uint16
}

// VisibleAt reports whether the area is visible with the processor port set
// to port, of which only the bits in mask count.
func (a ROMArea) VisibleAt(port, mask byte) bool {
	return a.Visible>>(port&mask)&1 == 1
}

// Region is a named, fixed part of the address space.
type Region struct {
	ID         string // "zeropage", "stack", "system"
	Start, End uint32 // [Start, End)
}

// Memory is the memory model of a machine: what the memory map shows.
type Memory struct {
	Size uint32 // bytes of address space (0x10000)
	// PortAddr is the address of the processor port that selects the ROM
	// banking, PortMask the bits of it that count and DefaultPort its value
	// after power-on.
	PortAddr    uint16
	PortMask    byte
	DefaultPort byte
	ROMs        []ROMArea
	Reserved    []Region // zero page, stack, system variables
	// The VIC sees VICBanks banks of VICBankSize bytes. The bank is chosen
	// by the two low bits of the register VICBankReg, inverted: the value 3
	// means bank 0 (CIA 2 on the C64).
	VICBanks    int
	VICBankSize uint32
	VICBankReg  uint16
	// In the banks whose bit is set in VICCharBanks the VIC sees the
	// character ROM instead of RAM at offsets [VICCharStart, VICCharEnd) of
	// the bank. Both zero: none.
	VICCharStart, VICCharEnd uint32
	VICCharBanks             uint8
	ScreenDefault            uint32 // default text screen address
	ScreenStep, CharsetStep  uint32 // units of the screen and charset address bits of $D018
	ScreenSize               uint32 // bytes of a text screen
	CharsetSize              uint32 // bytes of a character set
}

// C64 is the Commodore 64 (VICE x64sc).
var C64 = Profile{
	ID:         "c64",
	Name:       "Commodore 64",
	ViceBinary: "x64sc",
	BasicStart: 0x0801,
	PAL:        Timing{Name: "PAL", CyclesPerLine: 63, Lines: 312, BadlineCycles: 43, BadlineEvery: 8},
	NTSC:       Timing{Name: "NTSC", CyclesPerLine: 65, Lines: 263, BadlineCycles: 43, BadlineEvery: 8},
	Memory: Memory{
		Size:        0x10000,
		PortAddr:    0x0001,
		PortMask:    7,
		DefaultPort: 0x37,
		// Port bits: 0 LORAM, 1 HIRAM, 2 CHAREN.
		ROMs: []ROMArea{
			{ID: "basic", Start: 0xA000, End: 0xC000, Visible: portTable(func(lo, hi, ch bool) bool { return lo && hi })},
			{ID: "io", Start: 0xD000, End: 0xE000, Visible: portTable(func(lo, hi, ch bool) bool { return (lo || hi) && ch })},
			{ID: "char", Start: 0xD000, End: 0xE000, Visible: portTable(func(lo, hi, ch bool) bool { return (lo || hi) && !ch })},
			{ID: "kernal", Start: 0xE000, End: 0x10000, Visible: portTable(func(lo, hi, ch bool) bool { return hi })},
		},
		Reserved: []Region{
			{ID: "zeropage", Start: 0x0000, End: 0x0100},
			{ID: "stack", Start: 0x0100, End: 0x0200},
			{ID: "system", Start: 0x0200, End: 0x0400},
		},
		VICBanks:      4,
		VICBankSize:   0x4000,
		VICBankReg:    0xDD00,
		VICCharStart:  0x1000,
		VICCharEnd:    0x2000,
		VICCharBanks:  0b0101, // banks 0 and 2
		ScreenDefault: 0x0400,
		ScreenStep:    0x0400,
		CharsetStep:   0x0800,
		ScreenSize:    1000,
		CharsetSize:   2048,
	},
}

// portTable builds the Visible mask of a ROM area from its rule over the
// bits of the processor port.
func portTable(f func(lo, hi, ch bool) bool) uint16 {
	var m uint16
	for n := 0; n < 8; n++ {
		if f(n&1 != 0, n&2 != 0, n&4 != 0) {
			m |= 1 << n
		}
	}
	return m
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
