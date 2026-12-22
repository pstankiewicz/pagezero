package c64emu

import "pagezero/internal/vicii"

// The memory map. The processor port at $00/$01 drives LORAM, HIRAM and
// CHAREN (input bits read high through the pull-ups); with GAME and EXROM
// high (no cartridge) the PLA maps:
//
//   - $A000-$BFFF: BASIC ROM when LORAM and HIRAM are both high;
//   - $D000-$DFFF: I/O when CHAREN is high, the character ROM when it is
//     low, as long as LORAM or HIRAM is high; RAM otherwise;
//   - $E000-$FFFF: KERNAL ROM when HIRAM is high.
//
// Writes go to the RAM below a ROM; in the I/O area they go to the chips.
// The I/O area: VIC-II at $D000 (64 registers mirrored up to $D3FF), SID at
// $D400 (32 registers mirrored up to $D7FF), colour RAM at $D800 (4 bits),
// CIA 1 at $DC00 and CIA 2 at $DD00 (16 registers mirrored in the page),
// and the open I/O 1 and I/O 2 areas at $DE00-$DFFF.

// Port bits of $01 that are inputs on the C64 read like this: LORAM, HIRAM
// and CHAREN high (pull-ups), the cassette sense high (no button down).
const portInputs = 0x17

// kindKernal and friends index ROMSet.Info.
const (
	kindChargen = 0
	kindBasic   = 1
	kindKernal  = 2
)

func (m *Machine) banks() byte { return (m.port | ^m.ddr) & 7 }

// updateMap recomputes the read map after a write to $00 or $01.
func (m *Machine) updateMap() {
	b := m.banks()
	for i := range m.rmap {
		m.rmap[i] = mRAM
	}
	m.rmap[0] = mZero
	if b&3 == 3 {
		m.rmap[0xA], m.rmap[0xB] = mBasic, mBasic
	}
	if b&2 != 0 {
		m.rmap[0xE], m.rmap[0xF] = mKernal, mKernal
	}
	if b&3 != 0 {
		if b&4 != 0 {
			m.rmap[0xD] = mIO
		} else {
			m.rmap[0xD] = mChar
		}
	}
}

// updateVICBank follows CIA 2 port A bits 0 and 1 (inverted).
func (m *Machine) updateVICBank() {
	m.vicBase = uint16(3-m.cia2.portA()&3) << 14
}

func (m *Machine) readPort() byte {
	return m.port&m.ddr | ^m.ddr&portInputs
}

// read is a CPU read with side effects.
func (m *Machine) read(addr uint16) byte {
	switch m.rmap[addr>>12] {
	case mRAM:
		return m.ram[addr]
	case mZero:
		switch addr {
		case 0:
			return m.ddr
		case 1:
			return m.readPort()
		}
		return m.ram[addr]
	case mBasic:
		return m.basic[addr&0x1FFF]
	case mKernal:
		return m.kernal[addr&0x1FFF]
	case mChar:
		return m.chargen[addr&0x0FFF]
	}
	return m.readIO(addr)
}

// Peek reads memory as the CPU sees it, without side effects.
func (m *Machine) Peek(addr uint16) byte {
	if m.rmap[addr>>12] != mIO {
		return m.read(addr)
	}
	switch addr >> 8 & 0xF {
	case 0x0, 0x1, 0x2, 0x3:
		r := addr & 0x3F
		switch r {
		case 0x19:
			return m.vicIRQReg()
		case 0x1E:
			return m.colSS
		case 0x1F:
			return m.colSB
		}
		return m.vic.Read(int(r))
	case 0xC:
		return m.cia1Port(byte(addr), true)
	case 0xD:
		return m.cia2Port(byte(addr), true)
	case 0x4, 0x5, 0x6, 0x7:
		r := byte(addr & 0x1F)
		if r == 0x1B || r == 0x1C {
			return 0
		}
	}
	return m.readIO(addr)
}

// PeekRAM reads the RAM below whatever is mapped.
func (m *Machine) PeekRAM(addr uint16) byte { return m.ram[addr] }

// RAM returns the 64 KB of RAM (the caller must not keep it across a
// concurrent run).
func (m *Machine) RAM() *[0x10000]byte { return &m.ram }

// ColorRAM returns the 1 KB of colour RAM (4 bits per byte).
func (m *Machine) ColorRAM() *[0x400]byte { return &m.color }

// Poke writes memory as the CPU does (I/O side effects included).
func (m *Machine) Poke(addr uint16, v byte) { m.write(addr, v) }

// write is a CPU write.
func (m *Machine) write(addr uint16, v byte) {
	switch {
	case addr < 2:
		if addr == 0 {
			m.ddr = v
		} else {
			m.port = v
		}
		m.ram[addr] = v
		m.updateMap()
	case m.rmap[addr>>12] == mIO:
		m.writeIO(addr, v)
	default:
		m.ram[addr] = v
	}
}

// openBus approximates what an unconnected read sees: the byte the VIC
// fetched in the first phase, which outside the display is the idle access
// to $3FFF of its bank.
func (m *Machine) openBus() byte { return m.ram[m.vicBase|0x3FFF] }

func (m *Machine) vicIRQReg() byte {
	v := m.vic.Read(vicii.RegIRQFlag) | m.colFlags
	if m.colFlags&m.vic.Reg(vicii.RegIRQMask)&6 != 0 {
		v |= 0x80
	}
	return v
}

func (m *Machine) readIO(addr uint16) byte {
	switch addr >> 8 & 0xF {
	case 0x0, 0x1, 0x2, 0x3:
		r := addr & 0x3F
		switch r {
		case vicii.RegIRQFlag:
			return m.vicIRQReg()
		case 0x1E:
			m.pollCollisions()
			v := m.colSS
			m.colSS = 0
			return v
		case 0x1F:
			m.pollCollisions()
			v := m.colSB
			m.colSB = 0
			return v
		}
		return m.vic.Read(int(r))
	case 0x4, 0x5, 0x6, 0x7:
		r := byte(addr & 0x1F)
		switch r {
		case 0x19, 0x1A:
			return 0xFF // no paddles
		case 0x1B, 0x1C:
			if m.audio != nil {
				return m.audio.Read(m.cpu.Cycles, r)
			}
			return 0
		}
		return m.sidLast
	case 0x8, 0x9, 0xA, 0xB:
		return m.color[addr&0x3FF] | m.openBus()&0xF0
	case 0xC:
		return m.cia1Port(byte(addr), false)
	case 0xD:
		return m.cia2Port(byte(addr), false)
	}
	return m.openBus()
}

func (m *Machine) writeIO(addr uint16, v byte) {
	switch addr >> 8 & 0xF {
	case 0x0, 0x1, 0x2, 0x3:
		r := int(addr & 0x3F)
		m.vic.Write(r, v)
		m.vreg[r] = v
		if r == vicii.RegIRQFlag {
			m.colFlags &^= v & 6
		}
	case 0x4, 0x5, 0x6, 0x7:
		m.sidLast = v
		if m.audio != nil {
			m.audio.Write(m.cpu.Cycles, byte(addr&0x1F), v)
		}
	case 0x8, 0x9, 0xA, 0xB:
		m.color[addr&0x3FF] = v & 0x0F
	case 0xC:
		m.cia1.write(byte(addr), v)
	case 0xD:
		m.cia2.write(byte(addr), v)
		if r := addr & 0x0F; r == 0 || r == 2 {
			m.updateVICBank()
		}
	}
}

// pollCollisions takes the collisions the video output found. A collision
// register that goes from empty to non-empty sets its interrupt flag.
func (m *Machine) pollCollisions() {
	if m.video == nil {
		return
	}
	ss, sb := m.video.Collisions()
	if ss != 0 {
		if m.colSS == 0 {
			m.colFlags |= 4
		}
		m.colSS |= ss
	}
	if sb != 0 {
		if m.colSB == 0 {
			m.colFlags |= 2
		}
		m.colSB |= sb
	}
}

// cia1Port reads CIA 1: the keyboard matrix and the joysticks are on the
// ports (joystick 2 on port A, joystick 1 on port B, active low).
func (m *Machine) cia1Port(r byte, peek bool) byte {
	switch r & 0x0F {
	case 0x00:
		pa := m.cia1.portA() &^ m.joy[1]
		pb := m.cia1.portB() &^ m.joy[0]
		// A key connects its row (port A) with its column (port B): a
		// column driven low pulls the row low.
		for row := 0; row < 8; row++ {
			if m.keys[row]&^pb != 0 {
				pa &^= 1 << row
			}
		}
		return pa
	case 0x01:
		pa := m.cia1.portA() &^ m.joy[1]
		pb := m.cia1.portB() &^ m.joy[0]
		for row := 0; row < 8; row++ {
			if pa&(1<<row) == 0 {
				pb &^= m.keys[row]
			}
		}
		return pb
	}
	if peek {
		return m.cia1.peek(r)
	}
	return m.cia1.read(r)
}

// cia2Port reads CIA 2. Port A bits 6 and 7 are the serial bus CLK and DATA
// inputs; with no device on the bus they read the lines the C64 itself
// drives (its outputs on bits 4 and 5 go through inverters).
func (m *Machine) cia2Port(r byte, peek bool) byte {
	if r&0x0F == 0 {
		pa := m.cia2.portA()
		lines := byte(0xC0)
		if pa&0x10 != 0 {
			lines &^= 0x40
		}
		if pa&0x20 != 0 {
			lines &^= 0x80
		}
		return pa & (lines | 0x3F | m.cia2.ddra)
	}
	if peek {
		return m.cia2.peek(r)
	}
	return m.cia2.read(r)
}
