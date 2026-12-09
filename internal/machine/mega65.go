package machine

import "pagezero/internal/mega65"

// MEGA65ID is the ID of the MEGA65 profile.
const MEGA65ID = "mega65"

// EmulatorMEGA65 is Xemu's xmega65, the MEGA65 emulator. Its only remote
// interface is a serial-monitor socket with one breakpoint, so PageZero
// runs programs in it and does not debug them (see docs/manual.md).
const EmulatorMEGA65 = "xmega65"

// CPU45GS02 is Profile.CPU of the MEGA65.
const CPU45GS02 = "45gs02"

// MEGA65 is the MEGA65 in its own mode (45GS02, VIC-IV, BASIC 65 at $2001,
// emulator xmega65). The memory model is the CPU's 64 KB view of bank 0 as
// BASIC 65 maps it: the I/O area at $D000 and the KERNAL at $E000. The
// 28-bit address space (384 KB of chip RAM, attic RAM, the 32 KB colour RAM)
// is reached through MAP, DMA and the [zp],Z mode and is not modelled.
var MEGA65 = Profile{
	ID:         MEGA65ID,
	Name:       "MEGA65",
	ShortName:  "MEGA65",
	Runs:       true,
	Emulator:   EmulatorMEGA65,
	CPU:        CPU45GS02,
	ViceBinary: "xmega65", // found through [vice] mega65, like the VICE programs
	BasicStart: mega65.BasicStart,
	BasicEnd:   mega65.BasicEnd,
	// BASIC 65's zero page pointers are not documented byte by byte for
	// programs; none are claimed (an empty range).
	BasicPointersLo: 1,
	BasicPointersHi: 0,
	ScreenLineChars: 160, // BASIC 65 takes lines of two 80-column screen rows
	BasicDialect:    "basic65",
	IO:              mega65.Chips(),
	Describe:        mega65.Describe,
	// The CPU at 40.5 MHz against the VIC-IV's raster: 624 lines of
	// 1298 cycles at 50 Hz, 526 lines of 1283 cycles at 60 Hz (rounded).
	PAL:  Timing{Name: "PAL", CyclesPerLine: 1298, Lines: 624},
	NTSC: Timing{Name: "NTSC", CyclesPerLine: 1283, Lines: 526},
	Memory: Memory{
		Size: 0x10000,
		ROMs: []ROMArea{
			{ID: "io", Start: 0xD000, End: 0xE000, Visible: banked},
			{ID: "kernal", Start: 0xE000, End: 0x10000, Visible: banked},
		},
		Reserved: []Region{
			{ID: "zeropage", Start: 0x0000, End: 0x0100},
			{ID: "stack", Start: 0x0100, End: 0x0200},
			{ID: "system", Start: 0x0200, End: 0x0800},
			{ID: "screen", Start: 0x0800, End: 0x1000},
		},
	},
}
