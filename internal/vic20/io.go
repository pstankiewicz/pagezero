// Package vic20 holds the facts of the Commodore VIC-20 that PageZero shows:
// the I/O registers of the VIC (6560 NTSC, 6561 PAL) and of the two 6522
// VIAs, broken down into bits for the debugger's I/O panel and the hover,
// and the names of the well-known addresses for the hover and the memory
// view. The memory layout that depends on the RAM expansion (where BASIC,
// the screen and the colour RAM are) is in package machine.
//
// The tables follow the VIC-20 Programmer's Reference Guide (Commodore,
// 1982), its memory map chapter and the MOS 6522 data sheet. The register
// names of the VIC are those of the guide's register table (CR0 to CRF);
// the VIA registers use the data sheet's names with the VIA number in front.
// The package has no dependency on VICE or the UI.
package vic20

import (
	"strconv"

	c64io "pagezero/internal/c64/io"
)

// The I/O chips of the VIC-20. Each answers at sixteen addresses; mirrors
// are not modelled.
var (
	// VIC is the video interface chip at $9000-$900F: screen geometry and
	// memory, the raster line, the light pen, paddles, sound and colours.
	VIC = &c64io.Chip{Name: "VIC", Base: 0x9000, Last: 0x900F, Regs: vicRegs()}
	// VIA1 is the 6522 at $9110-$911F: user port, joystick (up, down,
	// left, fire), the RESTORE key; its interrupt line drives the NMI.
	VIA1 = &c64io.Chip{Name: "VIA 1", Base: 0x9110, Last: 0x911F, Regs: viaRegs(1)}
	// VIA2 is the 6522 at $9120-$912F: keyboard matrix, joystick right,
	// cassette and serial bus lines, and timer 1 for the jiffy clock; its
	// interrupt line drives the IRQ.
	VIA2 = &c64io.Chip{Name: "VIA 2", Base: 0x9120, Last: 0x912F, Regs: viaRegs(2)}
)

// Chips returns the I/O chips in address order: VIC, VIA 1, VIA 2.
func Chips() []*c64io.Chip { return []*c64io.Chip{VIC, VIA1, VIA2} }

// Find returns the chip whose address range holds addr and the register
// there; the chip is nil when addr is no I/O register of the VIC-20.
func Find(addr uint16) (*c64io.Chip, *c64io.Register) {
	for _, c := range Chips() {
		if c.Contains(addr) {
			return c, c.Register(addr)
		}
	}
	return nil, nil
}

// ColorNames are the VIC-20's 16 colours in register order.
var ColorNames = [16]string{
	"black", "white", "red", "cyan", "purple", "green", "blue", "yellow",
	"orange", "light orange", "pink", "light cyan", "light purple",
	"light green", "light blue", "light yellow",
}

func colorText(v uint8) string { return strconv.Itoa(int(v&15)) + " " + ColorNames[v&15] }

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

// hex4 formats v as $ and four hex digits.
func hex4(v int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{'$', digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

// CharsetAddr is the CPU address of the character memory selected by the
// low nybble of $9005: values 0-3 are the character ROM at $8000-$8C00,
// 8-15 RAM from $0000 in 1 KiB steps (only $1000-$1C00 is RAM the VIC can
// read on a VIC-20), 4-7 point at the I/O and colour area.
func CharsetAddr(nybble uint8) uint16 {
	n := uint16(nybble & 15)
	if n&8 != 0 {
		return (n & 7) * 0x400
	}
	return 0x8000 + n*0x400
}

// ScreenAddr is the CPU address of the video matrix: the high nybble of
// $9005 (the same decoding as CharsetAddr) and bit 7 of $9002 (+$200).
func ScreenAddr(r9002, r9005 byte) uint16 {
	a := CharsetAddr(r9005 >> 4)
	if r9002&0x80 != 0 {
		a += 0x200
	}
	return a
}

// ColorAddr is the CPU address of the colour RAM the VIC reads: $9400, or
// $9600 when bit 7 of $9002 is set.
func ColorAddr(r9002 byte) uint16 {
	if r9002&0x80 != 0 {
		return 0x9600
	}
	return 0x9400
}

func voice(name string) []c64io.Field {
	return []c64io.Field{
		num(0, 7, "FREQ", name+" frequency (higher value, higher pitch)"),
		flagV(7, "ON", name+" on", "off", "on"),
	}
}

func vicRegs() []c64io.Register {
	r := make([]c64io.Register, 0, 16)
	add := func(name, desc string, access c64io.Access, fields []c64io.Field) {
		r = append(r, c64io.Register{Addr: 0x9000 + uint16(len(r)), Name: name, Desc: desc, Access: access, Fields: fields})
	}
	add("VICCR0", "Horizontal position of the screen (left edge) and interlace", c64io.ReadWrite, []c64io.Field{
		num(0, 7, "HPOS", "Left edge of the screen, in steps of 4 pixels"),
		flagV(7, "INTERLACE", "Interlace scan", "off", "on"),
	})
	add("VICCR1", "Vertical position of the screen (top edge)", c64io.ReadWrite, whole("VPOS", "Top edge of the screen, in steps of 2 lines"))
	add("VICCR2", "Number of columns; bit 7 is bit 9 of the screen address and selects the colour RAM", c64io.ReadWrite, []c64io.Field{
		num(0, 7, "COLUMNS", "Number of text columns (22 by default)"),
		{Name: "VM9", Shift: 7, Width: 1, Desc: "Screen address bit 9 (+$0200); also the colour RAM: $9400 (0) or $9600 (1)",
			Text: func(v uint8) string {
				if v != 0 {
					return "screen +$0200, colour $9600"
				}
				return "colour $9400"
			}},
	})
	add("VICCR3", "Number of rows, character height; bit 7 is bit 0 of the raster line", c64io.ReadWrite, []c64io.Field{
		flagV(0, "CHAR16", "Character height", "8x8", "8x16"),
		num(1, 6, "ROWS", "Number of text rows (23 by default)"),
		num(7, 1, "RASTER0", "Raster line, bit 0 (read only)"),
	})
	add("VICCR4", "Raster line, bits 8-1 (read: the line being drawn)", c64io.ReadOnly, whole("RASTER", "Raster line divided by 2"))
	add("VICCR5", "Memory pointers: screen (bits 4-7) and character memory (bits 0-3)", c64io.ReadWrite, []c64io.Field{
		{Name: "CHARS", Shift: 0, Width: 4, Desc: "Character memory: 0-3 the character ROM at $8000-$8C00, 12-15 RAM at $1000-$1C00",
			Text: func(v uint8) string { return hex4(int(CharsetAddr(v))) }},
		{Name: "SCREEN", Shift: 4, Width: 4, Desc: "Screen memory in 1 KiB steps, coded like the character memory; $9002 bit 7 adds $0200",
			Text: func(v uint8) string { return hex4(int(CharsetAddr(v))) }},
	})
	add("VICCR6", "Light pen, horizontal position", c64io.ReadOnly, whole("LPX", "Light pen X"))
	add("VICCR7", "Light pen, vertical position", c64io.ReadOnly, whole("LPY", "Light pen Y"))
	add("VICCR8", "Paddle X (potentiometer 1)", c64io.ReadOnly, whole("POTX", "Digitized value of paddle X"))
	add("VICCR9", "Paddle Y (potentiometer 2)", c64io.ReadOnly, whole("POTY", "Digitized value of paddle Y"))
	add("VICCRA", "Sound: oscillator 1 (low voice)", c64io.ReadWrite, voice("Low voice"))
	add("VICCRB", "Sound: oscillator 2 (middle voice)", c64io.ReadWrite, voice("Middle voice"))
	add("VICCRC", "Sound: oscillator 3 (high voice)", c64io.ReadWrite, voice("High voice"))
	add("VICCRD", "Sound: noise", c64io.ReadWrite, voice("Noise"))
	add("VICCRE", "Volume of all sound (bits 0-3) and the auxiliary colour (bits 4-7)", c64io.ReadWrite, []c64io.Field{
		num(0, 4, "VOLUME", "Volume (0-15)"),
		{Name: "AUX", Shift: 4, Width: 4, Desc: "Auxiliary colour (multicolour mode)", Text: colorText},
	})
	add("VICCRF", "Border colour (bits 0-2), reverse mode (bit 3), background colour (bits 4-7)", c64io.ReadWrite, []c64io.Field{
		{Name: "BORDER", Shift: 0, Width: 3, Desc: "Border colour (0-7)", Text: colorText},
		flagV(3, "NORMAL", "Character mode: 1 normal, 0 inverted (reverse) for the whole screen", "inverted", "normal"),
		{Name: "BACKGROUND", Shift: 4, Width: 4, Desc: "Background colour", Text: colorText},
	})
	return r
}

func ddr(port string) []c64io.Field {
	out := make([]c64io.Field, 8)
	for i := range out {
		n := strconv.Itoa(i)
		out[i] = flagV(uint8(i), "P"+port+n, "Direction of port "+port+" bit "+n, "input", "output")
	}
	return out
}

func perBit(prefix, desc string) []c64io.Field {
	out := make([]c64io.Field, 8)
	for i := range out {
		n := strconv.Itoa(i)
		out[i] = flag(uint8(i), prefix+n, desc+" "+n)
	}
	return out
}

// interruptBits are the bits of the 6522's IFR and IER.
func interruptBits(top, topDesc string) []c64io.Field {
	return []c64io.Field{
		flag(0, "CA2", "CA2 active edge"),
		flag(1, "CA1", "CA1 active edge"),
		flag(2, "SR", "Shift register: 8 bits shifted"),
		flag(3, "CB2", "CB2 active edge"),
		flag(4, "CB1", "CB1 active edge"),
		flag(5, "T2", "Timer 2 time-out"),
		flag(6, "T1", "Timer 1 time-out"),
		flag(7, top, topDesc),
	}
}

var (
	t1Modes = []string{"one-shot", "continuous", "one-shot, PB7 output", "continuous, PB7 square wave"}
	srModes = []string{"off", "in, timer 2", "in, system clock", "in, CB1 clock",
		"out, free-running", "out, timer 2", "out, system clock", "out, CB1 clock"}
)

func viaRegs(n int) []c64io.Register {
	base := uint16(0x9100 + 0x10*n)
	p := "VIA" + strconv.Itoa(n)
	r := make([]c64io.Register, 0, 16)
	add := func(name, desc string, access c64io.Access, fields []c64io.Field) {
		r = append(r, c64io.Register{Addr: base + uint16(len(r)), Name: p + name, Desc: desc, Access: access, Fields: fields})
	}
	if n == 1 {
		add("PB", "Port B: user port (RS-232 lines)", c64io.ReadWrite, perBit("PB", "User port line PB"))
		add("PA", "Port A: serial bus inputs, joystick, cassette switch, serial ATN out (with handshake on CA1/CA2)", c64io.ReadWrite, viaPA1())
	} else {
		add("PB", "Port B: keyboard column select (write); bit 3 cassette write, bit 7 joystick right", c64io.ReadWrite, []c64io.Field{
			num(0, 7, "COLUMNS", "Keyboard columns 0-6 (active low: 0 selects a column); bit 3 is also the cassette write line"),
			flagV(7, "COL7/JOY RIGHT", "Keyboard column 7 (output) or joystick right (input; active low)", "low", "high"),
		})
		add("PA", "Port A: keyboard rows (read: 0 = a key is down in a selected column)", c64io.ReadWrite, perBit("ROW", "Keyboard row"))
	}
	add("DDRB", "Data direction of port B (1 = output)", c64io.ReadWrite, ddr("B"))
	add("DDRA", "Data direction of port A (1 = output)", c64io.ReadWrite, ddr("A"))
	add("T1CL", "Timer 1, low byte (read: counter, clears the T1 interrupt; write: latch)", c64io.ReadWrite, whole("T1", "Timer 1 low byte"))
	add("T1CH", "Timer 1, high byte of the counter (write: loads the latch into the counter and starts it)", c64io.ReadWrite, whole("T1", "Timer 1 high byte"))
	add("T1LL", "Timer 1 latch, low byte", c64io.ReadWrite, whole("T1L", "Timer 1 latch low byte"))
	add("T1LH", "Timer 1 latch, high byte", c64io.ReadWrite, whole("T1L", "Timer 1 latch high byte"))
	add("T2CL", "Timer 2, low byte (read: counter, clears the T2 interrupt; write: latch)", c64io.ReadWrite, whole("T2", "Timer 2 low byte"))
	add("T2CH", "Timer 2, high byte (write: starts the timer)", c64io.ReadWrite, whole("T2", "Timer 2 high byte"))
	add("SR", "Shift register", c64io.ReadWrite, whole("SR", "Shift register"))
	add("ACR", "Auxiliary control: timer modes, shift register, input latching", c64io.ReadWrite, []c64io.Field{
		flag(0, "PALATCH", "Latch port A on CA1"),
		flag(1, "PBLATCH", "Latch port B on CB1"),
		{Name: "SRMODE", Shift: 2, Width: 3, Desc: "Shift register mode", Values: srModes},
		flagV(5, "T2MODE", "Timer 2 mode", "timed interrupt", "counts PB6 pulses"),
		{Name: "T1MODE", Shift: 6, Width: 2, Desc: "Timer 1 mode", Values: t1Modes},
	})
	pcr := "Peripheral control: CA1, CA2, CB1, CB2"
	if n == 1 {
		pcr += " (CA1 RESTORE key, CA2 cassette motor, CB1 RS-232 in, CB2 RS-232 out)"
	} else {
		pcr += " (CA1 cassette read, CA2 serial CLK out, CB1 serial SRQ in, CB2 serial DATA out)"
	}
	add("PCR", pcr, c64io.ReadWrite, []c64io.Field{
		flagV(0, "CA1", "CA1 active edge", "negative", "positive"),
		num(1, 3, "CA2", "CA2 control"),
		flagV(4, "CB1", "CB1 active edge", "negative", "positive"),
		num(5, 3, "CB2", "CB2 control"),
	})
	line := "IRQ"
	if n == 1 {
		line = "NMI"
	}
	add("IFR", "Interrupt flags; write 1 to a bit to clear it (this VIA drives the "+line+")", c64io.ReadWrite,
		interruptBits("IRQ", "An enabled interrupt is pending"))
	add("IER", "Interrupt enable. Write: bit 7 = set (1) or clear (0) the bits written as 1; read: bit 7 is 1", c64io.ReadWrite,
		interruptBits("SET", "Set (1) or clear (0) the enable bits written as 1"))
	add("PA2", "Port A without handshake (the same lines as "+p+"PA)", c64io.ReadWrite, perBit("PA", "Port A bit"))
	return r
}

func viaPA1() []c64io.Field {
	return []c64io.Field{
		flag(0, "CLK IN", "Serial bus CLK in"),
		flag(1, "DATA IN", "Serial bus DATA in"),
		flagV(2, "JOY UP", "Joystick up (active low)", "pressed", "released"),
		flagV(3, "JOY DOWN", "Joystick down (active low)", "pressed", "released"),
		flagV(4, "JOY LEFT", "Joystick left (active low)", "pressed", "released"),
		flagV(5, "FIRE", "Joystick fire button or light pen (active low)", "pressed", "released"),
		flag(6, "CASS SW", "Cassette switch sense"),
		flag(7, "ATN OUT", "Serial bus ATN out"),
	}
}
