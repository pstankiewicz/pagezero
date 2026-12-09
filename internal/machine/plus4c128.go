package machine

import (
	"pagezero/internal/c128"
	"pagezero/internal/plus4"
)

// banked is the Visible mask of a ROM area of a machine whose banking is
// not a processor port (the Plus/4's TED switch, the C128's MMU): the
// memory model shows the power-on configuration only, as port value 0.
const banked = 1

// Plus4ID and C128ID are the IDs of the Plus/4 and C128 profiles.
const (
	Plus4ID = "plus4"
	C128ID  = "c128"
)

// Plus4 is the Commodore Plus/4 with BASIC 3.5 (also the C16 and C116 with
// enough RAM), VICE xplus4. The BASIC values were read from a real VICE:
// TestRealVICEMachineMemory and TestRealVICEMachineScreenLine in package
// basic. The TED switches all of $8000-$FFFF between ROM and RAM by a write
// to $FF3E or $FF3F; the memory model shows the ROMs in, as after power-on.
// The I/O at $FD00-$FF3F is always there.
var Plus4 = Profile{
	ID:              Plus4ID,
	Name:            "Commodore Plus/4",
	ShortName:       "Plus/4",
	Runs:            true,
	ViceBinary:      "xplus4",
	ViceModel:       "plus4",
	ViceModelNTSC:   "plus4ntsc",
	BasicStart:      plus4.BasicStart,
	BasicEnd:        plus4.BasicEnd,
	BasicPointersLo: 0x2B, // TXTTAB
	BasicPointersHi: 0x38, // MEMSIZ, high byte
	ScreenLineChars: 88,
	BasicDialect:    "basic35",
	IO:              plus4.Chips(),
	Describe:        plus4.Describe,
	// The TED's line is 57 single clock cycles; VICE counts the CPU in
	// double clock cycles (the 7501 runs at the double clock in the
	// borders), 114 a line. The TED steals cycles on character rows, which
	// the figures here leave out.
	PAL:  Timing{Name: "PAL", CyclesPerLine: 114, Lines: 312},
	NTSC: Timing{Name: "NTSC", CyclesPerLine: 114, Lines: 262},
	Memory: Memory{
		Size: 0x10000,
		ROMs: []ROMArea{
			{ID: "basic", Start: 0x8000, End: 0xC000, Visible: banked},
			{ID: "kernal", Start: 0xC000, End: 0xD000, Visible: banked},
			{ID: "char", Start: 0xD000, End: 0xD800, Visible: banked},
			{ID: "kernal", Start: 0xD800, End: 0xFD00, Visible: banked},
			{ID: "io", Start: 0xFD00, End: 0xFF40, Visible: banked},
			{ID: "kernal", Start: 0xFF40, End: 0x10000, Visible: banked},
		},
		Reserved: []Region{
			{ID: "zeropage", Start: 0x0000, End: 0x0100},
			{ID: "stack", Start: 0x0100, End: 0x0200},
			{ID: "system", Start: 0x0200, End: 0x0800},
			{ID: "screen", Start: 0x0800, End: 0x1000},
		},
		ScreenDefault: plus4.Screen,
		ScreenSize:    plus4.ScreenSize,
		CharsetSize:   1024,
	},
}

// C128 is the Commodore 128 in C128 mode with BASIC 7.0 (VICE x128). The
// text is in bank 0 from $1C01, or from $4001 when GRAPHIC reserved the
// bitmap area; the variables are in bank 1. The MMU ($D500, $FF00) banks
// ROM, I/O and RAM; the memory model shows bank 0 with the power-on
// configuration ($FF00 = $00: BASIC, KERNAL and I/O in). C64 mode is a C64:
// a project for it names machine "c64".
var C128 = Profile{
	ID:              C128ID,
	Name:            "Commodore 128",
	ShortName:       "C128",
	Runs:            true,
	ViceBinary:      "x128",
	ViceModel:       "c128",
	ViceModelNTSC:   "ntsc",
	ViceArgs:        []string{"+go64"},
	BasicStart:      c128.BasicStart,
	BasicStartAlt:   []uint16{0x4001},
	BasicEnd:        c128.BasicEnd,
	BasicPointersLo: 0x2D, // TXTTAB
	BasicPointersHi: 0x3C, // the text limit, high byte
	ScreenLineChars: 160,
	BasicDialect:    "basic7",
	IO:              c128.Chips(),
	Describe:        c128.Describe,
	// The VIC-IIe has the VIC-II's timing at 1 MHz.
	PAL:  Timing{Name: "PAL", CyclesPerLine: 63, Lines: 312, BadlineCycles: 43, BadlineEvery: 8},
	NTSC: Timing{Name: "NTSC", CyclesPerLine: 65, Lines: 263, BadlineCycles: 43, BadlineEvery: 8},
	Memory: Memory{
		Size: 0x10000,
		ROMs: []ROMArea{
			{ID: "basic", Start: 0x4000, End: 0xC000, Visible: banked},
			{ID: "kernal", Start: 0xC000, End: 0xD000, Visible: banked},
			{ID: "io", Start: 0xD000, End: 0xE000, Visible: banked},
			{ID: "kernal", Start: 0xE000, End: 0xFF00, Visible: banked},
			{ID: "io", Start: 0xFF00, End: 0xFF05, Visible: banked},
			{ID: "kernal", Start: 0xFF05, End: 0x10000, Visible: banked},
		},
		Reserved: []Region{
			{ID: "zeropage", Start: 0x0000, End: 0x0100},
			{ID: "stack", Start: 0x0100, End: 0x0200},
			{ID: "system", Start: 0x0200, End: 0x0400},
			{ID: "screen", Start: 0x0400, End: 0x0800},
			{ID: "system", Start: 0x0800, End: 0x1300},
		},
		ScreenDefault: c128.Screen,
		ScreenSize:    c128.ScreenSize,
		CharsetSize:   2048,
	},
}
