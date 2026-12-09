// Package c128 holds the facts of the Commodore 128 in C128 mode that
// PageZero shows: the I/O registers the C128 adds to the C64's (the two new
// VIC-IIe registers, the MMU at $D500 and its mirror at $FF00, the VDC's two
// ports at $D600), broken down into bits for the debugger's I/O panel and
// the hover, and the names of the well-known addresses for the hover of a
// number. The VIC-II, SID and CIA registers are the C64's (package
// c64/io); the C128's VIC-IIe adds $D02F and $D030 to them.
//
// The tables follow the Commodore 128 Programmer's Reference Guide (the
// MMU, the VDC and the memory map chapter). The zero page and the jump table
// were checked against the KERNAL of a real VICE install (318020-05:
// SETNAM, SETLFS, SETBNK, UDTIM and the jump table) and against a running
// x128 (see the real VICE tests). The package has no dependency on VICE or
// the UI.
package c128

import (
	"strconv"

	c64io "pagezero/internal/c64/io"
)

// The chips of the C128 that the C64 does not have.
var (
	// VICE is the VIC-IIe's two extra registers at $D02F and $D030 (the
	// first 47 are the C64's VIC-II).
	VICE = &c64io.Chip{Name: "VIC-IIe", Base: 0xD02F, Last: 0xD030, Regs: []c64io.Register{
		{Addr: 0xD02F, Name: "XSCAN", Desc: "Extra keyboard lines K0-K2 for the C128's numeric pad and extra keys", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flag(0, "K0", "Keyboard line K0"), flag(1, "K1", "Keyboard line K1"), flag(2, "K2", "Keyboard line K2"),
			num(3, 5, "-", "Not used; read as 1"),
		}},
		{Addr: 0xD030, Name: "CLKRATE", Desc: "Processor speed (FAST and SLOW) and the VIC-IIe test bit", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flagV(0, "FAST", "CPU clock: 2 MHz blanks the 40-column screen", "1 MHz", "2 MHz"),
			flag(1, "TEST", "Test bit (keep 0)"),
			num(2, 6, "-", "Not used; read as 1"),
		}},
	}}
	// MMU is the 8722 memory management unit at $D500-$D50B.
	MMU = &c64io.Chip{Name: "MMU", Base: 0xD500, Last: 0xD50B, Regs: mmuRegs()}
	// VDC is the 8563 80-column controller: two ports at $D600 and $D601,
	// through which its 37 internal registers and its own 16 or 64 KiB of
	// RAM are reached.
	VDC = &c64io.Chip{Name: "VDC", Base: 0xD600, Last: 0xD601, Regs: []c64io.Register{
		{Addr: 0xD600, Name: "VDCADR", Desc: "VDC address (write: the number of the internal register) and status (read)", Access: c64io.ReadWrite, Fields: []c64io.Field{
			num(0, 3, "VER", "Read: chip version; write: register number bits 0-2"),
			num(3, 2, "REG", "Write: register number bits 3-4"),
			flag(5, "VBLANK", "Read: vertical blanking"),
			flag(6, "LP", "Read: light pen latched"),
			flagV(7, "READY", "Read: the last access is done", "busy", "ready"),
		}},
		{Addr: 0xD601, Name: "VDCDAT", Desc: "VDC data: reads or writes the internal register chosen at $D600 (wait for READY first)", Access: c64io.ReadWrite, Fields: whole("DATA", "Register value")},
	}}
	// MMUHigh is the MMU's mirror at $FF00-$FF04, visible in every bank:
	// the configuration register and the four load registers.
	MMUHigh = &c64io.Chip{Name: "MMU $FF00", Base: 0xFF00, Last: 0xFF04, Regs: []c64io.Register{
		{Addr: 0xFF00, Name: "CR", Desc: "Configuration register (the same as $D500), visible in every configuration", Access: c64io.ReadWrite, Fields: crFields()},
		{Addr: 0xFF01, Name: "LCRA", Desc: "Write any value: load the configuration from PCRA ($D501)", Access: c64io.WriteOnly, Fields: whole("ANY", "Any value; a read gives PCRA")},
		{Addr: 0xFF02, Name: "LCRB", Desc: "Write any value: load the configuration from PCRB ($D502)", Access: c64io.WriteOnly, Fields: whole("ANY", "Any value; a read gives PCRB")},
		{Addr: 0xFF03, Name: "LCRC", Desc: "Write any value: load the configuration from PCRC ($D503)", Access: c64io.WriteOnly, Fields: whole("ANY", "Any value; a read gives PCRC")},
		{Addr: 0xFF04, Name: "LCRD", Desc: "Write any value: load the configuration from PCRD ($D504)", Access: c64io.WriteOnly, Fields: whole("ANY", "Any value; a read gives PCRD")},
	}}
)

// Chips returns the I/O chips of the C128 in address order: the 8502
// port, the VIC-II with the VIC-IIe's extras, SID, MMU, VDC, CIA 1, CIA 2
// and the MMU's mirror.
func Chips() []*c64io.Chip {
	return []*c64io.Chip{Port, vic, VICE, sid, MMU, VDC, c64io.CIA1, c64io.CIA2, MMUHigh}
}

// Port is the 8502's on-chip port at $00/$01. In C128 mode the MMU does
// the banking; bits 0-2 count in C64 mode only.
var Port = &c64io.Chip{Name: "8502 port", Base: 0x0000, Last: 0x0001, Regs: []c64io.Register{
	{Addr: 0, Name: "D8502", Desc: "8502 data direction register: 1 = output, 0 = input", Access: c64io.ReadWrite, Fields: func() []c64io.Field {
		out := make([]c64io.Field, 8)
		for i := range out {
			n := strconv.Itoa(i)
			out[i] = flagV(uint8(i), "D"+n, "Direction of port bit "+n, "input", "output")
		}
		return out
	}()},
	{Addr: 1, Name: "R8502", Desc: "8502 port: cassette lines and the CAPS LOCK key; bits 0-2 bank only in C64 mode", Access: c64io.ReadWrite, Fields: []c64io.Field{
		num(0, 3, "C64MAP", "LORAM, HIRAM, CHAREN of C64 mode (the MMU banks in C128 mode)"),
		flag(3, "CASS WRITE", "Cassette write line"),
		flagV(4, "CASS SENSE", "Cassette switch sense", "key pressed", "no key"),
		flagV(5, "CASS MOTOR", "Cassette motor (inverted)", "motor on", "motor off"),
		flagV(6, "CAPS", "CAPS LOCK key (read)", "down", "up"),
		flag(7, "-", "Not used"),
	}},
}}

// vic is the C64's VIC-II without its mirrors past $D02E: on the C128
// $D02F and $D030 are registers of their own.
var vic = &c64io.Chip{Name: c64io.VIC.Name, Base: 0xD000, Last: 0xD02E, Regs: c64io.VIC.Regs}

// sid is the C64's SID; on the C128 it repeats only up to $D4FF.
var sid = &c64io.Chip{Name: c64io.SID.Name, Base: 0xD400, Last: 0xD4FF, Period: c64io.SID.Period, Regs: c64io.SID.Regs}

// Find returns the chip whose address range holds addr and the register
// there; the chip is nil when addr is no I/O register of the C128.
func Find(addr uint16) (*c64io.Chip, *c64io.Register) {
	for _, c := range Chips() {
		if c.Contains(addr) {
			return c, c.Register(addr)
		}
	}
	return nil, nil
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

// crFields are the bits of the configuration register ($D500, $FF00) and
// of the four preconfiguration registers.
func crFields() []c64io.Field {
	return []c64io.Field{
		flagV(0, "IO", "$D000-$DFFF", "I/O", "RAM or ROM (as bits 4-5)"),
		flagV(1, "LO", "$4000-$7FFF", "BASIC ROM (low)", "RAM"),
		{Name: "MID", Shift: 2, Width: 2, Desc: "$8000-$BFFF", Values: []string{"BASIC ROM (high)", "internal function ROM", "external function ROM", "RAM"}},
		{Name: "HI", Shift: 4, Width: 2, Desc: "$C000-$FFFF", Values: []string{"KERNAL, editor and character ROM", "internal function ROM", "external function ROM", "RAM"}},
		{Name: "BANK", Shift: 6, Width: 2, Desc: "RAM bank (banks 2 and 3 only with 256 KiB)", Values: []string{"bank 0", "bank 1", "bank 2", "bank 3"}},
	}
}

func mmuRegs() []c64io.Register {
	r := []c64io.Register{
		{Addr: 0xD500, Name: "CR", Desc: "Configuration register: what the CPU sees in each area, and the RAM bank", Access: c64io.ReadWrite, Fields: crFields()},
	}
	for i, n := range []string{"A", "B", "C", "D"} {
		r = append(r, c64io.Register{Addr: 0xD501 + uint16(i), Name: "PCR" + n,
			Desc: "Preconfiguration " + n + ": a configuration that a write to $FF0" + strconv.Itoa(i+1) + " loads", Access: c64io.ReadWrite, Fields: crFields()})
	}
	r = append(r,
		c64io.Register{Addr: 0xD505, Name: "MCR", Desc: "Mode configuration: CPU, C64 mode, the GAME and EXROM lines, the 40/80 key", Access: c64io.ReadWrite, Fields: []c64io.Field{
			flagV(0, "CPU", "Processor", "Z80", "8502"),
			num(1, 2, "-", "Not used"),
			flag(3, "FSDIR", "Fast serial direction"),
			flag(4, "GAME", "GAME line of the expansion port (read)"),
			flag(5, "EXROM", "EXROM line of the expansion port (read)"),
			flagV(6, "C64", "Mode", "C128", "C64"),
			flagV(7, "4080", "40/80 DISPLAY key (read)", "down", "up"),
		}},
		c64io.Register{Addr: 0xD506, Name: "RCR", Desc: "RAM configuration: the common RAM and the VIC-IIe's RAM bank", Access: c64io.ReadWrite, Fields: []c64io.Field{
			{Name: "SIZE", Shift: 0, Width: 2, Desc: "Size of the common RAM", Values: []string{"1 KiB", "4 KiB", "8 KiB", "16 KiB"}},
			{Name: "SHARE", Shift: 2, Width: 2, Desc: "Common RAM", Values: []string{"none", "at the bottom", "at the top", "bottom and top"}},
			num(4, 2, "-", "Not used"),
			{Name: "VBANK", Shift: 6, Width: 2, Desc: "RAM bank the VIC-IIe reads", Values: []string{"bank 0", "bank 1", "bank 2", "bank 3"}},
		}},
		c64io.Register{Addr: 0xD507, Name: "P0L", Desc: "Page 0 pointer, page: where the zero page is (write P0H first)", Access: c64io.ReadWrite, Fields: whole("PAGE", "Page number")},
		c64io.Register{Addr: 0xD508, Name: "P0H", Desc: "Page 0 pointer, bank", Access: c64io.ReadWrite, Fields: []c64io.Field{num(0, 4, "BANK", "Bank number"), num(4, 4, "-", "Not used")}},
		c64io.Register{Addr: 0xD509, Name: "P1L", Desc: "Page 1 pointer, page: where the stack is (write P1H first)", Access: c64io.ReadWrite, Fields: whole("PAGE", "Page number")},
		c64io.Register{Addr: 0xD50A, Name: "P1H", Desc: "Page 1 pointer, bank", Access: c64io.ReadWrite, Fields: []c64io.Field{num(0, 4, "BANK", "Bank number"), num(4, 4, "-", "Not used")}},
		c64io.Register{Addr: 0xD50B, Name: "VR", Desc: "MMU version and the number of RAM banks", Access: c64io.ReadOnly, Fields: []c64io.Field{
			num(0, 4, "VER", "MMU version"), num(4, 4, "BANKS", "Number of 64 KiB RAM banks"),
		}},
	)
	return r
}
