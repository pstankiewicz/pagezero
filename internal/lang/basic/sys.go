package basic

// SysAddress returns the target of the SYS in the first BASIC line of a
// program that loads at $0801, which is how ACME, 64tass and cc65 start a
// machine code program (10 SYS 2061). The debugger holds its watchpoints back
// until the CPU gets there. It reports false for any other program.
//
// Only the first 64 bytes are looked at, and at most five digits are read, so
// a hostile file costs nothing.
func SysAddress(prg []byte) (uint16, bool) { return SysAddressAt(prg, V2.LoadAddress()) }

// SysAddressAt is SysAddress for a machine whose BASIC programs load at
// load (the VIC-20: $1001, $0401 or $1201 by its RAM expansion).
func SysAddressAt(prg []byte, load uint16) (uint16, bool) {
	if len(prg) < 9 || uint16(prg[0])|uint16(prg[1])<<8 != load {
		return 0, false
	}
	line := prg[6:]
	if len(line) > 58 {
		line = line[:58]
	}
	at := -1
	for i, b := range line {
		if b == 0x9E { // the SYS token
			at = i
			break
		}
	}
	if at < 0 {
		return 0, false
	}
	i := at + 1
	for i < len(line) && (line[i] == ' ' || line[i] == '(') {
		i++
	}
	n, digits := 0, 0
	for i < len(line) && digits < 5 && line[i] >= '0' && line[i] <= '9' {
		n = n*10 + int(line[i]-'0')
		i++
		digits++
	}
	if digits == 0 || n > 0xFFFF {
		return 0, false
	}
	return uint16(n), true
}
