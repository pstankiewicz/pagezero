// Package mega65 holds the facts of the MEGA65 that PageZero shows: the I/O
// registers of its MEGA65 I/O mode at $D000-$DFFF (the VIC-IV with the
// VIC-II and VIC-III registers it keeps, the four SIDs, the DMAgic DMA
// controller, the hardware multiplier and divider, the two CIAs), broken
// down into bits for the debugger's I/O panel and the hover, and the names of
// the well-known addresses for the hover of a number.
//
// The registers follow the MEGA65 Book / user guide (github.com/MEGA65/
// mega65-user-guide: the VIC-IV, 45GS02 and DMAgic appendices); the
// descriptions are written for PageZero. Only the registers that programs
// use most are broken down into bits; the others of the VIC-IV range have a
// name and a pointer to the book. The CPU sees these registers in its 64 KB
// view; the 28-bit addresses ($FFD3000 and so on) are not modelled.
package mega65

import (
	"strconv"

	c64io "pagezero/internal/c64/io"
)

// The I/O chips of the MEGA65 in MEGA65 I/O mode (after the knock $47, $53
// at $D02F).
var (
	// VICII are the VIC-II compatible registers $D000-$D02E of the VIC-IV.
	VICII = &c64io.Chip{Name: "VIC-IV (VIC-II)", Base: 0xD000, Last: 0xD02E, Regs: c64io.VIC.Regs[:0x2F]}
	// VICIV are the VIC-III and VIC-IV registers $D02F-$D07F.
	VICIV = &c64io.Chip{Name: "VIC-IV", Base: 0xD02F, Last: 0xD07F, Regs: vicivRegs()}
	// SIDs are the four SIDs at $D400, $D420, $D440 and $D460.
	SID1 = sidAt("SID 1", 0xD400)
	SID2 = sidAt("SID 2", 0xD420)
	SID3 = sidAt("SID 3", 0xD440)
	SID4 = sidAt("SID 4", 0xD460)
	// DMAgic is the DMA controller's register block at $D700-$D70F, with
	// the math unit's status at $D70F.
	DMAgic = &c64io.Chip{Name: "DMAgic", Base: 0xD700, Last: 0xD70F, Regs: dmaRegs()}
	// Math is the hardware multiplier and divider at $D768-$D77F.
	Math = &c64io.Chip{Name: "Math", Base: 0xD768, Last: 0xD77F, Regs: mathRegs()}
	// CIA1 and CIA2 are the C64's at $DC00 and $DD00.
	CIA1 = &c64io.Chip{Name: "CIA 1", Base: 0xDC00, Last: 0xDC0F, Regs: c64io.CIA1.Regs}
	CIA2 = &c64io.Chip{Name: "CIA 2", Base: 0xDD00, Last: 0xDD0F, Regs: c64io.CIA2.Regs}
)

// Chips returns the I/O chips in address order.
func Chips() []*c64io.Chip {
	return []*c64io.Chip{VICII, VICIV, SID1, SID2, SID3, SID4, DMAgic, Math, CIA1, CIA2}
}

func sidAt(name string, base uint16) *c64io.Chip {
	regs := make([]c64io.Register, 0x20)
	src := c64io.SID.Regs
	for i := range regs {
		if i < len(src) {
			regs[i] = src[i]
		} else {
			regs[i] = c64io.Register{Name: "SIDX" + strconv.Itoa(i), Desc: "Unused SID slot", Access: c64io.ReadOnly, Fields: whole("-", "Unused")}
		}
		regs[i].Addr = base + uint16(i)
	}
	return &c64io.Chip{Name: name, Base: base, Last: base + 0x1F, Regs: regs}
}

func flag(shift uint8, name, desc string) c64io.Field {
	return c64io.Field{Name: name, Shift: shift, Width: 1, Desc: desc}
}

func num(shift, width uint8, name, desc string) c64io.Field {
	return c64io.Field{Name: name, Shift: shift, Width: width, Desc: desc}
}

func whole(name, desc string) []c64io.Field { return []c64io.Field{num(0, 8, name, desc)} }

// vicivRegs are $D02F-$D07F. The named ones are documented; the rest are
// listed as VIC-IV registers of the book.
func vicivRegs() []c64io.Register {
	named := map[uint16]c64io.Register{
		0xD02F: {Name: "KEY", Desc: "Knock register: write $A5, $96 for the VIC-III I/O mode, $47, $53 for the MEGA65 (VIC-IV) I/O mode; any other value returns to the VIC-II I/O mode", Access: c64io.WriteOnly, Fields: whole("KEY", "Knock value")},
		0xD030: {Name: "VIC3_CTRLA", Desc: "VIC-III control A: colour RAM size and ROM banking", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "ROME", "Map the C65 KERNAL ROM at $E000"),
			flag(6, "CROM9", "Map the C65 character ROM at $9000"),
			flag(5, "ROMC", "Map the C65 ROM at $C000"),
			flag(4, "ROMA", "Map the C65 BASIC ROM at $A000"),
			flag(3, "ROM8", "Map the C65 ROM at $8000"),
			flag(2, "PAL", "Use the palette ROM (0) or the palette RAM (1) for colours 0-15"),
			flag(1, "EXTSYNC", "External video sync"),
			flag(0, "CRAM2K", "Show 2 KB of colour RAM at $D800-$DFFF (the CIAs are hidden)"),
		}},
		0xD031: {Name: "VIC3_CTRLB", Desc: "VIC-III control B: video modes and the 3.5 MHz CPU speed", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "H640", "80 columns / 640 pixels across"),
			flag(6, "FAST", "CPU at 3.5 MHz (C65 speed); with VFAST in $D054 at 40.5 MHz"),
			flag(5, "ATTR", "VIC-III extended attributes (blink, reverse, bold, underline) and 8-bit colours"),
			flag(4, "BPM", "Bitplane mode"),
			flag(3, "V400", "400 lines (vertical double resolution)"),
			flag(2, "H1280", "1280 pixels across"),
			flag(1, "MONO", "Monochrome video output"),
			flag(0, "INT", "Interlace"),
		}},
		0xD054: {Name: "VIC4_CTRLC", Desc: "VIC-IV control C: 16-bit characters, full colour, sprites, CPU speed", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "ALPHEN", "Alpha compositor"),
			flag(6, "VFAST", "CPU at 40.5 MHz when FAST in $D031 is set"),
			flag(5, "PALEMU", "PAL video emulation"),
			flag(4, "SPR640", "Sprites in 640-pixel resolution"),
			flag(3, "SMTH", "Video smoothing"),
			flag(2, "FCLRHI", "Full-colour (8 bits a pixel) for characters above 255"),
			flag(1, "FCLRLO", "Full-colour for characters 0-255"),
			flag(0, "CHR16", "16-bit character numbers (super-extended attribute mode)"),
		}},
		0xD058: {Name: "LINESTEPLSB", Desc: "Bytes from the start of one character row to the next in screen and colour RAM, low byte", Access: c64io.ReadWrite, Fields: whole("LINESTEP", "Low byte")},
		0xD059: {Name: "LINESTEPMSB", Desc: "Bytes from one character row to the next, high byte", Access: c64io.ReadWrite, Fields: whole("LINESTEP", "High byte")},
		0xD05E: {Name: "CHRCOUNT", Desc: "Characters displayed in a row, low 8 bits (bits 4-5 of $D063 are the high bits)", Access: c64io.ReadWrite, Fields: whole("CHRCOUNT", "Characters a row")},
		0xD060: {Name: "SCRNPTRLSB", Desc: "Address of the screen RAM, bits 0-7", Access: c64io.ReadWrite, Fields: whole("SCRNPTR", "Bits 0-7")},
		0xD061: {Name: "SCRNPTRMSB", Desc: "Address of the screen RAM, bits 8-15", Access: c64io.ReadWrite, Fields: whole("SCRNPTR", "Bits 8-15")},
		0xD062: {Name: "SCRNPTRBNK", Desc: "Address of the screen RAM, bits 16-23", Access: c64io.ReadWrite, Fields: whole("SCRNPTR", "Bits 16-23")},
		0xD063: {Name: "SCRNPTRMB", Desc: "Address of the screen RAM, bits 24-27, and the high bits of CHRCOUNT", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(6, 2, "-", "Other VIC-IV bits"),
			num(4, 2, "CHRCOUNT", "Characters a row, bits 8-9"),
			num(0, 4, "SCRNPTR", "Bits 24-27"),
		}},
		0xD064: {Name: "COLPTRLSB", Desc: "Offset of the screen's colours in the colour RAM, low byte", Access: c64io.ReadWrite, Fields: whole("COLPTR", "Low byte")},
		0xD065: {Name: "COLPTRMSB", Desc: "Offset of the screen's colours in the colour RAM, high byte", Access: c64io.ReadWrite, Fields: whole("COLPTR", "High byte")},
		0xD068: {Name: "CHARPTRLSB", Desc: "Address of the character set, bits 0-7", Access: c64io.ReadWrite, Fields: whole("CHARPTR", "Bits 0-7")},
		0xD069: {Name: "CHARPTRMSB", Desc: "Address of the character set, bits 8-15", Access: c64io.ReadWrite, Fields: whole("CHARPTR", "Bits 8-15")},
		0xD06A: {Name: "CHARPTRBNK", Desc: "Address of the character set, bits 16-23", Access: c64io.ReadWrite, Fields: whole("CHARPTR", "Bits 16-23")},
		0xD070: {Name: "PALSEL", Desc: "Palette banks: which of the four palettes is edited and which ones characters, sprites and bitplanes use", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(6, 2, "MAPEDPAL", "Palette bank shown at $D100-$D3FF for editing"),
			num(4, 2, "BTPALSEL", "Palette bank of bitplanes and characters"),
			num(2, 2, "SPRPALSEL", "Palette bank of sprites"),
			num(0, 2, "ABTPALSEL", "Palette bank of alternate (bold + reverse) characters"),
		}},
	}
	regs := make([]c64io.Register, 0xD080-0xD02F)
	for i := range regs {
		a := uint16(0xD02F + i)
		if r, ok := named[a]; ok {
			r.Addr = a
			regs[i] = r
			continue
		}
		h := strconv.FormatUint(uint64(a), 16)
		regs[i] = c64io.Register{Addr: a, Name: "VIC4_" + h, Desc: "VIC-III/VIC-IV register $" + h + " (see the VIC-IV appendix of the MEGA65 Book)", Access: c64io.ReadWrite, Fields: whole("-", "Register value")}
	}
	return regs
}

func dmaRegs() []c64io.Register {
	r := []c64io.Register{
		{Name: "ADDRLSBTRIG", Desc: "DMA list address, bits 0-7: writing it starts the DMA job (F018A or F018B list as set in $D703)", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 0-7")},
		{Name: "ADDRMSB", Desc: "DMA list address, bits 8-15 (write before $D700)", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 8-15")},
		{Name: "ADDRBANK", Desc: "DMA list address, bits 16-22 (write before $D700)", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 16-22")},
		{Name: "EN018B", Desc: "DMA list format", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(1, 7, "-", "Unused"),
			flag(0, "EN018B", "Expect F018B lists (1) or F018A lists (0)"),
		}},
		{Name: "ADDRMB", Desc: "DMA list address, bits 20-27 (megabyte)", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 20-27")},
		{Name: "ETRIG", Desc: "DMA list address bits 0-7: writing it starts an enhanced DMA job (with option bytes)", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 0-7")},
	}
	for a := 0xD706; a <= 0xD70E; a++ {
		h := strconv.FormatUint(uint64(a), 16)
		desc := "DMAgic register $" + h + " (see the DMAgic appendix of the MEGA65 Book)"
		if a == 0xD707 {
			desc = "Inline DMA: writing it runs the DMA list that follows the writing instruction"
		}
		r = append(r, c64io.Register{Name: "DMA_" + h, Desc: desc, Access: c64io.ReadWrite, Fields: whole("-", "Register value")})
	}
	r = append(r, c64io.Register{Name: "MATHBUSY", Desc: "Status of the hardware divider and multiplier", Access: c64io.ReadOnly, Fields: []c64io.Field{
		flag(7, "DIVBUSY", "The divider is still working (up to 20 cycles)"),
		flag(6, "MULBUSY", "The multiplier is still working (never set: it takes one cycle)"),
		num(0, 6, "-", "Unused"),
	}})
	for i := range r {
		r[i].Addr = uint16(0xD700 + i)
	}
	return r
}

func mathRegs() []c64io.Register {
	var r []c64io.Register
	add := func(name, desc string, n int) {
		for i := 0; i < n; i++ {
			k := strconv.Itoa(i)
			r = append(r, c64io.Register{Name: name + k, Desc: desc + ", byte " + k + " (low byte first)", Access: c64io.ReadWrite, Fields: whole(name, "Byte "+k)})
		}
	}
	add("DIVOUT", "Quotient MULTINA / MULTINB: bytes 0-3 the fraction, 4-7 the whole part", 8)
	add("MULTINA", "First input of the multiplier and the divider (32 bits)", 4)
	add("MULTINB", "Second input of the multiplier and the divider (32 bits)", 4)
	add("MULTOUT", "Product MULTINA * MULTINB (64 bits)", 8)
	for i := range r {
		r[i].Addr = uint16(0xD768 + i)
		if i < 8 || i >= 16 {
			r[i].Access = c64io.ReadOnly
		}
	}
	return r
}
