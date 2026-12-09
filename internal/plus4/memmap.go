package plus4

import "strconv"

// The names of the Plus/4's well-known addresses, for the hover of a number
// and the debugger's memory view. The BASIC 3.5 pointers were read from a
// running xplus4; the KERNAL cells and vectors were read from the KERNAL's
// own code (SETNAM, SETLFS, READST, UDTIM, GETIN and the jump table).

// Addresses of the memory map.
const (
	BasicStart = 0x1001 // the first BASIC line
	BasicEnd   = 0xFD00 // the first address above BASIC's memory (MEMSIZ)
	Attributes = 0x0800 // colour and luminance of the text screen
	Screen     = 0x0C00 // the text screen, 40 x 25
	ScreenSize = 1000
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
	one(0x0000, "PDIR", "7501 data direction register (1 = output)")
	one(0x0001, "PORT", "7501 port: serial bus and cassette lines (no memory banking)")
	two(0x002B, "TXTTAB", "pointer: start of the BASIC program text")
	two(0x002D, "VARTAB", "pointer: start of the BASIC variables (end of the program)")
	two(0x002F, "ARYTAB", "pointer: start of the BASIC arrays")
	two(0x0031, "STREND", "pointer: end of the BASIC arrays (start of free memory)")
	two(0x0033, "FRETOP", "pointer: bottom of string storage")
	two(0x0035, "FRESPC", "pointer: the string most recently made")
	two(0x0037, "MEMSIZ", "pointer: top of BASIC memory ($FD00)")
	two(0x0039, "CURLIN", "BASIC: current line number; high byte $FF means direct mode")
	one(0x0090, "STATUS", "KERNAL I/O status word (ST)")
	one(0x0091, "STKEY", "STOP key flag")
	one(0x009A, "MSGFLG", "KERNAL message mode (SETMSG)")
	span(0x00A3, 0x00A5, "TIME", "jiffy clock (TI), high byte first, counted by the IRQ")
	one(0x00AB, "FNLEN", "length of the current file name")
	one(0x00AC, "LA", "current logical file number")
	one(0x00AD, "SA", "current secondary address")
	one(0x00AE, "FA", "current device number")
	two(0x00AF, "FNADR", "pointer: the current file name")
	one(0x00EF, "NDX", "number of keys in the keyboard queue")
	two(0x0314, "CINV", "vector: IRQ handler")
	two(0x0316, "CBINV", "vector: BRK handler")
	two(0x0318, "IOPEN", "vector: KERNAL OPEN")
	two(0x031A, "ICLOSE", "vector: KERNAL CLOSE")
	two(0x031C, "ICHKIN", "vector: KERNAL CHKIN")
	two(0x031E, "ICKOUT", "vector: KERNAL CHKOUT")
	two(0x0320, "ICLRCH", "vector: KERNAL CLRCHN")
	two(0x0322, "IBASIN", "vector: KERNAL CHRIN")
	two(0x0324, "IBSOUT", "vector: KERNAL CHROUT")
	two(0x0326, "ISTOP", "vector: KERNAL STOP")
	two(0x0328, "IGETIN", "vector: KERNAL GETIN")
	two(0x032A, "ICLALL", "vector: KERNAL CLALL")
	span(0x0527, 0x0530, "KEYD", "keyboard queue (10 keys)")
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

// kernalJumps is the jump table of the Plus/4 KERNAL: the C64's entries
// from $FF81 and four of its own.
var kernalJumps = []jump{
	{0xFF49, "DEFKEY", "define a function key"},
	{0xFF4C, "PRINT", "print a character to the screen"},
	{0xFF4F, "PRIMM", "print the text that follows the JSR"},
	{0xFF52, "MONITOR", "enter the built-in monitor"},
	{0xFF81, "CINT", "initialise the screen editor and the TED"},
	{0xFF84, "IOINIT", "initialise the I/O"},
	{0xFF87, "RAMTAS", "test RAM, set the memory pointers"},
	{0xFF8A, "RESTOR", "restore the default vectors"},
	{0xFF8D, "VECTOR", "read or set the vectors"},
	{0xFF90, "SETMSG", "set the message mode"},
	{0xFF93, "SECOND", "send the secondary address after LISTEN"},
	{0xFF96, "TKSA", "send the secondary address after TALK"},
	{0xFF99, "MEMTOP", "read or set the top of memory"},
	{0xFF9C, "MEMBOT", "read or set the bottom of memory"},
	{0xFF9F, "SCNKEY", "scan the keyboard"},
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
	{0xFFED, "SCREEN", "screen size in columns and rows"},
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

// Describe returns the name and a description of an address of the Plus/4
// in its power-on configuration (ROMs switched in). Both are empty when
// nothing is known about it.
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
	case a < 0x0800:
		return "system", within(addr, 0x0200, "BASIC and KERNAL work area")
	case a < Attributes+ScreenSize:
		return "attributes", within(addr, Attributes, "screen attributes: colour (bits 0-3), luminance (bits 4-6), flash (bit 7)")
	case a < Screen:
		return "attributes", "unused tail of the attribute memory"
	case a < Screen+ScreenSize:
		return "screen", within(addr, Screen, "screen memory (40 columns: row = offset / 40)")
	case a < BasicStart-1:
		return "screen", "unused tail of the screen memory"
	case a == BasicStart-1:
		return "BASIC start", "the byte before the BASIC program: must be 0"
	case a < 0x8000:
		return "BASIC RAM", within(addr, BasicStart, "BASIC program and variables / free RAM")
	case a < 0xC000:
		return "BASIC ROM", within(addr, 0x8000, "BASIC 3.5 ROM ($8000-$BFFF; RAM under it)")
	case a >= 0xD000 && a < 0xD800:
		return "character ROM", within(addr, 0xD000, "character set in the KERNAL ROM ($D000-$D7FF)")
	case a >= 0xFD00 && a < 0xFF00:
		return "I/O", within(addr, 0xFD00, "I/O area ($FD00-$FEFF: ACIA, ports, ROM bank select at $FDD0)")
	case a >= 0xFF00 && a < 0xFF40:
		return "TED", within(addr, 0xFF00, "TED register area ($FF00-$FF3F)")
	}
	return "KERNAL ROM", within(addr, 0xC000, "KERNAL ROM ($C000-$FFFF; RAM under it)")
}
