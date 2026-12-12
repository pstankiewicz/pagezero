package x16

// The names of the Commander X16's well-known addresses, for the hover of a
// number and the debugger's memory view. They follow chapter 8 (Memory Map)
// and chapter 5 (KERNAL) of the X16 Programmer's Reference Guide.

// Addresses of the memory map.
const (
	RAMBank    = 0x0000 // the RAM bank shown at $A000-$BFFF
	ROMBank    = 0x0001 // the ROM bank shown at $C000-$FFFF
	BasicStart = 0x0801 // the first BASIC line
	BasicEnd   = 0x9F00 // the first address above BASIC's memory: the I/O area
	IOStart    = 0x9F00
	BankedRAM  = 0xA000 // the 8 KB window into the banked RAM
	BankedROM  = 0xC000 // the 16 KB window into the ROM banks
	// The text screen is in VRAM (layer 1 map at $1B000), not in the CPU's
	// memory: no screen address.
)

type entry struct{ name, desc string }

var exact = map[uint16]entry{}

func one(addr uint16, name, desc string) { exact[addr] = entry{name, desc} }

func init() {
	one(0x0000, "RAM_BANK", "RAM bank of $A000-$BFFF (0-255; the KERNAL selects 1 for the user)")
	one(0x0001, "ROM_BANK", "ROM bank of $C000-$FFFF (0 KERNAL, 4 BASIC, 32-255 cartridge)")
	for i := 0; i < 16; i++ {
		n := itoa(i)
		one(uint16(0x02+2*i), "r"+n+"L", "KERNAL API register r"+n+", low byte")
		one(uint16(0x03+2*i), "r"+n+"H", "KERNAL API register r"+n+", high byte")
	}
	for _, c := range Chips() {
		for i := range c.Regs {
			r := &c.Regs[i]
			one(r.Addr, r.Name, c.Name+": "+r.Desc)
		}
	}
	for _, k := range KernalCalls {
		one(k.Addr, k.Name, "KERNAL: "+k.Desc)
	}
}

// Describe names an address of the X16's memory map for the hover of a
// number: a register, a KERNAL call, or the area it is in.
func Describe(addr uint16) (name, desc string) {
	if e, ok := exact[addr]; ok {
		return e.name, e.desc
	}
	switch {
	case addr < 0x0022:
		return "", "Zero page: KERNAL API registers r0-r15"
	case addr < 0x0080:
		return "", "Zero page: free for the user"
	case addr < 0x0100:
		return "", "Zero page: KERNAL, DOS, math library and BASIC"
	case addr < 0x0200:
		return "", "CPU stack"
	case addr < 0x0400:
		return "", "KERNAL and BASIC variables, vectors"
	case addr < 0x0800:
		return "", "Free RAM for machine code ($0400-$07FF)"
	case addr < IOStart:
		return "", "BASIC program and variables, free for the user"
	case addr < 0x9F42:
		return "", "I/O area"
	case addr < 0xA000:
		return "", "Expansion I/O"
	case addr < BankedROM:
		return "", "Banked RAM window: the bank in $00"
	}
	return "", "Banked ROM window: the bank in $01"
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return "1" + string(rune('0'+i-10))
}
