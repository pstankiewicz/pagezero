package mega65

// The names of the MEGA65's well-known addresses in the CPU's 64 KB view of
// MEGA65 mode (BASIC 65), for the hover of a number and the debugger's
// memory view. The 45GS02 sees 28-bit addresses through MAP and the [zp],Z
// mode; this view is bank 0 with the I/O area and the KERNAL mapped as BASIC
// 65 has them while a program runs.

// Addresses of the memory map.
const (
	BasicStart = 0x2001 // the first BASIC 65 line (bank 0)
	BasicEnd   = 0xF700 // the first address above BASIC 65's program text in bank 0
	IOStart    = 0xD000
	ColourRAM  = 0xD800 // the first 1 or 2 KB of the 32 KB colour RAM
	KernalROM  = 0xE000
	ScreenRAM  = 0x0800 // the 80 x 25 text screen of MEGA65 mode
)

type entry struct{ name, desc string }

var exact = map[uint16]entry{}

func init() {
	for _, c := range Chips() {
		for i := range c.Regs {
			r := &c.Regs[i]
			exact[r.Addr] = entry{r.Name, c.Name + ": " + r.Desc}
		}
	}
}

// Describe names an address of the MEGA65's memory map for the hover of a
// number: a register, or the area it is in.
func Describe(addr uint16) (name, desc string) {
	if e, ok := exact[addr]; ok {
		return e.name, e.desc
	}
	switch {
	case addr < 0x0002:
		return "", "Zero page: the 6510 port (C64 mode only)"
	case addr < 0x0100:
		return "", "Base page (zero page; the B register can move it)"
	case addr < 0x0200:
		return "", "CPU stack"
	case addr < ScreenRAM:
		return "", "KERNAL and BASIC 65 variables, buffers and vectors"
	case addr < 0x1000:
		return "", "Text screen of MEGA65 mode (80 x 25)"
	case addr < BasicStart-1:
		return "", "System and BASIC 65 work area"
	case addr < BasicEnd:
		return "", "BASIC 65 program text (variables are in bank 1)"
	case addr < IOStart:
		return "", "RAM under the system area of bank 0"
	case addr < 0xD100:
		return "", "VIC-IV registers"
	case addr < 0xD400:
		return "", "Palette registers (red, green, blue)"
	case addr < 0xD480:
		return "", "The four SIDs"
	case addr < 0xD600:
		return "", "I/O"
	case addr < 0xD700:
		return "", "UART, keyboard, hypervisor traps and other MEGA65 I/O"
	case addr < 0xD800:
		return "", "DMAgic, math unit and other MEGA65 I/O"
	case addr < 0xDC00:
		return "", "Colour RAM (first KB of 32)"
	case addr < 0xDE00:
		return "", "CIAs (or colour RAM with CRAM2K in $D030)"
	case addr < KernalROM:
		return "", "Expansion I/O"
	}
	return "", "KERNAL ROM (MEGA65 mode)"
}
