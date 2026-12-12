// Package machine describes the Commodore machines PageZero knows.
//
// Everything that depends on the machine lives in a Profile so the core never
// hard-codes C64 facts: the BASIC text area and dialect, the VICE emulator,
// the video timing, the memory model, the I/O registers, the short memory map
// of the hover and the graphics modes of the debugger's Graphics tab. The
// long per-cell documentation (package memdoc) is registered under the
// profile's ID.
//
// The C64, the VIC-20, the Plus/4 (BASIC 3.5) and the C128 (BASIC 7.0, C128
// mode) are targets: projects build, run and debug for them. A VIC-20
// profile depends on its RAM expansion (see VIC20For): the BASIC start, the
// screen and the memory model move with it. A profile without Runs would be
// syntax only; none is today.
package machine

import (
	"sort"

	c64io "pagezero/internal/c64/io"
	"pagezero/internal/c64/memgfx"
	c64memmap "pagezero/internal/c64/memmap"
)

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
	ID        string // stable identifier used in project files, e.g. "c64"
	Name      string // display name
	ShortName string // name in short texts such as a hover ("C64")
	// Runs says PageZero builds, runs and debugs programs for the machine,
	// so a project may name it. A profile without it is syntax only.
	Runs bool
	// ViceBinary is the VICE emulator program ("x64sc"), ViceModel its
	// -model value for PAL ("c64") and ViceModelNTSC the one for NTSC
	// ("ntsc"), as the emulator's -help lists them.
	ViceBinary, ViceModel, ViceModelNTSC string
	// Expansion is the RAM expansion of a machine that has them (the
	// VIC-20: "none", "3k", ...), "" for the others. ViceMemory is the
	// emulator's -memory value for it, "" when the option is not given.
	Expansion, ViceMemory string
	// Emulator is the kind of emulator: EmulatorVICE ("") or EmulatorX16.
	// ViceBinary is the program name either way.
	Emulator string
	// CPU is the processor of the machine for the assemblers: "" for the
	// 6502 family's NMOS parts (6502, 6510, 7501, 8502), "65c02" for the
	// 65C02.
	CPU string
	// ViceArgs are fixed emulator options the machine needs (the C128:
	// +go64, so a saved C64-mode setting never starts it as a C64). They
	// come from the profile, never from a project file.
	ViceArgs []string

	// BasicStart is the load address of a BASIC program (TXTTAB after a
	// reset). BasicStartAlt are other addresses a BASIC program of the
	// machine is saved at (the C128 after GRAPHIC moved the text: $4001).
	BasicStart    uint16
	BasicStartAlt []uint16
	// BasicEnd is the first address above the BASIC text area.
	BasicEnd uint16
	// BasicPointersLo and BasicPointersHi bound the zero page bytes of the
	// BASIC memory map (from TXTTAB to the high byte of the last pointer).
	BasicPointersLo, BasicPointersHi uint16
	// ScreenLineChars is the longest program line the screen editor takes,
	// as LIST shows it (the number, a space and the text).
	ScreenLineChars int
	// BasicDialect is the ID of the machine's BASIC in package basic: "v2",
	// "basic35", "basic7".
	BasicDialect string

	PAL    Timing
	NTSC   Timing
	Memory Memory
	// IO are the I/O chips in address order, with their registers broken
	// down into bits (debugger panel, hover, completion of register names).
	IO []*c64io.Chip
	// Describe names an address for the hover of a number; nil when the
	// profile has no memory map.
	Describe func(addr uint16) (name, desc string)
	// GfxModes are the ways the debugger's Graphics tab reads memory, in the
	// order the tab cycles through them.
	GfxModes []memgfx.Mode
}

// ViceModelFor is the VICE -model value for PAL, or NTSC when ntsc is set.
func (p Profile) ViceModelFor(ntsc bool) string {
	if ntsc {
		return p.ViceModelNTSC
	}
	return p.ViceModel
}

// Timing returns the PAL timing, or the NTSC one when ntsc is set.
func (p Profile) Timing(ntsc bool) Timing {
	if ntsc {
		return p.NTSC
	}
	return p.PAL
}

// IOAt returns the chip whose address range holds addr and the register
// there. The chip is nil when addr is no I/O address of the machine; the
// register is nil when addr is in a chip's range but no register answers.
func (p Profile) IOAt(addr uint16) (*c64io.Chip, *c64io.Register) {
	for _, c := range p.IO {
		if c.Contains(addr) {
			return c, c.Register(addr)
		}
	}
	return nil, nil
}

// DescribeAddr names an address of the machine's memory map; both are empty
// when nothing is known or the profile has no memory map.
func (p Profile) DescribeAddr(addr uint16) (name, desc string) {
	if p.Describe == nil {
		return "", ""
	}
	return p.Describe(addr)
}

// NextGfxMode is the Graphics tab's mode after m; a mode the profile does
// not have gives its first one, and a profile with no modes gives m.
func (p Profile) NextGfxMode(m memgfx.Mode) memgfx.Mode {
	if len(p.GfxModes) == 0 {
		return m
	}
	for i, x := range p.GfxModes {
		if x == m {
			return p.GfxModes[(i+1)%len(p.GfxModes)]
		}
	}
	return p.GfxModes[0]
}

// IsVICE reports whether the machine runs in a VICE emulator (all but the
// Commander X16).
func (p Profile) IsVICE() bool { return p.Emulator == EmulatorVICE }

// IsBasicStart reports whether a BASIC program of the machine loads at addr.
func (p Profile) IsBasicStart(addr uint16) bool {
	if p.BasicStart != 0 && addr == p.BasicStart {
		return true
	}
	for _, a := range p.BasicStartAlt {
		if a == addr {
			return true
		}
	}
	return false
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
	// Fixed is set when the ROM and I/O areas never hide RAM (the VIC-20
	// has no banking): a program's bytes in such an area are not RAM at
	// all. Its ROMs are visible with every port value.
	Fixed bool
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
	ID:              "c64",
	Name:            "Commodore 64",
	ShortName:       "C64",
	Runs:            true,
	ViceBinary:      "x64sc",
	ViceModel:       "c64",
	ViceModelNTSC:   "ntsc",
	BasicStart:      0x0801,
	BasicEnd:        0xA000,
	BasicPointersLo: 0x2B, // TXTTAB
	BasicPointersHi: 0x38, // MEMSIZ, high byte
	ScreenLineChars: 80,   // two screen lines of 40 characters
	BasicDialect:    "v2",
	IO:              c64io.Chips(),
	Describe:        c64memmap.Describe,
	GfxModes: []memgfx.Mode{memgfx.Chars, memgfx.CharsMulti, memgfx.Sprites,
		memgfx.SpritesMulti, memgfx.Bitmap, memgfx.BitmapMulti},
	PAL:  Timing{Name: "PAL", CyclesPerLine: 63, Lines: 312, BadlineCycles: 43, BadlineEvery: 8},
	NTSC: Timing{Name: "NTSC", CyclesPerLine: 65, Lines: 263, BadlineCycles: 43, BadlineEvery: 8},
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

var registry = map[string]*Profile{C64.ID: &C64, Plus4.ID: &Plus4, C128.ID: &C128, VIC20.ID: &VIC20, X16.ID: &X16, MEGA65.ID: &MEGA65}

// Get returns the profile with the given ID, a target or a syntax profile.
func Get(id string) (Profile, bool) {
	if p, ok := registry[id]; ok {
		return *p, true
	}
	return Profile{}, false
}

// Target returns the profile with the given ID when programs are built and
// run for it: the machines a project may name.
func Target(id string) (Profile, bool) {
	p, ok := Get(id)
	if !ok || !p.Runs {
		return Profile{}, false
	}
	return p, true
}

// Default returns the profile used when a project names none.
func Default() Profile { return C64 }

// IDs returns the IDs of the machines a project may name, sorted.
func IDs() []string {
	var ids []string
	for id, p := range registry {
		if p.Runs {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// All returns every profile, targets and syntax profiles, sorted by ID.
func All() []Profile {
	out := make([]Profile, 0, len(registry))
	for _, p := range registry {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ForBasicStart returns the profile whose BASIC of its own (not BASIC V2)
// loads programs at addr: $1001 the Plus/4, $1C01 and $4001 the C128. The
// C64's $0801 (the X16's too), the VIC-20's addresses and any other address
// give false.
func ForBasicStart(addr uint16) (Profile, bool) {
	if C64.IsBasicStart(addr) {
		return Profile{}, false
	}
	for _, p := range All() {
		if p.BasicDialect != "v2" && p.IsBasicStart(addr) {
			return p, true
		}
	}
	return Profile{}, false
}
