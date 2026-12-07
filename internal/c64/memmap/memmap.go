// Package memmap describes what lives at the C64's well-known addresses, for
// the hover on $D020, 53280 or $FFD2 and for the debugger's memory view: the
// zero page used by BASIC and the KERNAL, the BASIC pointers, the KERNAL and
// BASIC vectors, the VIC-II, SID and CIA registers (through package io, so
// the names agree with the register panel), the KERNAL jump table and the
// hardware vectors.
//
// The table of well-known addresses is derived from c64_asm/c64map.py of the
// C64 Studio plugin, used under the MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors, extended with the zero page and vector
// tables. See THIRD_PARTY_NOTICES.md at the repository root. The names are
// those of the Commodore 64 Programmer's Reference Guide and "Mapping the
// Commodore 64".
package memmap

import (
	"sort"
	"strconv"

	c64io "pagezero/internal/c64/io"
)

type entry struct{ name, desc string }

type area struct {
	lo, hi     uint16
	name, desc string
	offset     bool // append the offset from lo
}

var (
	exact = map[uint16]entry{}
	areas []area // sorted, non-overlapping
)

func init() {
	for _, a := range areaList {
		if a.lo > a.hi {
			panic("memmap: bad area")
		}
		areas = append(areas, a)
	}
	sort.Slice(areas, func(i, j int) bool { return areas[i].lo < areas[j].lo })
	for i := 1; i < len(areas); i++ {
		if areas[i].lo <= areas[i-1].hi {
			panic("memmap: overlapping areas")
		}
	}
}

func one(addr uint16, name, desc string) { exact[addr] = entry{name, desc} }

// two registers a little-endian pointer at addr, addr+1.
func two(addr uint16, name, desc string) {
	exact[addr] = entry{name, desc + ", low byte"}
	exact[addr+1] = entry{name, desc + ", high byte"}
}

func hex4(v int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{'$', digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

// Describe returns the name and a description of the C64 address addr. Both
// are empty when nothing is known about it. Mirrors of the I/O registers
// are folded and say which register they repeat.
func Describe(addr uint16) (name, desc string) {
	if e, ok := exact[addr]; ok {
		return e.name, e.desc
	}
	if addr >= 0xD000 && addr < 0xD800 || addr >= 0xDC00 && addr < 0xDE00 {
		if c, r := c64io.Find(addr); c != nil {
			if r == nil {
				return c.Name, c.Name + " registers (unused slot, repeated every " + strconv.Itoa(int(c.Period)) + " bytes)"
			}
			d := c.Name + ": " + r.Desc
			if addr != r.Addr {
				d += " (mirror of " + hex4(int(r.Addr)) + ")"
			}
			return r.Name, d
		}
	}
	i := sort.Search(len(areas), func(i int) bool { return areas[i].hi >= addr })
	if i < len(areas) && areas[i].lo <= addr {
		a := areas[i]
		d := a.desc
		if a.offset && addr != a.lo {
			d += " (+$" + hexN(int(addr-a.lo)) + ")"
		}
		return a.name, d
	}
	return "", ""
}

func hexN(v int) string {
	const digits = "0123456789ABCDEF"
	if v == 0 {
		return "0"
	}
	var b []byte
	for ; v > 0; v >>= 4 {
		b = append([]byte{digits[v&15]}, b...)
	}
	return string(b)
}

// ColorNames are the 16 C64 colours in register order.
var ColorNames = c64io.ColorNames

// ColorRegisters reports whether addr is a colour register of the VIC-II
// ($D020-$D02E), whose value is a colour number.
func ColorRegisters(addr uint16) bool { return addr >= 0xD020 && addr <= 0xD02E }

var areaList = []area{
	{0x0000, 0x00FF, "zero page", "zero page (BASIC and KERNAL work area; $FB-$FE are free)", true},
	{0x0100, 0x01FF, "stack", "the 6510 stack ($0100-$01FF; the bottom bytes also serve BASIC's number conversion and the tape error log)", true},
	{0x0200, 0x0258, "BUF", "BASIC input buffer (the screen line being typed, 89 bytes)", true},
	{0x0259, 0x0262, "LAT", "KERNAL table of active logical file numbers", true},
	{0x0263, 0x026C, "FAT", "KERNAL table of device numbers of the active files", true},
	{0x026D, 0x0276, "SAT", "KERNAL table of secondary addresses of the active files", true},
	{0x0277, 0x0280, "KEYD", "keyboard buffer (up to 10 characters, count in $C6)", true},
	{0x033C, 0x03FB, "TBUFFR", "cassette buffer (192 bytes; programs often use it for small routines)", true},
	{0x0293, 0x02FF, "KERNAL work area", "RS-232 and KERNAL work area (free when RS-232 is not used)", true},
	{0x0300, 0x0333, "RAM vectors", "BASIC and KERNAL vectors in RAM", true},
	{0x0334, 0x033B, "unused", "unused", true},
	{0x03FC, 0x03FF, "free", "free RAM", true},
	{0x0400, 0x07E7, "screen", "default screen memory (row = (addr - $0400) / 40)", true},
	{0x07E8, 0x07F7, "screen", "unused tail of the default screen memory", true},
	{0x07F8, 0x07FF, "sprite pointers", "sprite data pointers of the default screen (value * 64 = data address)", true},
	{0x0800, 0x0800, "BASIC start", "the byte before the BASIC program: must be 0", false},
	{0x0801, 0x9FFF, "BASIC RAM", "BASIC program and variables / free RAM", true},
	{0xA000, 0xBFFF, "BASIC ROM", "BASIC ROM ($A000-$BFFF) / RAM under it", true},
	{0xC000, 0xCFFF, "free RAM", "free RAM ($C000-$CFFF)", true},
	{0xD800, 0xDBE7, "color RAM", "color RAM, low nybbles (colour of the character at the same screen position)", true},
	{0xDBE8, 0xDBFF, "color RAM", "unused tail of colour RAM", true},
	{0xDE00, 0xDEFF, "I/O 1", "I/O area 1 (cartridges, REU)", true},
	{0xDF00, 0xDFFF, "I/O 2", "I/O area 2 (cartridges)", true},
	{0xE000, 0xFFFF, "KERNAL ROM", "KERNAL ROM ($E000-$FFFF) / RAM under it", true},
}

func init() {
	// --- zero page ---
	one(0x0000, "D6510", "6510 data direction register (1 = output)")
	one(0x0001, "R6510", "6510 port: memory configuration (LORAM, HIRAM, CHAREN) and cassette")
	two(0x0003, "ADRAY1", "vector: float to integer conversion (USR helper)")
	two(0x0005, "ADRAY2", "vector: integer to float conversion")
	one(0x0007, "CHARAC", "BASIC: search character for scanning text")
	one(0x0008, "ENDCHR", "BASIC: end character of a scan (quote or colon)")
	one(0x0009, "TRMPOS", "BASIC: cursor column for TAB and SPC")
	one(0x000A, "VERCK", "flag: LOAD (0) or VERIFY (1)")
	one(0x000B, "COUNT", "BASIC: index into the input buffer / number of subscripts")
	one(0x000C, "DIMFLG", "BASIC: flags for DIM and array lookup")
	one(0x000D, "VALTYP", "BASIC: type of the last value ($00 numeric, $FF string)")
	one(0x000E, "INTFLG", "BASIC: numeric type ($80 integer, $00 floating point)")
	one(0x000F, "GARBFL", "BASIC: flag for LIST quote mode / garbage collection")
	one(0x0010, "SUBFLG", "BASIC: subscript flag / FN and user function flag")
	one(0x0011, "INPFLG", "BASIC: flag for INPUT ($00), GET ($40) or READ ($98)")
	one(0x0012, "TANSGN", "BASIC: sign of the tangent result / comparison flag")
	one(0x0013, "CHANNL", "current I/O channel (prompt flag for INPUT)")
	two(0x0014, "LINNUM", "integer value: line number, or the address for POKE, WAIT and SYS")
	one(0x0016, "TEMPPT", "BASIC: pointer to the next free temporary string descriptor")
	two(0x0017, "LASTPT", "BASIC: pointer to the last temporary string descriptor")
	for a := uint16(0x0019); a <= 0x0021; a++ {
		one(a, "TEMPST", "BASIC: stack of temporary string descriptors (3 x 3 bytes)")
	}
	for a := uint16(0x0022); a <= 0x0025; a++ {
		one(a, "INDEX", "BASIC: scratch pointers for string and array work")
	}
	for a := uint16(0x0026); a <= 0x002A; a++ {
		one(a, "RESHO", "BASIC: floating point multiply and divide result")
	}
	two(0x002B, "TXTTAB", "pointer: start of the BASIC program text (normally $0801)")
	two(0x002D, "VARTAB", "pointer: start of the BASIC simple variables (end of the program)")
	two(0x002F, "ARYTAB", "pointer: start of the BASIC arrays (end of the simple variables)")
	two(0x0031, "STREND", "pointer: end of the BASIC arrays (start of free memory)")
	two(0x0033, "FRETOP", "pointer: bottom of string storage (strings grow down from here)")
	two(0x0035, "FRESPC", "pointer: utility string pointer")
	two(0x0037, "MEMSIZ", "pointer: top of BASIC memory (end of string storage)")
	two(0x0039, "CURLIN", "BASIC: current line number; high byte $FF means direct mode")
	two(0x003B, "OLDLIN", "BASIC: previous line number (for CONT)")
	two(0x003D, "OLDTXT", "BASIC: pointer to the statement to continue with (CONT)")
	two(0x003F, "DATLIN", "BASIC: line number of the current DATA statement")
	two(0x0041, "DATPTR", "BASIC: pointer to the current DATA item")
	two(0x0043, "INPPTR", "BASIC: pointer to the source of INPUT or READ")
	two(0x0045, "VARNAM", "BASIC: name of the current variable (2 bytes)")
	two(0x0047, "VARPNT", "BASIC: pointer to the current variable's value")
	two(0x0049, "FORPNT", "BASIC: pointer to the FOR variable / temporary")
	two(0x004B, "OPPTR", "BASIC: operator precedence pointer / temporary")
	one(0x004D, "OPMASK", "BASIC: comparison operator mask")
	two(0x004E, "DEFPNT", "BASIC: pointer to a FN definition")
	two(0x0050, "DSCPNT", "BASIC: pointer to a string descriptor")
	one(0x0052, "FOUR6", "BASIC: constant for garbage collection")
	one(0x0053, "JMPER", "BASIC: opcode of JMP used for function dispatch")
	for a := uint16(0x0054); a <= 0x0056; a++ {
		one(a, "JMPER", "BASIC: address of the function routine called through JMPER")
	}
	for a := uint16(0x0057); a <= 0x0060; a++ {
		one(a, "NUMWRK", "BASIC: numeric work area")
	}
	one(0x0061, "FAC1", "floating point accumulator 1: exponent")
	for a := uint16(0x0062); a <= 0x0065; a++ {
		one(a, "FAC1", "floating point accumulator 1: mantissa")
	}
	one(0x0066, "FAC1", "floating point accumulator 1: sign")
	one(0x0067, "SGNFLG", "BASIC: series evaluation counter")
	one(0x0068, "BITS", "BASIC: bit overflow of the accumulator")
	one(0x0069, "FAC2", "floating point accumulator 2 (ARG): exponent")
	for a := uint16(0x006A); a <= 0x006D; a++ {
		one(a, "FAC2", "floating point accumulator 2 (ARG): mantissa")
	}
	one(0x006E, "FAC2", "floating point accumulator 2 (ARG): sign")
	one(0x006F, "ARISGN", "BASIC: sign comparison of FAC1 and FAC2")
	one(0x0070, "FACOV", "BASIC: low order rounding byte of FAC1")
	two(0x0071, "FBUFPT", "BASIC: pointer to the number-to-string buffer")
	for a := uint16(0x0073); a <= 0x0079; a++ {
		one(a, "CHRGET", "BASIC: CHRGET routine (get the next program character), copied to RAM")
	}
	two(0x007A, "TXTPTR", "BASIC: pointer to the program text being read (inside CHRGET)")
	for a := uint16(0x007C); a <= 0x008A; a++ {
		one(a, "CHRGET", "BASIC: CHRGET routine (get the next program character), copied to RAM")
	}
	for a := uint16(0x008B); a <= 0x008F; a++ {
		one(a, "RNDX", "BASIC: random number seed")
	}
	one(0x0090, "STATUS", "KERNAL: I/O status byte (ST)")
	one(0x0091, "STKEY", "KERNAL: STOP key flag")
	one(0x0092, "SVXT", "KERNAL: tape timing constant")
	one(0x0093, "VERCK", "KERNAL: LOAD (0) or VERIFY (1)")
	one(0x0094, "C3PO", "KERNAL: serial bus output buffered flag")
	one(0x0095, "BSOUR", "KERNAL: buffered character for the serial bus")
	one(0x0096, "SYNO", "KERNAL: tape EOT flag / serial bit count")
	one(0x0097, "XSAV", "KERNAL: temporary save for RS-232 / tape")
	one(0x0098, "LDTND", "KERNAL: number of open files")
	one(0x0099, "DFLTN", "KERNAL: current input device (0 = keyboard)")
	one(0x009A, "DFLTO", "KERNAL: current output device (3 = screen)")
	one(0x009B, "PRTY", "KERNAL: tape parity")
	one(0x009C, "DPSW", "KERNAL: tape byte received flag")
	one(0x009D, "MSGFLG", "KERNAL: message flag (bit 7: control messages, bit 6: error messages)")
	one(0x009E, "PTR1", "KERNAL: tape pass 1 error log index")
	one(0x009F, "PTR2", "KERNAL: tape pass 2 error log index")
	one(0x00A0, "TIME", "jiffy clock (1/60 s), high byte")
	one(0x00A1, "TIME", "jiffy clock (1/60 s), middle byte")
	one(0x00A2, "TIME", "jiffy clock (1/60 s), low byte")
	one(0x00A3, "BITTS", "KERNAL: serial / tape bit counter")
	one(0x00A4, "CNTDN", "KERNAL: serial / tape bit count down")
	one(0x00A5, "BUFPNT", "KERNAL: tape buffer pointer / serial byte")
	one(0x00A6, "INBIT", "KERNAL: RS-232 input bits / tape buffer index")
	one(0x00A7, "BITCI", "KERNAL: RS-232 input bit count")
	one(0x00A8, "RINONE", "KERNAL: RS-232 start bit check flag")
	one(0x00A9, "RIDATA", "KERNAL: RS-232 input byte buffer")
	one(0x00AA, "RIPRTY", "KERNAL: RS-232 input parity")
	two(0x00AC, "SAL", "KERNAL: start address pointer for LOAD, SAVE and tape")
	two(0x00AE, "EAL", "KERNAL: end address pointer for LOAD, SAVE and tape")
	one(0x00B7, "FNLEN", "KERNAL: length of the current file name")
	one(0x00B8, "LA", "KERNAL: current logical file number")
	one(0x00B9, "SA", "KERNAL: current secondary address")
	one(0x00BA, "FA", "KERNAL: current device number (8 = first disk drive)")
	two(0x00BB, "FNADR", "KERNAL: pointer to the current file name")
	two(0x00C1, "STAL", "KERNAL: start address of a LOAD, SAVE or tape header")
	two(0x00C3, "MEMUSS", "KERNAL: load address from the file / tape")
	one(0x00C5, "LSTX", "KERNAL: matrix code of the last key pressed ($40 = none)")
	one(0x00C6, "NDX", "KERNAL: number of characters in the keyboard buffer")
	one(0x00C7, "RVS", "KERNAL: reverse video flag")
	one(0x00C8, "INDX", "KERNAL: end of line column for INPUT")
	two(0x00C9, "LXSP", "KERNAL: cursor position at the start of INPUT (row, column)")
	one(0x00CB, "SFDX", "KERNAL: matrix code of the key now pressed ($40 = none)")
	one(0x00CC, "BLNSW", "KERNAL: cursor blink enable (0 = blink)")
	one(0x00CD, "BLNCT", "KERNAL: cursor blink countdown")
	one(0x00CE, "GDBLN", "KERNAL: character under the cursor")
	one(0x00CF, "BLNON", "KERNAL: cursor blink phase")
	one(0x00D0, "CRSW", "KERNAL: INPUT or GET flag (0 = keyboard)")
	two(0x00D1, "PNT", "KERNAL: pointer to the screen line the cursor is on")
	one(0x00D3, "PNTR", "KERNAL: cursor column on the logical line")
	one(0x00D4, "QTSW", "KERNAL: quote mode flag")
	one(0x00D5, "LNMX", "KERNAL: maximum length of the logical line (39 or 79)")
	one(0x00D6, "TBLX", "KERNAL: cursor row")
	one(0x00D7, "DATA", "KERNAL: last character printed (screen code)")
	one(0x00D8, "INSRT", "KERNAL: number of inserts pending")
	for a := uint16(0x00D9); a <= 0x00F2; a++ {
		one(a, "LDTB1", "KERNAL: screen line link table (high bytes of the line addresses)")
	}
	two(0x00F3, "USER", "KERNAL: pointer to the colour RAM line of the cursor")
	two(0x00F5, "KEYTAB", "KERNAL: pointer to the keyboard decode table")
	two(0x00F7, "RIBUF", "KERNAL: RS-232 input buffer pointer")
	two(0x00F9, "ROBUF", "KERNAL: RS-232 output buffer pointer")
	for a := uint16(0x00FB); a <= 0x00FE; a++ {
		one(a, "free", "free zero page ($FB-$FE are not used by BASIC or the KERNAL)")
	}
	one(0x00FF, "BASZPT", "BASIC: temporary for floating point to string conversion")

	// --- BASIC and KERNAL vectors in RAM ---
	two(0x0281, "MEMSTR", "KERNAL: start of memory for the operating system (bottom of memory)")
	two(0x0283, "MEMSIZ", "KERNAL: top of memory for the operating system")
	one(0x0285, "TIMOUT", "KERNAL: serial bus timeout flag")
	one(0x0286, "COLOR", "KERNAL: current text colour (0-15)")
	one(0x0287, "GDCOL", "KERNAL: colour under the cursor")
	one(0x0288, "HIBASE", "KERNAL: high byte of the screen memory address (normally $04)")
	one(0x0289, "XMAX", "KERNAL: maximum length of the keyboard buffer")
	one(0x028A, "RPTFLG", "KERNAL: key repeat flag ($00 cursor keys, $40 none, $80 all)")
	one(0x028B, "KOUNT", "KERNAL: key repeat speed counter")
	one(0x028C, "DELAY", "KERNAL: key repeat delay counter")
	one(0x028D, "SHFLAG", "KERNAL: shift key flags (1 SHIFT, 2 C=, 4 CTRL)")
	one(0x028E, "LSTSHF", "KERNAL: previous shift key flags")
	two(0x028F, "KEYLOG", "KERNAL: vector to the keyboard decode routine")
	one(0x0291, "MODE", "KERNAL: SHIFT + C= character set switching ($80 = disabled)")
	one(0x0292, "AUTODN", "KERNAL: auto scroll down flag")
	two(0x0300, "IERROR", "BASIC vector: print an error message")
	two(0x0302, "IMAIN", "BASIC vector: main loop (warm start)")
	two(0x0304, "ICRNCH", "BASIC vector: tokenise a line")
	two(0x0306, "IQPLOP", "BASIC vector: LIST a token")
	two(0x0308, "IGONE", "BASIC vector: execute the next statement")
	two(0x030A, "IEVAL", "BASIC vector: evaluate a token in an expression")
	one(0x030C, "SAREG", "register A saved by SYS")
	one(0x030D, "SXREG", "register X saved by SYS")
	one(0x030E, "SYREG", "register Y saved by SYS")
	one(0x030F, "SPREG", "status register saved by SYS")
	one(0x0310, "USRPOK", "opcode of the JMP used by USR ($4C)")
	two(0x0311, "USRADD", "USR function address")
	two(0x0314, "CINV", "IRQ vector (KERNAL default $EA31)")
	two(0x0316, "CBINV", "BRK vector (KERNAL default $FE66)")
	two(0x0318, "NMINV", "NMI vector (KERNAL default $FE47)")
	two(0x031A, "IOPEN", "KERNAL vector: OPEN")
	two(0x031C, "ICLOSE", "KERNAL vector: CLOSE")
	two(0x031E, "ICHKIN", "KERNAL vector: CHKIN")
	two(0x0320, "ICKOUT", "KERNAL vector: CHKOUT")
	two(0x0322, "ICLRCH", "KERNAL vector: CLRCHN")
	two(0x0324, "IBASIN", "KERNAL vector: CHRIN")
	two(0x0326, "IBSOUT", "KERNAL vector: CHROUT")
	two(0x0328, "ISTOP", "KERNAL vector: STOP")
	two(0x032A, "IGETIN", "KERNAL vector: GETIN")
	two(0x032C, "ICLALL", "KERNAL vector: CLALL")
	two(0x032E, "USRCMD", "KERNAL vector: user command (default $FE66)")
	two(0x0330, "ILOAD", "KERNAL vector: LOAD")
	two(0x0332, "ISAVE", "KERNAL vector: SAVE")

	// --- hardware vectors and the KERNAL jump table ---
	two(0xFFFA, "NMI", "hardware NMI vector")
	two(0xFFFC, "RESET", "hardware RESET vector")
	two(0xFFFE, "IRQ", "hardware IRQ / BRK vector")
	for _, k := range []struct {
		addr       uint16
		name, desc string
	}{
		{0xFF81, "CINT", "initialize the screen editor and VIC-II"},
		{0xFF84, "IOINIT", "initialize I/O devices"},
		{0xFF87, "RAMTAS", "test RAM, set up the screen"},
		{0xFF8A, "RESTOR", "restore the default I/O vectors"},
		{0xFF8D, "VECTOR", "read or set the RAM vectors (C set: read to X/Y address)"},
		{0xFF90, "SETMSG", "control KERNAL messages (A)"},
		{0xFF93, "SECOND", "send a secondary address after LISTEN"},
		{0xFF96, "TKSA", "send a secondary address after TALK"},
		{0xFF99, "MEMTOP", "read (C set) or set (C clear) the top of memory"},
		{0xFF9C, "MEMBOT", "read (C set) or set (C clear) the bottom of memory"},
		{0xFF9F, "SCNKEY", "scan the keyboard"},
		{0xFFA2, "SETTMO", "set the serial bus timeout flag"},
		{0xFFA5, "ACPTR", "read a byte from the serial bus into A"},
		{0xFFA8, "CIOUT", "send the byte in A on the serial bus"},
		{0xFFAB, "UNTLK", "send UNTALK"},
		{0xFFAE, "UNLSN", "send UNLISTEN"},
		{0xFFB1, "LISTEN", "command a serial device to listen (A = device)"},
		{0xFFB4, "TALK", "command a serial device to talk (A = device)"},
		{0xFFB7, "READST", "read the I/O status into A"},
		{0xFFBA, "SETLFS", "logical file (A), device (X), secondary address (Y)"},
		{0xFFBD, "SETNAM", "file name: length in A, address in X (low) / Y (high)"},
		{0xFFC0, "OPEN", "open a logical file"},
		{0xFFC3, "CLOSE", "close logical file A"},
		{0xFFC6, "CHKIN", "input from logical file X"},
		{0xFFC9, "CHKOUT", "output to logical file X"},
		{0xFFCC, "CLRCHN", "back to keyboard / screen"},
		{0xFFCF, "CHRIN", "read a character into A"},
		{0xFFD2, "CHROUT", "print the character (PETSCII) in A"},
		{0xFFD5, "LOAD", "load a file (A = 0 load, 1 verify; X / Y address)"},
		{0xFFD8, "SAVE", "save memory to a file"},
		{0xFFDB, "SETTIM", "set the jiffy clock"},
		{0xFFDE, "RDTIM", "read the jiffy clock"},
		{0xFFE1, "STOP", "check the STOP key (Z set when pressed)"},
		{0xFFE4, "GETIN", "get a character from the keyboard buffer into A (0: none)"},
		{0xFFE7, "CLALL", "close all files"},
		{0xFFEA, "UDTIM", "update the jiffy clock"},
		{0xFFED, "SCREEN", "return the screen size: X = columns, Y = rows"},
		{0xFFF0, "PLOT", "read (C set) / set (C clear) the cursor: row X, column Y"},
		{0xFFF3, "IOBASE", "the I/O base address in X / Y"},
	} {
		for i := uint16(0); i < 3; i++ {
			d := "KERNAL " + k.name + ": " + k.desc
			if i > 0 {
				d = "KERNAL jump table: " + k.name + " (operand of the JMP)"
			}
			one(k.addr+i, k.name, d)
		}
	}
}
