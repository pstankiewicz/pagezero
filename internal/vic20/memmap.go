package vic20

// The names of the VIC-20's well-known addresses, for the hover of a number
// and the debugger's memory view. The zero page, page 2 and page 3 follow
// the memory map of the VIC-20 Programmer's Reference Guide; the labels are
// the KERNAL's own, the ones the C64 kept. The KERNAL jump table and the
// hardware vectors are those of the VIC-20 ROM.

type entry struct{ name, desc string }

var exact = map[uint16]entry{}

func one(addr uint16, name, desc string) { exact[addr] = entry{name, desc} }

// two registers a little-endian pointer at addr, addr+1.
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
	one(0x0000, "USRPOK", "USR function: JMP opcode")
	two(0x0001, "USRADD", "USR function: address of the machine code routine")
	two(0x0003, "ADRAY1", "vector: float to integer conversion")
	two(0x0005, "ADRAY2", "vector: integer to float conversion")
	two(0x0014, "LINNUM", "integer value: line number, or the address for POKE, WAIT and SYS")
	two(0x002B, "TXTTAB", "pointer: start of the BASIC program text")
	two(0x002D, "VARTAB", "pointer: start of the BASIC simple variables (end of the program)")
	two(0x002F, "ARYTAB", "pointer: start of the BASIC arrays")
	two(0x0031, "STREND", "pointer: end of the BASIC arrays (start of free memory)")
	two(0x0033, "FRETOP", "pointer: bottom of string storage (strings grow down from here)")
	two(0x0037, "MEMSIZ", "pointer: top of BASIC memory")
	two(0x0039, "CURLIN", "BASIC: current line number; high byte $FF means direct mode")
	two(0x003B, "OLDLIN", "BASIC: previous line number (for CONT)")
	two(0x003D, "OLDTXT", "BASIC: pointer to the statement to continue with (CONT)")
	two(0x003F, "DATLIN", "BASIC: line number of the current DATA statement")
	two(0x0041, "DATPTR", "BASIC: pointer to the current DATA item")
	two(0x0043, "INPPTR", "BASIC: pointer to the source of INPUT")
	span(0x0061, 0x0066, "FAC1", "floating point accumulator 1")
	span(0x0069, 0x006E, "FAC2", "floating point accumulator 2")
	span(0x0073, 0x008A, "CHRGET", "CHRGET: the routine that reads the next BASIC character (copied from ROM)")
	two(0x007A, "TXTPTR", "BASIC: pointer into the program text (inside CHRGET)")
	span(0x008B, 0x008F, "RNDX", "RND seed")
	one(0x0090, "STATUS", "KERNAL I/O status word (ST)")
	one(0x0091, "STKEY", "STOP key flag")
	one(0x0098, "LDTND", "number of open files")
	one(0x0099, "DFLTN", "current input device (0 = keyboard)")
	one(0x009A, "DFLTO", "current output device (3 = screen)")
	span(0x00A0, 0x00A2, "TIME", "jiffy clock (TI), counted by the IRQ 60 times a second")
	two(0x00B2, "TAPE1", "pointer: start of the tape buffer")
	one(0x00B7, "FNLEN", "length of the current file name")
	one(0x00B8, "LA", "current logical file number")
	one(0x00B9, "SA", "current secondary address")
	one(0x00BA, "FA", "current device number")
	two(0x00BB, "FNADR", "pointer: current file name")
	one(0x00C5, "LSTX", "key pressed at the last scan (64 = none)")
	one(0x00C6, "NDX", "number of characters in the keyboard buffer")
	one(0x00C7, "RVS", "reverse character flag")
	one(0x00CB, "SFDX", "key pressed now (64 = none)")
	one(0x00CC, "BLNSW", "cursor blink enable (0 = blink)")
	two(0x00D1, "PNT", "pointer: start of the screen line of the cursor")
	one(0x00D3, "PNTR", "cursor column on the current line")
	one(0x00D5, "LNMX", "length of the current screen line (21, 43, 65 or 87)")
	one(0x00D6, "TBLX", "cursor row")
	one(0x00D8, "INSRT", "number of inserts outstanding")
	span(0x00D9, 0x00F0, "LDTB1", "screen line link table")
	two(0x00F3, "USER", "pointer: colour RAM of the current screen line")
	span(0x00FB, 0x00FE, "free", "free zero page bytes")

	span(0x0200, 0x0258, "BUF", "BASIC input buffer (the screen line being typed)")
	span(0x0259, 0x0262, "LAT", "KERNAL table of active logical file numbers")
	span(0x0263, 0x026C, "FAT", "KERNAL table of device numbers of the active files")
	span(0x026D, 0x0276, "SAT", "KERNAL table of secondary addresses of the active files")
	span(0x0277, 0x0280, "KEYD", "keyboard buffer (up to 10 characters, count in $C6)")
	two(0x0281, "MEMSTR", "pointer: bottom of memory for the operating system")
	two(0x0283, "MEMSIZ", "pointer: top of memory for the operating system")
	one(0x0286, "COLOR", "current text colour")
	one(0x0287, "GDCOL", "colour under the cursor")
	one(0x0288, "HIBASE", "screen memory page (high byte of the screen address)")
	one(0x0289, "XMAX", "size of the keyboard buffer")
	one(0x028A, "RPTFLG", "key repeat: 128 = all keys")
	one(0x028D, "SHFLAG", "SHIFT (1), Commodore (2) and CTRL (4) keys")
	one(0x0291, "MODE", "case switching with SHIFT+Commodore: 0 enabled, 128 locked")
	two(0x0300, "IERROR", "vector: BASIC error message")
	two(0x0302, "IMAIN", "vector: BASIC warm start")
	two(0x0304, "ICRNCH", "vector: tokenize a BASIC line")
	two(0x0306, "IQPLOP", "vector: list a BASIC token")
	two(0x0308, "IGONE", "vector: execute the next BASIC statement")
	two(0x030A, "IEVAL", "vector: evaluate an arithmetic element")
	one(0x030C, "SAREG", "A register for SYS")
	one(0x030D, "SXREG", "X register for SYS")
	one(0x030E, "SYREG", "Y register for SYS")
	one(0x030F, "SPREG", "status register for SYS")
	two(0x0314, "CINV", "vector: IRQ handler (default $EABF)")
	two(0x0316, "CBINV", "vector: BRK handler (default $FED2)")
	two(0x0318, "NMINV", "vector: NMI handler (default $FEAD)")
	two(0x031A, "IOPEN", "vector: KERNAL OPEN")
	two(0x031C, "ICLOSE", "vector: KERNAL CLOSE")
	two(0x031E, "ICHKIN", "vector: KERNAL CHKIN")
	two(0x0320, "ICKOUT", "vector: KERNAL CHKOUT")
	two(0x0322, "ICLRCH", "vector: KERNAL CLRCHN")
	two(0x0324, "IBASIN", "vector: KERNAL CHRIN")
	two(0x0326, "IBSOUT", "vector: KERNAL CHROUT")
	two(0x0328, "ISTOP", "vector: KERNAL STOP")
	two(0x032A, "IGETIN", "vector: KERNAL GETIN")
	two(0x032C, "ICLALL", "vector: KERNAL CLALL")
	two(0x032E, "USRCMD", "vector: user (default BRK)")
	two(0x0330, "ILOAD", "vector: KERNAL LOAD")
	two(0x0332, "ISAVE", "vector: KERNAL SAVE")
	span(0x033C, 0x03FB, "TBUFFR", "cassette buffer (free for small routines when the tape is not used)")

	for _, k := range []struct {
		addr uint16
		name string
		desc string
	}{
		{0xFF8A, "RESTOR", "restore the default I/O vectors"},
		{0xFF8D, "VECTOR", "read or set the I/O vectors"},
		{0xFF90, "SETMSG", "control KERNAL messages"},
		{0xFF93, "SECOND", "send a secondary address after LISTEN"},
		{0xFF96, "TKSA", "send a secondary address after TALK"},
		{0xFF99, "MEMTOP", "read or set the top of RAM"},
		{0xFF9C, "MEMBOT", "read or set the bottom of RAM"},
		{0xFF9F, "SCNKEY", "scan the keyboard"},
		{0xFFA2, "SETTMO", "set the IEEE timeout"},
		{0xFFA5, "ACPTR", "read a byte from the serial bus"},
		{0xFFA8, "CIOUT", "write a byte to the serial bus"},
		{0xFFAB, "UNTLK", "send UNTALK"},
		{0xFFAE, "UNLSN", "send UNLISTEN"},
		{0xFFB1, "LISTEN", "send LISTEN"},
		{0xFFB4, "TALK", "send TALK"},
		{0xFFB7, "READST", "read the I/O status word"},
		{0xFFBA, "SETLFS", "set logical file, device and secondary address"},
		{0xFFBD, "SETNAM", "set the file name"},
		{0xFFC0, "OPEN", "open a logical file"},
		{0xFFC3, "CLOSE", "close a logical file"},
		{0xFFC6, "CHKIN", "open a channel for input"},
		{0xFFC9, "CHKOUT", "open a channel for output"},
		{0xFFCC, "CLRCHN", "restore the default channels"},
		{0xFFCF, "CHRIN", "read a character from the input channel"},
		{0xFFD2, "CHROUT", "write a character to the output channel"},
		{0xFFD5, "LOAD", "load RAM from a device"},
		{0xFFD8, "SAVE", "save RAM to a device"},
		{0xFFDB, "SETTIM", "set the jiffy clock"},
		{0xFFDE, "RDTIM", "read the jiffy clock"},
		{0xFFE1, "STOP", "check the STOP key"},
		{0xFFE4, "GETIN", "get a character"},
		{0xFFE7, "CLALL", "close all files"},
		{0xFFEA, "UDTIM", "increment the jiffy clock"},
		{0xFFED, "SCREEN", "return the screen size (columns, rows)"},
		{0xFFF0, "PLOT", "read or set the cursor position"},
		{0xFFF3, "IOBASE", "return the address of the I/O block"},
	} {
		span(k.addr, k.addr+2, k.name, "KERNAL: "+k.desc)
	}
	two(0xFFFA, "NMI", "hardware vector: NMI")
	two(0xFFFC, "RESET", "hardware vector: RESET")
	two(0xFFFE, "IRQ", "hardware vector: IRQ and BRK")
}

func hexN(v int) string {
	const digits = "0123456789ABCDEF"
	if v == 0 {
		return "0"
	}
	var b [5]byte
	i := len(b)
	for ; v > 0 && i > 0; v >>= 4 {
		i--
		b[i] = digits[v&15]
	}
	return string(b[i:])
}

// within returns desc with the offset of addr from lo, when it is not lo.
func within(addr, lo uint16, desc string) string {
	if addr == lo {
		return desc
	}
	return desc + " (+$" + hexN(int(addr-lo)) + ")"
}

// Describe returns the name and a description of address addr of a VIC-20
// with layout l. Both are empty when nothing is known about it.
func (l Layout) Describe(addr uint16) (name, desc string) {
	if e, ok := exact[addr]; ok {
		return e.name, e.desc
	}
	if c, r := Find(addr); c != nil && r != nil {
		return r.Name, c.Name + ": " + r.Desc
	}
	a := uint32(addr)
	screen, color := uint32(l.Screen), uint32(l.Color)
	switch {
	case a < 0x0100:
		return "zero page", within(addr, 0, "zero page (BASIC and KERNAL work area; $FB-$FE are free)")
	case a < 0x0200:
		return "stack", within(addr, 0x0100, "the 6502 stack ($0100-$01FF)")
	case a < 0x0400:
		return "system", within(addr, 0x0200, "BASIC and KERNAL work area")
	case a >= screen && a < screen+ScreenSize:
		return "screen", within(addr, l.Screen, "screen memory (22 columns: row = offset / 22)")
	case a >= screen+ScreenSize && a < screen+0x200:
		return "screen", "unused tail of the screen memory"
	case a == uint32(l.BasicStart)-1:
		return "BASIC start", "the byte before the BASIC program: must be 0"
	case a >= uint32(l.BasicStart) && a < uint32(l.BasicEnd):
		return "BASIC RAM", within(addr, l.BasicStart, "BASIC program and variables / free RAM")
	case a >= 0x8000 && a < 0x9000:
		return "character ROM", within(addr, 0x8000, "character ROM: upper case and graphics at $8000, reversed at $8400, lower case at $8800, reversed at $8C00")
	case a >= 0x9000 && a < 0x9400:
		return "I/O 0", "I/O block 0: the VIC at $9000, VIA 1 at $9110, VIA 2 at $9120"
	case a >= color && a < color+ScreenSize:
		return "colour RAM", within(uint16(a), l.Color, "colour RAM, low nybbles: the colour of the character at the same screen position")
	case a >= 0x9400 && a < 0x9800:
		return "colour RAM", "colour RAM not used by the current screen"
	case a >= 0x9800 && a < 0x9C00:
		return "I/O 2", within(addr, 0x9800, "I/O block 2 (expansion port)")
	case a >= 0x9C00 && a < 0xA000:
		return "I/O 3", within(addr, 0x9C00, "I/O block 3 (expansion port)")
	case a >= 0xA000 && a < 0xC000:
		if l.HasRAM(a) {
			return "RAM block 5", within(addr, 0xA000, "expansion RAM block 5 ($A000-$BFFF; BASIC does not use it)")
		}
		return "cartridge", within(addr, 0xA000, "block 5: cartridge ROM; no memory without a cartridge")
	case a >= 0xC000 && a < 0xE000:
		return "BASIC ROM", within(addr, 0xC000, "BASIC ROM ($C000-$DFFF)")
	case a >= 0xE000:
		return "KERNAL ROM", within(addr, 0xE000, "KERNAL ROM ($E000-$FFFF)")
	case l.HasRAM(a):
		return "RAM", "RAM"
	}
	return "no memory", "no RAM here with this expansion: what is written is lost"
}
