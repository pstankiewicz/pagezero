package c128

import "strconv"

// The names of the C128's well-known addresses in C128 mode, bank 0 with
// the power-on configuration ($FF00 = $00: BASIC, KERNAL and I/O in), for
// the hover of a number and the debugger's memory view.

// Addresses of the memory map.
const (
	BasicStart = 0x1C01 // the first BASIC line (bank 0)
	BasicEnd   = 0xFF00 // the top of the BASIC text area (bank 0)
	Screen     = 0x0400 // the 40-column text screen of the VIC-IIe
	ScreenSize = 1000
	ColorRAM   = 0xD800 // the VIC-IIe's colour RAM (I/O)
)

type entry struct{ name, desc string }

var exact = map[uint16]entry{}

func one(addr uint16, name, desc string) { exact[addr] = entry{name, desc} }

func two(addr uint16, name, desc string) {
	exact[addr] = entry{name, desc + ", low byte"}
	exact[addr+1] = entry{name, desc + ", high byte"}
}

func span(lo, hi uint16, name, desc string) {
	for a := uint32(lo); a <= uint32(hi); a++ {
		exact[uint16(a)] = entry{name, desc}
	}
}

func init() {
	one(0x0002, "BANK", "JSRFAR, JMPFAR: the bank of the call")
	one(0x0003, "PC_HI", "JSRFAR, JMPFAR: the address of the call, high byte")
	one(0x0004, "PC_LO", "JSRFAR, JMPFAR: the address of the call, low byte")
	one(0x0005, "S_REG", "JSRFAR, JMPFAR: the status register")
	one(0x0006, "A_REG", "JSRFAR, JMPFAR: the accumulator")
	one(0x0007, "X_REG", "JSRFAR, JMPFAR: the X register")
	one(0x0008, "Y_REG", "JSRFAR, JMPFAR: the Y register")
	one(0x0009, "STKPTR", "JSRFAR, JMPFAR: the stack pointer")
	two(0x002D, "TXTTAB", "pointer: start of the BASIC program text (bank 0)")
	two(0x002F, "VARTAB", "pointer: start of the BASIC variables (bank 1)")
	two(0x0031, "ARYTAB", "pointer: start of the BASIC arrays (bank 1)")
	two(0x0033, "STREND", "pointer: end of the BASIC arrays (bank 1)")
	two(0x0035, "FRETOP", "pointer: bottom of string storage (bank 1)")
	two(0x0039, "MAX_MEM_1", "pointer: top of BASIC memory in bank 1 ($FF00)")
	one(0x0090, "STATUS", "KERNAL I/O status word (ST)")
	one(0x0091, "STKEY", "STOP key flag")
	span(0x00A0, 0x00A2, "TIME", "jiffy clock (TI), high byte first, counted by the IRQ")
	one(0x00B7, "FNLEN", "length of the current file name")
	one(0x00B8, "LA", "current logical file number")
	one(0x00B9, "SA", "current secondary address")
	one(0x00BA, "FA", "current device number")
	two(0x00BB, "FNADR", "pointer: the current file name")
	one(0x00C6, "BA", "bank for LOAD, SAVE and VERIFY (SETBNK)")
	one(0x00C7, "FNBANK", "bank of the file name (SETBNK)")
	one(0x00D0, "NDX", "number of keys in the keyboard queue")
	one(0x00D7, "MODE", "active screen: $00 the 40-column VIC-IIe, $80 the 80-column VDC")
	two(0x0314, "CINV", "vector: IRQ handler")
	two(0x0316, "CBINV", "vector: BRK handler")
	two(0x0318, "NMINV", "vector: NMI handler")
	two(0x031A, "IOPEN", "vector: KERNAL OPEN")
	two(0x0326, "IBSOUT", "vector: KERNAL CHROUT")
	span(0x034A, 0x0353, "KEYD", "keyboard queue (10 keys)")
	span(0x07F8, 0x07FF, "SPRPTR", "sprite pointers of the 40-column screen")
	for _, j := range kernalJumps {
		one(j.addr, j.name, "KERNAL: "+j.desc)
		one(j.addr+1, j.name, "KERNAL: "+j.desc+" (jump address)")
		one(j.addr+2, j.name, "KERNAL: "+j.desc+" (jump address)")
	}
	two(0xFFFA, "NMI", "hardware vector: NMI")
	two(0xFFFC, "RESET", "hardware vector: RESET")
	two(0xFFFE, "IRQ", "hardware vector: IRQ and BRK")
}

type jump struct {
	addr       uint16
	name, desc string
}

// kernalJumps is the jump table of the C128 KERNAL: its own entries from
// $FF47 and the C64's from $FF81.
var kernalJumps = []jump{
	{0xFF47, "SPIN_SPOUT", "set up the fast serial bus"},
	{0xFF4A, "CLOSE_ALL", "close all files of a device"},
	{0xFF4D, "C64MODE", "switch to C64 mode"},
	{0xFF50, "DMA_CALL", "send a command to a DMA device (REU)"},
	{0xFF53, "BOOT_CALL", "boot a program from disk"},
	{0xFF56, "PHOENIX", "start the cartridges or boot the disk"},
	{0xFF59, "LKUPLA", "find a logical file number"},
	{0xFF5C, "LKUPSA", "find a secondary address"},
	{0xFF5F, "SWAPPER", "switch between the 40- and 80-column screens"},
	{0xFF62, "DLCHR", "copy the character set to the VDC"},
	{0xFF65, "PFKEY", "define a function key"},
	{0xFF68, "SETBNK", "set the banks of LOAD, SAVE and the file name"},
	{0xFF6B, "GETCFG", "MMU configuration of a bank"},
	{0xFF6E, "JSRFAR", "call a routine in another bank"},
	{0xFF71, "JMPFAR", "jump to another bank"},
	{0xFF74, "INDFET", "read a byte from another bank"},
	{0xFF77, "INDSTA", "write a byte to another bank"},
	{0xFF7A, "INDCMP", "compare with a byte of another bank"},
	{0xFF7D, "PRIMM", "print the text that follows the JSR"},
	{0xFF81, "CINT", "initialise the screen editor and the screens"},
	{0xFF84, "IOINIT", "initialise the I/O"},
	{0xFF87, "RAMTAS", "clear the system RAM, set the pointers"},
	{0xFF8A, "RESTOR", "restore the default vectors"},
	{0xFF8D, "VECTOR", "read or set the vectors"},
	{0xFF90, "SETMSG", "set the message mode"},
	{0xFF93, "SECOND", "send the secondary address after LISTEN"},
	{0xFF96, "TKSA", "send the secondary address after TALK"},
	{0xFF99, "MEMTOP", "read or set the top of memory"},
	{0xFF9C, "MEMBOT", "read or set the bottom of memory"},
	{0xFF9F, "KEY", "scan the keyboard"},
	{0xFFA2, "SETTMO", "set the IEEE time-out"},
	{0xFFA5, "ACPTR", "read a byte from the serial bus"},
	{0xFFA8, "CIOUT", "send a byte to the serial bus"},
	{0xFFAB, "UNTLK", "send UNTALK"},
	{0xFFAE, "UNLSN", "send UNLISTEN"},
	{0xFFB1, "LISTEN", "send LISTEN"},
	{0xFFB4, "TALK", "send TALK"},
	{0xFFB7, "READST", "read the I/O status word"},
	{0xFFBA, "SETLFS", "set the logical file, device and secondary address"},
	{0xFFBD, "SETNAM", "set the file name"},
	{0xFFC0, "OPEN", "open a logical file"},
	{0xFFC3, "CLOSE", "close a logical file"},
	{0xFFC6, "CHKIN", "take input from a logical file"},
	{0xFFC9, "CHKOUT", "send output to a logical file"},
	{0xFFCC, "CLRCHN", "restore the default input and output"},
	{0xFFCF, "CHRIN", "read a character from the input"},
	{0xFFD2, "CHROUT", "write a character to the output"},
	{0xFFD5, "LOAD", "load or verify a file"},
	{0xFFD8, "SAVE", "save memory to a file"},
	{0xFFDB, "SETTIM", "set the jiffy clock"},
	{0xFFDE, "RDTIM", "read the jiffy clock"},
	{0xFFE1, "STOP", "check the STOP key"},
	{0xFFE4, "GETIN", "get a character from the keyboard queue"},
	{0xFFE7, "CLALL", "close all files"},
	{0xFFEA, "UDTIM", "advance the jiffy clock"},
	{0xFFED, "SCRORG", "size of the active screen"},
	{0xFFF0, "PLOT", "read or set the cursor position"},
	{0xFFF3, "IOBASE", "address of the I/O area"},
}

// KernalJumps returns the addresses and names of the KERNAL jump table.
func KernalJumps() map[uint16]string {
	out := make(map[uint16]string, len(kernalJumps))
	for _, j := range kernalJumps {
		out[j.addr] = j.name
	}
	return out
}

func within(addr, lo uint16, desc string) string {
	if addr == lo {
		return desc
	}
	return desc + " (+$" + strconv.FormatUint(uint64(addr-lo), 16) + ")"
}

// Describe returns the name and a description of an address of a C128 in
// C128 mode with the power-on configuration. Both are empty when nothing is
// known about it.
func Describe(addr uint16) (name, desc string) {
	if e, ok := exact[addr]; ok {
		return e.name, e.desc
	}
	if c, r := Find(addr); c != nil && r != nil {
		return r.Name, c.Name + ": " + r.Desc
	}
	a := uint32(addr)
	switch {
	case a < 0x0100:
		return "zero page", within(addr, 0, "zero page (BASIC and KERNAL work area)")
	case a < 0x0200:
		return "stack", within(addr, 0x0100, "the CPU stack ($0100-$01FF)")
	case a < 0x0400:
		return "system", within(addr, 0x0200, "input buffer, KERNAL and BASIC work area, vectors")
	case a < Screen+ScreenSize:
		return "screen", within(addr, Screen, "40-column screen memory (row = offset / 40)")
	case a < 0x0800:
		return "screen", "unused tail of the 40-column screen memory"
	case a < 0x0A00:
		return "BASIC stack", within(addr, 0x0800, "BASIC run-time stack (FOR, GOSUB, DO)")
	case a < 0x1300:
		return "system", within(addr, 0x0A00, "KERNAL and BASIC work area: buffers, sprite shapes ($0E00), function keys ($1000)")
	case a < 0x1C00:
		return "free RAM", within(addr, 0x1300, "free for machine code ($1300-$1BFF)")
	case a == BasicStart-1:
		return "BASIC start", "the byte before the BASIC program: must be 0"
	case a < 0x4000:
		return "BASIC RAM", within(addr, BasicStart, "BASIC program text (the graphics screen of GRAPHIC moves it to $4001)")
	case a < 0x8000:
		return "BASIC ROM", within(addr, 0x4000, "BASIC 7.0 ROM, low ($4000-$7FFF; RAM under it)")
	case a < 0xC000:
		return "BASIC ROM", within(addr, 0x8000, "BASIC 7.0 ROM, high, with the monitor ($8000-$BFFF; RAM under it)")
	case a < 0xD000:
		return "editor ROM", within(addr, 0xC000, "screen editor ROM ($C000-$CFFF)")
	case a >= ColorRAM && a < ColorRAM+ScreenSize:
		return "colour RAM", within(addr, ColorRAM, "colour RAM of the 40-column screen (low nybbles)")
	case a < 0xE000:
		return "I/O", within(addr, 0xD000, "I/O area ($D000-$DFFF)")
	}
	return "KERNAL ROM", within(addr, 0xE000, "KERNAL ROM ($E000-$FFFF; RAM under it)")
}
