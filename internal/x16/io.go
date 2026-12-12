// Package x16 holds the facts of the Commander X16 that PageZero shows: the
// I/O registers at $9F00-$9FFF (the two 65C22 VIAs, the VERA video chip, the
// YM2151 and the emulator's own registers), broken down into bits for the
// debugger's I/O panel and the hover, and the names of the well-known
// addresses for the hover of a number.
//
// The register layout follows the X16 Programmer's Reference Guide
// (github.com/X16Community/x16-docs: chapters 8 Memory Map, 9 VERA
// Programmer's Reference, 11 Sound Programming, 12 I/O Programming) and the
// x16-emulator README (emulator registers $9FB0-$9FBF). The package has no
// dependency on the emulator or the UI.
package x16

import (
	"strconv"

	c64io "pagezero/internal/c64/io"
)

// The I/O chips of the Commander X16. VIA#2 is fitted on the board but
// unused by the KERNAL; x16emu emulates it with -via2.
var (
	// VIA1 is the 65C22 at $9F00-$9F0F: I2C (SMC, RTC), the SNES
	// controllers and the serial bus.
	VIA1 = &c64io.Chip{Name: "VIA#1", Base: 0x9F00, Last: 0x9F0F, Regs: viaRegs(0x9F00, via1PA, via1PB)}
	// VIA2 is the 65C22 at $9F10-$9F1F, free for user software.
	VIA2 = &c64io.Chip{Name: "VIA#2", Base: 0x9F10, Last: 0x9F1F, Regs: viaRegs(0x9F10, nil, nil)}
	// VERA is the video, PSG and PCM chip at $9F20-$9F3F.
	VERA = &c64io.Chip{Name: "VERA", Base: 0x9F20, Last: 0x9F3F, Regs: veraRegs()}
	// YM2151 is the FM sound chip at $9F40-$9F41.
	YM2151 = &c64io.Chip{Name: "YM2151", Base: 0x9F40, Last: 0x9F41, Regs: []c64io.Register{
		{Addr: 0x9F40, Name: "YM_ADDR", Desc: "YM2151 register number for the next write to $9F41", Access: c64io.WriteOnly, Fields: whole("REG", "Register number $00-$FF")},
		{Addr: 0x9F41, Name: "YM_DATA", Desc: "Write: value of the YM2151 register selected at $9F40. Read: status (wait while BUSY is set before the next write)", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "BUSY", "The chip is still taking the last write"),
			num(2, 5, "-", "Unused"),
			flag(1, "TB", "Timer B overflowed"),
			flag(0, "TA", "Timer A overflowed"),
		}},
	}}
	// Emulator is x16emu's own block at $9FB0-$9FBF (real hardware has
	// expansion I/O there).
	Emulator = &c64io.Chip{Name: "x16emu", Base: 0x9FB0, Last: 0x9FBF, Regs: emuRegs()}
)

// Chips returns the I/O chips in address order.
func Chips() []*c64io.Chip { return []*c64io.Chip{VIA1, VIA2, VERA, YM2151, Emulator} }

// Find returns the chip whose address range holds addr and the register
// there; the chip is nil when addr is no I/O register of the X16.
func Find(addr uint16) (*c64io.Chip, *c64io.Register) {
	for _, c := range Chips() {
		if c.Contains(addr) {
			return c, c.Register(addr)
		}
	}
	return nil, nil
}

var via1PA = []c64io.Field{
	flag(7, "NESDAT0", "SNES controller 0 data"),
	flag(6, "NESDAT1", "SNES controller 1 data"),
	flag(5, "NESDAT2", "SNES controller 2 data"),
	flag(4, "NESDAT3", "SNES controller 3 data"),
	flag(3, "NESCLK", "SNES clock (all controllers)"),
	flag(2, "NESLATCH", "SNES latch (all controllers)"),
	flag(1, "I2CCLK", "I2C clock"),
	flag(0, "I2CDATA", "I2C data"),
}

var via1PB = []c64io.Field{
	flag(7, "SERDATAI", "Serial bus DATA in"),
	flag(6, "SERCLKI", "Serial bus CLK in"),
	flag(5, "SERDATAO", "Serial bus DATA out"),
	flag(4, "SERCLKO", "Serial bus CLK out"),
	flag(3, "SERATNO", "Serial bus ATN out"),
	num(0, 3, "-", "Unused"),
}

// viaRegs are the 16 registers of a 65C22 at base; pa and pb name the
// port lines (nil: free lines).
func viaRegs(base uint16, pa, pb []c64io.Field) []c64io.Register {
	if pa == nil {
		pa = perBit("PA", "Port A line")
	}
	if pb == nil {
		pb = perBit("PB", "Port B line")
	}
	return []c64io.Register{
		{Addr: base + 0x0, Name: "PRB", Desc: "Port B data", Access: c64io.ReadWrite, Fields: pb},
		{Addr: base + 0x1, Name: "PRA", Desc: "Port A data (with handshake)", Access: c64io.ReadWrite, Fields: pa},
		{Addr: base + 0x2, Name: "DDRB", Desc: "Port B direction: 1 = output", Access: c64io.ReadWrite, Fields: perBit("DB", "Direction of PB")},
		{Addr: base + 0x3, Name: "DDRA", Desc: "Port A direction: 1 = output", Access: c64io.ReadWrite, Fields: perBit("DA", "Direction of PA")},
		{Addr: base + 0x4, Name: "T1CL", Desc: "Timer 1: read the counter low byte (clears the T1 flag), write the latch low byte", Access: c64io.ReadWrite, Fields: whole("T1L", "Low byte")},
		{Addr: base + 0x5, Name: "T1CH", Desc: "Timer 1 counter high byte: a write loads the latch into the counter and starts it", Access: c64io.ReadWrite, Fields: whole("T1H", "High byte")},
		{Addr: base + 0x6, Name: "T1LL", Desc: "Timer 1 latch, low byte", Access: c64io.ReadWrite, Fields: whole("T1LL", "Low byte")},
		{Addr: base + 0x7, Name: "T1LH", Desc: "Timer 1 latch, high byte", Access: c64io.ReadWrite, Fields: whole("T1LH", "High byte")},
		{Addr: base + 0x8, Name: "T2CL", Desc: "Timer 2: read the counter low byte (clears the T2 flag), write the latch low byte", Access: c64io.ReadWrite, Fields: whole("T2L", "Low byte")},
		{Addr: base + 0x9, Name: "T2CH", Desc: "Timer 2 counter high byte: a write starts the timer", Access: c64io.ReadWrite, Fields: whole("T2H", "High byte")},
		{Addr: base + 0xA, Name: "SR", Desc: "Shift register", Access: c64io.ReadWrite, Fields: whole("SR", "Shift register")},
		{Addr: base + 0xB, Name: "ACR", Desc: "Auxiliary control: timer modes, shift register, latching", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flagV(7, "T1PB7", "Timer 1 drives PB7", "off", "on"),
			flagV(6, "T1FREE", "Timer 1 mode", "one shot", "free running"),
			flagV(5, "T2CNT", "Timer 2 mode", "one shot", "counts PB6 pulses"),
			num(2, 3, "SRMODE", "Shift register mode (0 off)"),
			flag(1, "PBLATCH", "Latch port B on CB1"),
			flag(0, "PALATCH", "Latch port A on CA1"),
		}},
		{Addr: base + 0xC, Name: "PCR", Desc: "Peripheral control: CA1, CA2, CB1, CB2 modes", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(5, 3, "CB2", "CB2 control"),
			flag(4, "CB1", "CB1 edge: 1 = rising"),
			num(1, 3, "CA2", "CA2 control"),
			flag(0, "CA1", "CA1 edge: 1 = rising"),
		}},
		{Addr: base + 0xD, Name: "IFR", Desc: "Interrupt flags: write 1 to a bit to clear it", Access: c64io.ReadWrite, Fields: viaIRQ("IRQ", "Any enabled flag is set")},
		{Addr: base + 0xE, Name: "IER", Desc: "Interrupt enable: write bit 7 = 1 to set the 1 bits, bit 7 = 0 to clear them", Access: c64io.ReadWrite, Fields: viaIRQ("SET", "Set (1) or clear (0) the bits written as 1")},
		{Addr: base + 0xF, Name: "PRA_NH", Desc: "Port A data without handshake", Access: c64io.ReadWrite, Fields: pa},
	}
}

func viaIRQ(top, topDesc string) []c64io.Field {
	return []c64io.Field{
		flag(7, top, topDesc),
		flag(6, "T1", "Timer 1"),
		flag(5, "T2", "Timer 2"),
		flag(4, "CB1", "CB1 edge"),
		flag(3, "CB2", "CB2 edge"),
		flag(2, "SR", "Shift register done"),
		flag(1, "CA1", "CA1 edge"),
		flag(0, "CA2", "CA2 edge"),
	}
}

func veraRegs() []c64io.Register {
	layer := func(n string, base uint16) []c64io.Register {
		return []c64io.Register{
			{Addr: base, Name: "L" + n + "_CONFIG", Desc: "Layer " + n + ": map size, colour depth, bitmap mode", Access: c64io.ReadWrite, Fields: []c64io.Field{
				{Name: "MAPH", Shift: 6, Width: 2, Desc: "Map height", Values: []string{"32", "64", "128", "256"}},
				{Name: "MAPW", Shift: 4, Width: 2, Desc: "Map width", Values: []string{"32", "64", "128", "256"}},
				flag(3, "T256C", "1 bpp tiles: 256 foreground colours"),
				flag(2, "BITMAP", "Bitmap mode instead of tiles"),
				{Name: "DEPTH", Shift: 0, Width: 2, Desc: "Colour depth", Values: []string{"1 bpp", "2 bpp", "4 bpp", "8 bpp"}},
			}},
			{Addr: base + 1, Name: "L" + n + "_MAPBASE", Desc: "Layer " + n + ": map base address in VRAM, bits 16-9", Access: c64io.ReadWrite, Fields: whole("MAPBASE", "VRAM address / 512")},
			{Addr: base + 2, Name: "L" + n + "_TILEBASE", Desc: "Layer " + n + ": tile base address in VRAM (bits 16-11) and tile size", Access: c64io.ReadWrite, Fields: []c64io.Field{
				num(2, 6, "TILEBASE", "VRAM address / 2048"),
				flagV(1, "TILEH", "Tile height", "8", "16"),
				flagV(0, "TILEW", "Tile width", "8", "16"),
			}},
			{Addr: base + 3, Name: "L" + n + "_HSCROLL_L", Desc: "Layer " + n + ": horizontal scroll, bits 7-0", Access: c64io.ReadWrite, Fields: whole("HSCROLL", "Bits 7-0")},
			{Addr: base + 4, Name: "L" + n + "_HSCROLL_H", Desc: "Layer " + n + ": horizontal scroll, bits 11-8", Access: c64io.ReadWrite, Fields: []c64io.Field{num(4, 4, "-", "Unused"), num(0, 4, "HSCROLL", "Bits 11-8")}},
			{Addr: base + 5, Name: "L" + n + "_VSCROLL_L", Desc: "Layer " + n + ": vertical scroll, bits 7-0", Access: c64io.ReadWrite, Fields: whole("VSCROLL", "Bits 7-0")},
			{Addr: base + 6, Name: "L" + n + "_VSCROLL_H", Desc: "Layer " + n + ": vertical scroll, bits 11-8", Access: c64io.ReadWrite, Fields: []c64io.Field{num(4, 4, "-", "Unused"), num(0, 4, "VSCROLL", "Bits 11-8")}},
		}
	}
	regs := []c64io.Register{
		{Addr: 0x9F20, Name: "ADDRx_L", Desc: "VRAM address bits 7-0 of the data port chosen by ADDRSEL ($9F25 bit 0)", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 7-0")},
		{Addr: 0x9F21, Name: "ADDRx_M", Desc: "VRAM address bits 15-8 of the data port chosen by ADDRSEL", Access: c64io.ReadWrite, Fields: whole("ADDR", "Bits 15-8")},
		{Addr: 0x9F22, Name: "ADDRx_H", Desc: "VRAM address bit 16 and the step after each access of the data port", Access: c64io.ReadWrite, Fields: []c64io.Field{
			{Name: "INCR", Shift: 4, Width: 4, Desc: "Address increment", Values: []string{"0", "1", "2", "4", "8", "16", "32", "64", "128", "256", "512", "40", "80", "160", "320", "640"}},
			flagV(3, "DECR", "Direction of the step", "up", "down"),
			flag(2, "NIBINC", "Nibble increment (4-bit mode)"),
			flag(1, "NIBADDR", "Nibble address (4-bit mode)"),
			flag(0, "ADDR16", "VRAM address bit 16"),
		}},
		{Addr: 0x9F23, Name: "DATA0", Desc: "VRAM data port 0: reads or writes the byte at address 0, then steps it", Access: c64io.ReadWrite, Fields: whole("DATA", "VRAM byte")},
		{Addr: 0x9F24, Name: "DATA1", Desc: "VRAM data port 1: reads or writes the byte at address 1, then steps it", Access: c64io.ReadWrite, Fields: whole("DATA", "VRAM byte")},
		{Addr: 0x9F25, Name: "CTRL", Desc: "Reset, the register bank of $9F29-$9F2C (DCSEL) and the data port address (ADDRSEL)", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "RESET", "Write 1: reset the VERA"),
			num(1, 6, "DCSEL", "Bank of $9F29-$9F2C: 0 video, 1 active area, 2-6 FX, 63 version"),
			flag(0, "ADDRSEL", "Address registers of data port 0 or 1"),
		}},
		{Addr: 0x9F26, Name: "IEN", Desc: "Interrupt enable, and bit 8 of the IRQ line and of the scan line", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "IRQLINE8", "Bit 8 of the IRQ line (write)"),
			flag(6, "SCANLINE8", "Bit 8 of the current scan line (read)"),
			num(4, 2, "-", "Unused"),
			flag(3, "AFLOW", "Audio FIFO low"),
			flag(2, "SPRCOL", "Sprite collision"),
			flag(1, "LINE", "Line interrupt"),
			flag(0, "VSYNC", "Vertical sync"),
		}},
		{Addr: 0x9F27, Name: "ISR", Desc: "Interrupt status: write 1 to VSYNC, LINE or SPRCOL to acknowledge it", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(4, 4, "SPRCOLS", "Collision mask of the colliding sprites"),
			flag(3, "AFLOW", "Audio FIFO low"),
			flag(2, "SPRCOL", "Sprite collision"),
			flag(1, "LINE", "Line interrupt"),
			flag(0, "VSYNC", "Vertical sync"),
		}},
		{Addr: 0x9F28, Name: "IRQLINE_L", Desc: "Write: IRQ line bits 7-0. Read: current scan line bits 7-0 (SCANLINE_L)", Access: c64io.ReadWrite, Fields: whole("LINE", "Bits 7-0")},
		{Addr: 0x9F29, Name: "DC_VIDEO", Desc: "With DCSEL=0: outputs and layers (DCSEL=1: DC_HSTART; 2-6: FX registers; 63: \"V\")", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "FIELD", "Current field (interlaced)"),
			flag(6, "SPRITES", "Sprites on"),
			flag(5, "LAYER1", "Layer 1 on"),
			flag(4, "LAYER0", "Layer 0 on"),
			flag(3, "240P", "NTSC/RGB: 240p progressive"),
			flag(2, "CHROMAOFF", "NTSC: no chroma; RGB: HV sync"),
			{Name: "OUTPUT", Shift: 0, Width: 2, Desc: "Output mode", Values: []string{"off", "VGA", "NTSC", "RGB interlaced"}},
		}},
		{Addr: 0x9F2A, Name: "DC_HSCALE", Desc: "With DCSEL=0: horizontal scale of the active display ($80 = 1:1, $40 = 2x)", Access: c64io.ReadWrite, Fields: whole("HSCALE", "Scale")},
		{Addr: 0x9F2B, Name: "DC_VSCALE", Desc: "With DCSEL=0: vertical scale of the active display ($80 = 1:1, $40 = 2x)", Access: c64io.ReadWrite, Fields: whole("VSCALE", "Scale")},
		{Addr: 0x9F2C, Name: "DC_BORDER", Desc: "With DCSEL=0: border colour (palette index)", Access: c64io.ReadWrite, Fields: whole("BORDER", "Palette index 0-255")},
	}
	regs = append(regs, layer("0", 0x9F2D)...)
	regs = append(regs, layer("1", 0x9F34)...)
	regs = append(regs,
		c64io.Register{Addr: 0x9F3B, Name: "AUDIO_CTRL", Desc: "PCM audio: FIFO state, format and volume", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "FIFO", "Read: FIFO full. Write 1: empty the FIFO"),
			flag(6, "FIFOEMPTY", "Read: FIFO empty"),
			flag(5, "16BIT", "16-bit samples"),
			flag(4, "STEREO", "Stereo samples"),
			num(0, 4, "VOLUME", "PCM volume 0-15"),
		}},
		c64io.Register{Addr: 0x9F3C, Name: "AUDIO_RATE", Desc: "PCM sample rate: 128 = 48828 Hz, 0 stops playback", Access: c64io.ReadWrite, Fields: whole("RATE", "Rate 0-128")},
		c64io.Register{Addr: 0x9F3D, Name: "AUDIO_DATA", Desc: "PCM FIFO: each write adds a byte", Access: c64io.WriteOnly, Fields: whole("DATA", "Sample byte")},
		c64io.Register{Addr: 0x9F3E, Name: "SPI_DATA", Desc: "SD card SPI: the byte to send or the byte received", Access: c64io.ReadWrite, Fields: whole("DATA", "SPI byte")},
		c64io.Register{Addr: 0x9F3F, Name: "SPI_CTRL", Desc: "SD card SPI control", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(7, "BUSY", "A transfer is running"),
			num(3, 4, "-", "Unused"),
			flag(2, "AUTOTX", "Auto-transmit on read"),
			flag(1, "SLOW", "Slow clock (390 kHz)"),
			flag(0, "SELECT", "Select the SD card"),
		}},
	)
	return regs
}

func emuRegs() []c64io.Register {
	r := func(addr uint16, name, desc string) c64io.Register {
		return c64io.Register{Addr: addr, Name: name, Desc: desc, Access: c64io.ReadWrite, Fields: whole(name, desc)}
	}
	return []c64io.Register{
		r(0x9FB0, "EMU_DEBUG", "Debugger on (1) or off (0), overriding -debug"),
		r(0x9FB1, "EMU_VLOG", "Log VRAM accesses to the console (1)"),
		r(0x9FB2, "EMU_KLOG", "Log keyboard events to the console (1)"),
		r(0x9FB3, "EMU_ECHO", "Echo of BSOUT to the console: 0 off, 1 raw, 2 cooked, 3 ISO"),
		r(0x9FB4, "EMU_SAVEX", "Save a dump on exit (1) when PC reaches $FFFF"),
		r(0x9FB5, "EMU_GIF", "GIF recorder: 0 pause, 1 one frame, 2 record (needs -gif)"),
		r(0x9FB6, "EMU_WAV", "WAV recorder: 0 pause, 1 record, 2 start on sound (needs -wav)"),
		r(0x9FB7, "EMU_NOKEYS", "1: the emulator leaves its command keys to the program"),
		r(0x9FB8, "EMU_CLK0", "Read: latch the CPU clock counter, bits 7-0. Write: reset it"),
		r(0x9FB9, "EMU_CLK1", "Read: latched clock bits 15-8. Write: print \"User debug 1: $xx\""),
		r(0x9FBA, "EMU_CLK2", "Read: latched clock bits 23-16. Write: print \"User debug 2: $xx\""),
		r(0x9FBB, "EMU_CLK3", "Read: latched clock bits 31-24. Write: print the character on the console"),
		r(0x9FBC, "EMU_UNUSED", "Unused"),
		r(0x9FBD, "EMU_KEYMAP", "Keymap index of -keymap"),
		r(0x9FBE, "EMU_ID1", "Reads $31 (\"1\") under the emulator"),
		r(0x9FBF, "EMU_ID2", "Reads $36 (\"6\") under the emulator"),
	}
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
