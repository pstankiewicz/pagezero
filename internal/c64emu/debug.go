package c64emu

// What a debugger needs of the machine beside the hooks (OnExec, OnAccess):
// the memory banks by the names VICE gives them, without side effects, the
// interrupt that was just entered, and the processor port.

// Interrupt is an interrupt sequence the CPU ran.
type Interrupt uint8

// Interrupts.
const (
	IntNone Interrupt = iota
	IntIRQ
	IntNMI
)

// Entered reports, while OnExec runs, whether the instruction it is asked
// about is the first one after an interrupt sequence (IntIRQ or IntNMI),
// and the address the interrupted code resumes at. A BRK is an instruction,
// not an interrupt sequence: it is IntNone.
func (m *Machine) Entered() (Interrupt, uint16) { return m.entered, m.enteredFrom }

// PeekROM reads the ROM bank: BASIC at $A000-$BFFF, the character ROM at
// $D000-$DFFF and the KERNAL at $E000-$FFFF whatever the banking, the RAM
// elsewhere.
func (m *Machine) PeekROM(addr uint16) byte {
	switch addr >> 12 {
	case 0xA, 0xB:
		return m.basic[addr&0x1FFF]
	case 0xD:
		return m.chargen[addr&0x0FFF]
	case 0xE, 0xF:
		return m.kernal[addr&0x1FFF]
	}
	return m.ram[addr]
}

// PeekIO reads the I/O bank: the chips at $D000-$DFFF whatever the banking
// (no side effects), what the CPU sees elsewhere.
func (m *Machine) PeekIO(addr uint16) byte {
	if addr>>12 != 0xD || m.rmap[0xD] == mIO {
		return m.Peek(addr)
	}
	saved := m.rmap[0xD]
	m.rmap[0xD] = mIO
	v := m.Peek(addr)
	m.rmap[0xD] = saved
	return v
}

// PokeRAM writes the RAM below whatever is mapped (the processor port at $00
// and $01 is not touched).
func (m *Machine) PokeRAM(addr uint16, v byte) { m.ram[addr] = v }

// PokeIO writes the I/O bank: the chips at $D000-$DFFF whatever the
// banking, as the CPU writes elsewhere.
func (m *Machine) PokeIO(addr uint16, v byte) {
	if addr>>12 != 0xD || m.rmap[0xD] == mIO {
		m.write(addr, v)
		return
	}
	m.writeIO(addr, v)
}

// Port returns the processor port: the data direction register ($00) and
// the data register ($01) as the CPU reads them.
func (m *Machine) Port() (ddr, port byte) { return m.ddr, m.readPort() }

// ClearSkip makes the next run ask OnExec about the instruction at PC even
// when the run before stopped there (a debugger that moved PC, or that
// wants the hook to see the instruction again).
func (m *Machine) ClearSkip() { m.skipSet = false }
