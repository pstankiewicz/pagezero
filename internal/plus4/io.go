// Package plus4 holds the facts of the Commodore Plus/4 (and the C16 and
// C116, which share its TED chip and KERNAL) that PageZero shows: the I/O
// registers of the TED ($FF00-$FF3F), the 6551 ACIA and the two 6529 port
// latches, broken down into bits for the debugger's I/O panel and the hover,
// and the names of the well-known addresses for the hover of a number.
//
// The register layout follows the TED (7360/8360) data sheet and the Plus/4
// memory maps; the zero page and vector addresses were checked against the
// KERNAL of a real VICE install (318004-05: SETNAM, SETLFS, UDTIM, the
// keyboard queue and the jump table) and against a running xplus4 (see the
// real VICE tests). The package has no dependency on VICE or the UI.
package plus4

import (
	"strconv"

	c64io "pagezero/internal/c64/io"
)

// The I/O chips of the Plus/4. Mirrors are not modelled.
var (
	// ACIA is the 6551 serial interface at $FD00-$FD03 (Plus/4 only).
	ACIA = &c64io.Chip{Name: "ACIA", Base: 0xFD00, Last: 0xFD03, Regs: aciaRegs()}
	// UserPort is the 6529 latch of the user port at $FD10.
	UserPort = &c64io.Chip{Name: "6529 user", Base: 0xFD10, Last: 0xFD10, Regs: []c64io.Register{
		{Addr: 0xFD10, Name: "UPORT", Desc: "User port: 8 bidirectional lines (write 1 to a bit to read its line)", Access: c64io.ReadWrite, Fields: perBit("P", "User port line")},
	}}
	// KeyPort is the 6529 latch at $FD30 that selects the keyboard columns
	// the TED reads at $FF08.
	KeyPort = &c64io.Chip{Name: "6529 keyboard", Base: 0xFD30, Last: 0xFD30, Regs: []c64io.Register{
		{Addr: 0xFD30, Name: "KEYSEL", Desc: "Keyboard column select: a 0 bit selects that column; $FF08 then reads the rows", Access: c64io.ReadWrite, Fields: perBit("COL", "Keyboard column (0 = selected)")},
	}}
	// TED is the 7360/8360 at $FF00-$FF1F: timers, video, sound, the
	// keyboard latch and interrupts.
	TED = &c64io.Chip{Name: "TED", Base: 0xFF00, Last: 0xFF1F, Regs: tedRegs()}
	// Banking is the TED's ROM/RAM switch at $FF3E and $FF3F: a write to
	// either chooses what the CPU sees at $8000-$FFFF.
	Banking = &c64io.Chip{Name: "TED banking", Base: 0xFF3E, Last: 0xFF3F, Regs: []c64io.Register{
		{Addr: 0xFF3E, Name: "ROMSEL", Desc: "Write any value: the ROMs show at $8000-$FFFF (except the I/O)", Access: c64io.WriteOnly, Fields: whole("ANY", "Any value")},
		{Addr: 0xFF3F, Name: "RAMSEL", Desc: "Write any value: RAM shows at $8000-$FFFF (except the I/O)", Access: c64io.WriteOnly, Fields: whole("ANY", "Any value")},
	}}
)

// Chips returns the I/O chips in address order.
func Chips() []*c64io.Chip { return []*c64io.Chip{ACIA, UserPort, KeyPort, TED, Banking} }

// Find returns the chip whose address range holds addr and the register
// there; the chip is nil when addr is no I/O register of the Plus/4.
func Find(addr uint16) (*c64io.Chip, *c64io.Register) {
	for _, c := range Chips() {
		if c.Contains(addr) {
			return c, c.Register(addr)
		}
	}
	return nil, nil
}

// HueNames are the TED's 16 hues in register order (bits 0-3 of a colour);
// bits 4-6 are the luminance 0-7.
var HueNames = [16]string{
	"black", "white", "red", "cyan", "purple", "green", "blue", "yellow",
	"orange", "brown", "yellow-green", "pink", "blue-green", "light blue",
	"dark blue", "light green",
}

// ColorText formats a TED colour byte: hue and luminance.
func ColorText(v uint8) string {
	return strconv.Itoa(int(v&15)) + " " + HueNames[v&15] + ", luminance " + strconv.Itoa(int(v>>4&7))
}

func flag(shift uint8, name, desc string) c64io.Field {
	return c64io.Field{Name: name, Shift: shift, Width: 1, Desc: desc}
}

func flagV(shift uint8, name, desc, off, on string) c64io.Field {
	return c64io.Field{Name: name, Shift: shift, Width: 1, Desc: desc, Values: []string{off, on}}
}

func num(shift, width uint8, name, desc string) c64io.Field {
	return c64io.Field{Name: name, Shift: shift, Width: width, Desc: desc}
}

func whole(name, desc string) []c64io.Field { return []c64io.Field{num(0, 8, name, desc)} }

func perBit(prefix, desc string) []c64io.Field {
	out := make([]c64io.Field, 8)
	for i := range out {
		n := strconv.Itoa(i)
		out[i] = flag(uint8(i), prefix+n, desc+" "+n)
	}
	return out
}

// hex4 formats v as $ and four hex digits.
func hex4(v int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{'$', digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

func aciaRegs() []c64io.Register {
	return []c64io.Register{
		{Addr: 0xFD00, Name: "ADATA", Desc: "ACIA data: write sends a byte, read takes the received one", Access: c64io.ReadWrite, Fields: whole("DATA", "Serial data byte")},
		{Addr: 0xFD01, Name: "ASTAT", Desc: "ACIA status (a write resets the chip)", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(0, "PE", "Parity error"), flag(1, "FE", "Framing error"), flag(2, "OVR", "Overrun"),
			flag(3, "RDRF", "Receive data register full"), flag(4, "TDRE", "Transmit data register empty"),
			flag(5, "DCD", "Data carrier detect (0 = detected)"), flag(6, "DSR", "Data set ready (0 = ready)"),
			flag(7, "IRQ", "Interrupt occurred"),
		}},
		{Addr: 0xFD02, Name: "ACMD", Desc: "ACIA command: parity, echo, transmitter and receiver interrupts, DTR", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(0, "DTR", "Data terminal ready"), flag(1, "IRD", "Receiver interrupt disabled"),
			num(2, 2, "TIC", "Transmitter interrupt and RTS control"), flag(4, "REM", "Receiver echo mode"),
			num(5, 3, "PMC", "Parity mode"),
		}},
		{Addr: 0xFD03, Name: "ACTRL", Desc: "ACIA control: baud rate, clock source, word length, stop bits", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(0, 4, "SBR", "Baud rate (0 = external clock)"), flag(4, "RCS", "Receiver clock source"),
			num(5, 2, "WL", "Word length: 0 = 8, 1 = 7, 2 = 6, 3 = 5 bits"), flag(7, "SBN", "Stop bits: 0 = one, 1 = two"),
		}},
	}
}

func tedRegs() []c64io.Register {
	r := make([]c64io.Register, 0, 0x40)
	add := func(name, desc string, access c64io.Access, fields []c64io.Field) {
		r = append(r, c64io.Register{Addr: 0xFF00 + uint16(len(r)), Name: name, Desc: desc, Access: access, Fields: fields})
	}
	for n := 1; n <= 3; n++ {
		s := strconv.Itoa(n)
		add("T"+s+"LO", "Timer "+s+", low byte (counts down; a write stops timer "+s+")", c64io.ReadWrite, whole("T"+s+"L", "Timer "+s+" low byte"))
		add("T"+s+"HI", "Timer "+s+", high byte (a write starts timer "+s+")", c64io.ReadWrite, whole("T"+s+"H", "Timer "+s+" high byte"))
	}
	add("TEDCR1", "Control 1: vertical scroll, rows, display, bitmap, extended colour", c64io.ReadWrite, []c64io.Field{
		num(0, 3, "YSCROLL", "Vertical fine scroll (0-7, 3 is the normal position)"),
		flagV(3, "RSEL", "Screen height", "24 rows", "25 rows"),
		flagV(4, "DEN", "Display enable", "off", "on"),
		flagV(5, "BMM", "Bitmap mode", "text", "bitmap"),
		flagV(6, "ECM", "Extended background colour mode", "off", "on"),
		flag(7, "TEST", "Test mode (keep 0)"),
	})
	add("TEDCR2", "Control 2: horizontal scroll, columns, multicolour, PAL/NTSC, reverse", c64io.ReadWrite, []c64io.Field{
		num(0, 3, "XSCROLL", "Horizontal fine scroll (0-7)"),
		flagV(3, "CSEL", "Screen width", "38 columns", "40 columns"),
		flagV(4, "MCM", "Multicolour mode", "off", "on"),
		flag(5, "FREEZE", "Stop the TED's counters"),
		flagV(6, "NTSC", "Video standard", "PAL", "NTSC"),
		flagV(7, "NOREV", "Hardware reverse of characters 128-255", "on", "off: 256 characters"),
	})
	add("KEYLAT", "Keyboard latch: a write latches the columns selected at $FD30 (and the joystick lines); a read gives the rows (0 = key down)", c64io.ReadWrite, perBit("ROW", "Keyboard row"))
	add("TEDIRQ", "Interrupt request: a 1 bit is a pending source; write 1 to a bit to acknowledge it", c64io.ReadWrite, []c64io.Field{
		flag(0, "-", "Not used"),
		flag(1, "RASTER", "Raster compare"),
		flag(2, "LPEN", "Light pen (not wired)"),
		flag(3, "T1", "Timer 1 underflow"),
		flag(4, "T2", "Timer 2 underflow"),
		flag(5, "-", "Not used"),
		flag(6, "T3", "Timer 3 underflow"),
		flag(7, "IRQ", "Any enabled source is pending"),
	})
	add("TEDIMR", "Interrupt mask (a 1 bit enables the source) and bit 8 of the raster compare line", c64io.ReadWrite, []c64io.Field{
		num(0, 1, "RC8", "Raster compare line, bit 8"),
		flag(1, "RASTER", "Raster interrupt enabled"),
		flag(2, "LPEN", "Light pen interrupt enabled"),
		flag(3, "T1", "Timer 1 interrupt enabled"),
		flag(4, "T2", "Timer 2 interrupt enabled"),
		flag(5, "-", "Not used"),
		flag(6, "T3", "Timer 3 interrupt enabled"),
		flag(7, "-", "Not used"),
	})
	add("RASCMP", "Raster compare line, bits 0-7", c64io.ReadWrite, whole("RC", "Raster compare line, low 8 bits"))
	add("CURHI", "Hardware cursor position, bits 8-9", c64io.ReadWrite, []c64io.Field{num(0, 2, "CUR", "Cursor position bits 8-9"), num(2, 6, "-", "Not used")})
	add("CURLO", "Hardware cursor position, bits 0-7 (offset in the screen; 1000 or more hides it)", c64io.ReadWrite, whole("CUR", "Cursor position low 8 bits"))
	add("SND1LO", "Sound 1 frequency, bits 0-7", c64io.ReadWrite, whole("F1", "Voice 1 frequency low 8 bits"))
	add("SND2LO", "Sound 2 frequency, bits 0-7", c64io.ReadWrite, whole("F2", "Voice 2 frequency low 8 bits"))
	add("SND2HI", "Sound 2 frequency, bits 8-9", c64io.ReadWrite, []c64io.Field{num(0, 2, "F2", "Voice 2 frequency bits 8-9"), num(2, 6, "-", "Not used")})
	add("SNDCTL", "Sound control: volume, voices on, noise, D/A mode", c64io.ReadWrite, []c64io.Field{
		num(0, 4, "VOL", "Volume (0-8)"),
		flagV(4, "V1", "Voice 1 (square)", "off", "on"),
		flagV(5, "V2", "Voice 2 (square)", "off", "on"),
		flagV(6, "NOISE", "Voice 2 plays noise", "off", "on"),
		flag(7, "DA", "D/A mode: the voices output a constant level"),
	})
	add("TEDBM", "Sound 1 frequency bits 8-9, character source, bitmap base", c64io.ReadWrite, []c64io.Field{
		num(0, 2, "F1", "Voice 1 frequency bits 8-9"),
		flagV(2, "CHROM", "Characters and bitmap fetched from", "RAM", "ROM"),
		{Name: "BMBASE", Shift: 3, Width: 3, Desc: "Bitmap at 8 KiB steps", Text: func(v uint8) string { return hex4(int(v) * 0x2000) }},
		num(6, 2, "-", "Not used"),
	})
	add("TEDCB", "Character set base, single clock, ROM status", c64io.ReadWrite, []c64io.Field{
		flagV(0, "ROMON", "ROMs switched in (read only; $FF3E and $FF3F change it)", "RAM", "ROM"),
		flag(1, "SCLK", "Force single clock (the CPU runs at the slow speed)"),
		{Name: "CBASE", Shift: 2, Width: 6, Desc: "Character set at 1 KiB steps", Text: func(v uint8) string { return hex4(int(v&0x3E) * 0x400) }},
	})
	add("TEDVM", "Video matrix base: the attributes at the base, the characters 1 KiB above", c64io.ReadWrite, []c64io.Field{
		num(0, 3, "-", "Not used"),
		{Name: "VMBASE", Shift: 3, Width: 5, Desc: "Video matrix at 2 KiB steps", Text: func(v uint8) string { return hex4(int(v) * 0x800) }},
	})
	col := func(name, desc string) []c64io.Field {
		return []c64io.Field{
			{Name: name, Shift: 0, Width: 7, Desc: desc + ": hue (bits 0-3) and luminance (bits 4-6)", Text: ColorText},
			flag(7, "-", "Not used"),
		}
	}
	add("BGCOL0", "Background colour 0", c64io.ReadWrite, col("COLOR", "Background colour"))
	add("BGCOL1", "Background colour 1 (multicolour and extended colour modes)", c64io.ReadWrite, col("COLOR", "Colour"))
	add("BGCOL2", "Background colour 2", c64io.ReadWrite, col("COLOR", "Colour"))
	add("BGCOL3", "Background colour 3", c64io.ReadWrite, col("COLOR", "Colour"))
	add("EXTCOL", "Border colour", c64io.ReadWrite, col("COLOR", "Border colour"))
	add("CPOSHI", "Character position reload, bits 8-9", c64io.ReadWrite, []c64io.Field{num(0, 2, "CPOS", "Bits 8-9"), num(2, 6, "-", "Not used")})
	add("CPOSLO", "Character position reload, bits 0-7", c64io.ReadWrite, whole("CPOS", "Bits 0-7"))
	add("RASHI", "Current raster line, bit 8", c64io.ReadWrite, []c64io.Field{num(0, 1, "RAS8", "Raster line bit 8"), num(1, 7, "-", "Not used")})
	add("RASLO", "Current raster line, bits 0-7", c64io.ReadWrite, whole("RAS", "Raster line low 8 bits"))
	add("HPOS", "Current horizontal position (in steps of 2 pixels)", c64io.ReadWrite, whole("HPOS", "Horizontal position"))
	add("VSUB", "Character row counter and flash counter", c64io.ReadWrite, []c64io.Field{
		num(0, 3, "VSUB", "Pixel row inside the character row"),
		num(3, 4, "FLASH", "Flash counter"),
		flag(7, "-", "Not used"),
	})
	return r
}
