package io

import "strconv"

// Port is the 6510's on-chip I/O port: the data direction register at $00 and
// the port at $01, which also configures the memory map.
var Port = &Chip{Name: "6510 port", Base: 0x0000, Last: 0x0001, Period: 0, Regs: portRegs()}

func portRegs() []Register {
	dir := make([]Field, 6)
	for i := range dir {
		n := strconv.Itoa(i)
		dir[i] = flagV(uint8(i), "D"+n, "Direction of port bit "+n, "input", "output")
	}
	return []Register{
		{Addr: 0, Name: "D6510", Desc: "6510 data direction register: 1 = output, 0 = input", Access: ReadWrite, Fields: dir},
		{Addr: 1, Name: "R6510", Desc: "6510 port: memory configuration and the cassette", Access: ReadWrite, Fields: []Field{
			flagV(0, "LORAM", "BASIC ROM at $A000 (needs HIRAM too)", "RAM", "BASIC ROM"),
			flagV(1, "HIRAM", "KERNAL ROM at $E000 (and BASIC with LORAM)", "RAM", "KERNAL ROM"),
			flagV(2, "CHAREN", "Character ROM or I/O at $D000 (when LORAM or HIRAM is set)", "character ROM", "I/O"),
			flag(3, "CASS WRITE", "Cassette write line"),
			flagV(4, "CASS SENSE", "Cassette switch sense", "key pressed", "no key"),
			flagV(5, "CASS MOTOR", "Cassette motor (inverted)", "motor on", "motor off"),
		}},
	}
}

// Mapping says what a CPU read of an address range sees.
type Mapping uint8

// The things that can show at $A000, $D000 and $E000.
const (
	RAM Mapping = iota
	BASICROM
	KERNALROM
	IOArea
	CharROM
)

func (m Mapping) String() string {
	switch m {
	case BASICROM:
		return "BASIC ROM"
	case KERNALROM:
		return "KERNAL ROM"
	case IOArea:
		return "I/O"
	case CharROM:
		return "character ROM"
	}
	return "RAM"
}

// MemConfig is the memory map selected by the processor port, for a machine
// with no cartridge (GAME and EXROM high).
type MemConfig struct {
	LORAM, HIRAM, CHAREN bool
	A000                 Mapping // $A000-$BFFF
	D000                 Mapping // $D000-$DFFF
	E000                 Mapping // $E000-$FFFF
}

// EffectivePort is what the CPU reads at $01 for the data direction ddr and
// the latch port: output bits give the latch, input bits 0-2 are pulled up.
func EffectivePort(ddr, port byte) byte { return port&ddr | ^ddr&0x07 }

// Config decodes the effective value of $01 (see EffectivePort) into the
// memory map. Only bits 0-2 matter.
func Config(port byte) MemConfig {
	c := MemConfig{LORAM: port&1 != 0, HIRAM: port&2 != 0, CHAREN: port&4 != 0}
	if c.LORAM && c.HIRAM {
		c.A000 = BASICROM
	}
	if c.HIRAM {
		c.E000 = KERNALROM
	}
	if c.LORAM || c.HIRAM {
		c.D000 = CharROM
		if c.CHAREN {
			c.D000 = IOArea
		}
	}
	return c
}

// Visible reports what the CPU sees at addr: RAM, or the ROM or I/O that
// covers it. Addresses outside $A000-$BFFF and $D000-$FFFF are always RAM.
func (c MemConfig) Visible(addr uint16) Mapping {
	switch {
	case addr >= 0xA000 && addr < 0xC000:
		return c.A000
	case addr >= 0xD000 && addr < 0xE000:
		return c.D000
	case addr >= 0xE000:
		return c.E000
	}
	return RAM
}
