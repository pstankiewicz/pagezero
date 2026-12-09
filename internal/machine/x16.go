package machine

import "pagezero/internal/x16"

// X16ID is the ID of the Commander X16 profile.
const X16ID = "x16"

// Emulators of a profile (Profile.Emulator).
const (
	// EmulatorVICE is the default: a VICE program (x64sc, xvic, ...)
	// driven through its binary monitor.
	EmulatorVICE = ""
	// EmulatorX16 is x16emu, the Commander X16 emulator. It has no remote
	// monitor: PageZero starts it with the program and leaves debugging to
	// its built-in debugger (-debug).
	EmulatorX16 = "x16emu"
)

// X16 is the Commander X16 (65C02 at 8 MHz, VERA, BASIC V2 with the X16's
// own words, emulator x16emu). The fixed RAM is $0000-$9EFF, the I/O area
// $9F00-$9FFF, then two windows: 8 KB of banked RAM at $A000 (bank in $00)
// and 16 KB of banked ROM at $C000 (bank in $01). The memory model shows the
// windows as such; which bank is in them is not modelled.
var X16 = Profile{
	ID:         X16ID,
	Name:       "Commander X16",
	ShortName:  "X16",
	Runs:       true,
	Emulator:   EmulatorX16,
	CPU:        "65c02",
	ViceBinary: "x16emu", // found through [vice] x16, like the VICE programs
	BasicStart: x16.BasicStart,
	BasicEnd:   x16.BasicEnd,
	// The X16's linker places BASIC's zero page pointers; the guide does
	// not fix their addresses, so none are claimed (an empty range).
	BasicPointersLo: 1,
	BasicPointersHi: 0,
	ScreenLineChars: 80, // one line of the default 80 x 60 screen
	BasicDialect:    "x16",
	IO:              x16.Chips(),
	Describe:        x16.Describe,
	// The VERA's VGA timing (640 x 480 at 60 Hz, 800 dots by 525 lines)
	// at the CPU's 8 MHz: 254 cycles a line. There is no PAL or NTSC
	// variant of the CPU timing.
	PAL:  Timing{Name: "VGA", CyclesPerLine: 254, Lines: 525},
	NTSC: Timing{Name: "VGA", CyclesPerLine: 254, Lines: 525},
	Memory: Memory{
		Size: 0x10000,
		ROMs: []ROMArea{
			{ID: "io", Start: 0x9F00, End: 0xA000, Visible: banked},
			{ID: "rombank", Start: 0xC000, End: 0x10000, Visible: banked},
		},
		Reserved: []Region{
			{ID: "zeropage", Start: 0x0000, End: 0x0100},
			{ID: "stack", Start: 0x0100, End: 0x0200},
			{ID: "system", Start: 0x0200, End: 0x0400},
			{ID: "rambank", Start: 0xA000, End: 0xC000},
		},
	},
}
