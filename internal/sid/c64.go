package sid

import (
	"pagezero/internal/m6502"
)

// The C64 model: 64 KiB of RAM with the processor port banking, the I/O area
// with the SID chips, two CIAs and a VIC-II that only knows its raster
// interrupt, and a small stub where the KERNAL ROM would be. No ROM data is
// used or needed: the stub is a few bytes of 6502 code made here.
//
// Memory reads of the BASIC ROM area return RAM, the character ROM area
// reads as zeros, and the rest of the KERNAL area is filled with RTS so a
// tune that calls a KERNAL routine it expects to return, returns.

// The fake KERNAL: addresses of the entry points the IRQ chain uses, the
// same as the real ones.
const (
	kernalIRQEntry = 0xFF48 // the hardware IRQ vector points here
	kernalIRQTail  = 0xEA7B // keyboard scan, acknowledge CIA 1, falls into the exit
	kernalIRQExit  = 0xEA81 // pull Y, X, A and RTI
	kernalIRQAck   = 0xEA31 // the default $0314 target: acknowledge CIA 1, then exit
	kernalNMIEntry = 0xFE43 // SEI, JMP ($0318): the registers are not saved here
	kernalNMIAck   = 0xFE47 // the default $0318 target: save the registers, acknowledge CIA 2, exit
	kernalNMIExit  = 0xFEBC
	kernalBRKVec   = 0xFE66
)

// sidDev is one SID chip mapped into the I/O area.
type sidDev struct {
	base uint16 // $D400, $D420, ... $DE00
	chip Chip
	last uint64   // the cycle the chip has run to
	regs [32]byte // last value written to each register
	out  []int16  // samples made since the last drain
	err  error    // first error from the chip
	skip bool     // do not clock the chip: time passes without sound (the BASIC boot)
	// bootLog holds the register writes of the BASIC boot, pairs of register
	// and value.
	bootLog []byte

	// scope: the chip's voice tap is on (see scope.go); scopeOut holds the
	// voice samples of the frame being run.
	scope    bool
	scopeOut [3][]int16
}

// clockChip runs a chip n cycles in steps the chip accepts and appends its
// samples to out.
func clockChip(chip Chip, n uint64, out []int16) ([]int16, error) {
	var first error
	for n > 0 {
		step := n
		if step > MaxClockCycles {
			step = MaxClockCycles
		}
		var err error
		out, err = chip.Clock(int(step), out)
		if err != nil && first == nil {
			first = err
		}
		n -= step
	}
	return out, first
}

// sync runs the chip to the given cycle.
func (d *sidDev) sync(now uint64) {
	if now <= d.last {
		return
	}
	n := now - d.last
	d.last = now
	if d.skip {
		return
	}
	var err error
	d.out, err = clockChip(d.chip, n, d.out)
	if err != nil && d.err == nil {
		d.err = err
	}
	if d.scope {
		d.chip.ScopeTake(&d.scopeOut)
	}
}

// write sends a register write to the chip.
func (d *sidDev) write(reg, v byte) {
	d.regs[reg] = v
	d.chip.Write(reg, v)
	if d.skip {
		d.bootLog = append(d.bootLog, reg, v) // for the boot snapshot (bootcache.go)
	}
}

type c64 struct {
	cpu *m6502.CPU
	ram [0x10000]byte
	// colorRAM is the 1 KiB of 4-bit colour memory at $D800.
	colorRAM [0x400]byte
	kernal   [0x2000]byte // $E000-$FFFF as the CPU sees it with the KERNAL on
	basic    [0x2000]byte // $A000-$BFFF with the BASIC ROM on (only if hasROM or psidROM)
	// hasROM: the user's BASIC and KERNAL ROM images are in place of the
	// stub and the machine boots through them (see basic.go).
	hasROM bool
	// psidROM: the images are in place for a PSID tune, which does not boot:
	// the reset goes straight to the driver, as in libsidplayfp and vsid
	// with the ROMs. The RAM under the KERNAL keeps the power-on pattern.
	psidROM bool
	// chargen is the character ROM as the VIC sees it at $1000-$1FFF of
	// banks 0 and 2 (the user's image; zero without it). Only the high
	// nibble of colour RAM reads depends on it (colorbus.go).
	chargen [0x1000]byte

	// Processor port at $00/$01 (port.go).
	ddr, port byte
	pp        portState

	cia  [2]cia
	last [2]uint64 // cycle each CIA has been advanced to

	vic        [0x40]byte
	vicFlags   byte   // $D019 interrupt flags (bit 0 raster)
	vicLast    uint64 // cycle the raster interrupt was checked up to
	vicAt      uint64 // cycle of the raster compare that set the flag
	cyclesLine uint64
	frameCyc   uint64

	sids []*sidDev

	// changes counts the writes that changed a byte of RAM and ios the
	// accesses to the I/O area; the wait loop skipping looks at them (waitloop.go).
	changes, ios uint64

	// playsid turns on PlaySID's special I/O mode: a write to a SID register
	// reaches the chip even when the I/O area is banked out (the byte also
	// goes to the RAM below, which the tune may use as data).
	playsid bool

	// noSerial makes the clock and data lines of the serial bus (bits 6 and
	// 7 of $DD00) read 0, as in VICE's vsid, which has no serial bus: a
	// PSID tune (TestVsidCIA2PortA). Otherwise they read 1 when they are
	// inputs, as before.
	noSerial bool

	// vs is the VIC-II bus timing: badlines and sprite DMA (vic.go).
	vs vicState
}

// newC64 makes the machine. The time-of-day pins of the CIAs are driven at
// mainsHz from a CPU clock of clockHz (whole Hz).
func newC64(frameCycles, lineCycles int, clockHz, mainsHz uint64) *c64 {
	m := &c64{frameCyc: uint64(frameCycles), cyclesLine: uint64(lineCycles)}
	for i := range m.cia {
		m.cia[i].tod.num, m.cia[i].tod.den = clockHz, mainsHz
	}
	m.cia[1].nmi = true
	m.cpu = m6502.New(m)
	m.cpu.Cycles = 0
	m.reset()
	return m
}

// powerOnRAM is the RAM pattern VICE (x64sc) leaves at power-on: runs of four
// $FF bytes and four $00 bytes, the first run of $FF ending at $0001, and the
// whole pattern inverted in the blocks of 16 KB that start at $0000 and $8000
// ($4000 and $C000 hold it as it is). A dump of the whole RAM of a booted VICE
// agrees with this everywhere the KERNAL has not written. VICE also flips about
// one bit in 128 bytes at random, differently on every start; that is not
// modelled. The KERNAL RAMTAS only clears $0000-$0101 and $0200-$03FF, so the
// rest stays as it is.
var powerOnRAM = func() (r [0x10000]byte) {
	for a := range r {
		if ((a+2)>>2^a>>14^1)&1 == 0 {
			r[a] = 0xFF
		}
	}
	return
}()

// reset sets RAM to the power-on pattern and the devices to the state after
// the power is on, and installs the KERNAL stub. The SID chips stay mapped.
func (m *c64) reset() {
	m.ram = powerOnRAM
	m.colorRAM = [0x400]byte{}
	m.resetPort()
	m.cia[0].reset()
	m.cia[1].reset()
	m.cia[0].t, m.cia[1].t = m.cpu.Cycles, m.cpu.Cycles
	m.last = [2]uint64{m.cpu.Cycles, m.cpu.Cycles}
	m.vic = [0x40]byte{}
	m.vicFlags = 0
	m.vicLast = m.cpu.Cycles
	m.vicAt = 0
	m.cpu.IRQ = false
	m.vs.reset()
	// A PSID tune on the ROM images (psidROM) gets the machine as
	// libsidplayfp and vsid leave it: no boot, so the screen and the RAM
	// under the ROMs keep the power-on pattern (Engine.Start clears
	// $0002-$03FF), and no stub: the driver brings the handlers of
	// $0314-$0319 (buildDriver).
	if !m.hasROM && !m.psidROM {
		// What the KERNAL's boot does to the RAM before a tune starts: RAMTAS
		// clears the zero page (but the port) and $0200-$03FF, the screen
		// clear fills the screen with spaces and the colour RAM with light
		// blue. The rest stays as the power-on pattern left it.
		clear(m.ram[0x02:0x100])
		clear(m.ram[0x0200:0x0400])
		for i := 0x0400; i < 0x07E8; i++ {
			m.ram[i] = 0x20
		}
		for i := range m.colorRAM {
			m.colorRAM[i] = 0x0E
		}
		m.installKernal()
	}
}

// installKernal writes the stub: an IRQ chain like the real one (save the
// registers, jump through the vector at $0314, which points at the routine
// that acknowledges CIA 1 and returns), the NMI chain through $0318, the BRK
// vector at $0316, and the three hardware vectors. The vectors also go to the
// RAM under the KERNAL so a tune that switches the ROM off and leaves them
// alone still has a working IRQ.
func (m *c64) installKernal() {
	for i := range m.kernal {
		m.kernal[i] = 0x60 // RTS
	}
	// Each piece goes to the ROM stub and to the RAM under it (the filler
	// RTS bytes do not: tunes may expect free RAM there to be zero).
	put := func(addr uint16, code ...byte) {
		copy(m.kernal[addr-0xE000:], code)
		copy(m.ram[addr:], code)
	}
	// Hardware IRQ entry: PHA TXA PHA TYA PHA TSX LDA $0104,X AND #$10 BEQ +3
	// JMP ($0316) JMP ($0314)
	put(kernalIRQEntry,
		0x48, 0x8A, 0x48, 0x98, 0x48, 0xBA, 0xBD, 0x04, 0x01, 0x29, 0x10,
		0xF0, 0x03, 0x6C, 0x16, 0x03, 0x6C, 0x14, 0x03)
	// Acknowledge CIA 1 by reading its ICR, then fall into the exit.
	put(kernalIRQAck, 0xAD, 0x0D, 0xDC, 0x4C, kernalIRQExit&0xFF, kernalIRQExit>>8)
	// The tail of the real IRQ routine, which tunes jump to as a way out of
	// their own handler: $EA7B is the keyboard scan (JSR $EA87; not in the
	// stub: three NOPs), $EA7E reads the ICR of CIA 1, and $EA81 is the exit.
	put(kernalIRQTail, 0xEA, 0xEA, 0xEA, 0xAD, 0x0D, 0xDC)
	// Exit: PLA TAY PLA TAX PLA RTI
	put(kernalIRQExit, 0x68, 0xA8, 0x68, 0xAA, 0x68, 0x40)
	// NMI entry, as the real one: SEI, JMP ($0318). It saves nothing: a tune's
	// own NMI routine ends with PLA and RTI for what it pushed itself (the
	// default routine below saves the registers).
	put(kernalNMIEntry, 0x78, 0x6C, 0x18, 0x03)
	// Default NMI routine: PHA TXA PHA TYA PHA, LDA $DD0D (acknowledge CIA 2),
	// JMP exit.
	put(kernalNMIAck, 0x48, 0x8A, 0x48, 0x98, 0x48, 0xAD, 0x0D, 0xDD,
		0x4C, kernalNMIExit&0xFF, kernalNMIExit>>8)
	// NMI exit: PLA TAY PLA TAX PLA RTI
	put(kernalNMIExit, 0x68, 0xA8, 0x68, 0xAA, 0x68, 0x40)
	// BRK default: the same exit as the IRQ.
	put(kernalBRKVec, 0x4C, kernalIRQExit&0xFF, kernalIRQExit>>8)
	vectors := []byte{
		kernalNMIEntry & 0xFF, kernalNMIEntry >> 8, // $FFFA NMI
		0x00, 0xE0, // $FFFC reset: unused
		kernalIRQEntry & 0xFF, kernalIRQEntry >> 8, // $FFFE IRQ
	}
	put(0xFFFA, vectors...)
	// The RAM vectors of the KERNAL.
	copy(m.ram[0x0314:], []byte{
		kernalIRQAck & 0xFF, kernalIRQAck >> 8,
		kernalBRKVec & 0xFF, kernalBRKVec >> 8,
		kernalNMIAck & 0xFF, kernalNMIAck >> 8,
	})
}

// bank returns the effective processor port bits: LORAM, HIRAM and CHAREN.
// Input bits read high (pull-ups).
func (m *c64) bank() byte { return (m.port&m.ddr | ^m.ddr) & 7 }

// ioVisible and kernalVisible follow the PLA table of the C64.
func (m *c64) ioVisible() bool {
	b := m.bank()
	return b&3 != 0 && b&4 != 0
}

func (m *c64) charVisible() bool {
	b := m.bank()
	return b&3 != 0 && b&4 == 0
}

func (m *c64) kernalVisible() bool { return m.bank()&2 != 0 }

// Read implements m6502.Bus.
func (m *c64) Read(addr uint16) byte {
	if m.cpu.Cycles >= m.vs.watch {
		m.vicBus(true)
	}
	switch {
	case addr == 0:
		return m.ddr
	case addr == 1:
		return m.readPortData()
	case addr < 0xA000:
		return m.ram[addr]
	case addr < 0xC000:
		if (m.hasROM || m.psidROM) && m.bank()&3 == 3 {
			return m.basic[addr-0xA000]
		}
		return m.ram[addr]
	case addr < 0xD000:
		return m.ram[addr]
	case addr < 0xE000:
		if m.ioVisible() {
			m.ios++
			return m.readIO(addr)
		}
		if m.charVisible() {
			// The user's character ROM (zeros without it).
			return m.chargen[addr-0xD000]
		}
		return m.ram[addr]
	default:
		if m.kernalVisible() {
			return m.kernal[addr-0xE000]
		}
		return m.ram[addr]
	}
}

// Write implements m6502.Bus. Writes under a ROM area go to the RAM.
func (m *c64) Write(addr uint16, v byte) {
	if m.cpu.Cycles >= m.vs.watch {
		m.vicBus(false)
	}
	switch {
	case addr == 0:
		m.changes++
		m.writeDDR(v)
		m.ram[0] = v
	case addr == 1:
		m.changes++
		m.writePortData(v)
		m.ram[1] = v
	case addr >= 0xD000 && addr < 0xE000 && m.ioVisible():
		m.ios++
		m.writeIO(addr, v)
	default:
		if m.ram[addr] != v {
			m.changes++
		}
		m.ram[addr] = v
		if m.playsid && addr >= 0xD400 && addr < 0xE000 {
			if d, reg := m.sidAt(addr); d != nil && (addr < 0xD800 || addr >= 0xDE00) {
				d.sync(m.cpu.Cycles)
				d.write(reg, v)
			}
		}
	}
}

// sidAt finds the chip that answers at an I/O address. The chip at $D400
// also answers at every 32 bytes up to $D7FF, where no other chip is.
func (m *c64) sidAt(addr uint16) (*sidDev, byte) {
	for _, d := range m.sids {
		if addr >= d.base && addr < d.base+0x20 {
			return d, byte(addr - d.base)
		}
	}
	if addr >= 0xD400 && addr < 0xD800 && len(m.sids) > 0 {
		return m.sids[0], byte(addr & 0x1F)
	}
	return nil, 0
}

func (m *c64) readIO(addr uint16) byte {
	switch {
	case addr < 0xD400:
		// An access in cycle c sees the compare of cycle c (x64sc runs the
		// VIC's cycle first; TestVICERasterCompareWriteCycles).
		m.syncVICTo(m.cpu.Cycles - 1)
		return m.readVIC(addr & 0x3F)
	case addr < 0xD800 || addr >= 0xDE00:
		if d, reg := m.sidAt(addr); d != nil {
			d.sync(m.cpu.Cycles)
			return d.chip.Read(reg)
		}
		return 0xFF
	case addr < 0xDC00:
		// The high nibble is the VIC's fetch of this cycle (colorbus.go).
		return m.colorRAM[addr-0xD800] | m.vicPhi1(m.cpu.Cycles)&0xF0
	case addr < 0xDE00:
		i := int(addr >> 8 & 1)
		m.syncCIA()
		v := m.cia[i].read(byte(addr))
		m.updateLines()
		if i == 1 && addr&0x0F == 0 && m.noSerial {
			v &= 0x3F
		}
		return v
	}
	return 0xFF
}

func (m *c64) writeIO(addr uint16, v byte) {
	switch {
	case addr < 0xD400:
		m.syncVICTo(m.cpu.Cycles - 1) // as in readIO
		m.writeVIC(addr&0x3F, v)
	case addr < 0xD800 || addr >= 0xDE00:
		if d, reg := m.sidAt(addr); d != nil {
			d.sync(m.cpu.Cycles)
			d.write(reg, v)
		}
	case addr < 0xDC00:
		m.colorRAM[addr-0xD800] = v & 0x0F
	case addr < 0xDE00:
		i := int(addr >> 8 & 1)
		m.syncCIA()
		m.cia[i].write(byte(addr), v)
		m.updateLines()
	}
}

// syncCIA brings both CIAs up to the current cycle.
func (m *c64) syncCIA() {
	now := m.cpu.Cycles
	for i := range m.cia {
		if now > m.last[i] {
			m.cia[i].advance(now - m.last[i])
			m.last[i] = now
		}
	}
}

// updateLines sets the CPU's IRQ line from CIA 1 and the VIC, and records a
// falling edge of the NMI line (CIA 2).
func (m *c64) updateLines() {
	early := m.pollEarly()
	// The CPU sees the VIC's line two cycles after the compare, like the CIA's.
	m.cpu.IRQ = m.cia[0].irq(early) ||
		m.vicFlags&m.vic[0x1A]&0x0F != 0 && m.cpu.Cycles-early >= m.vicAt+2
}

// pollEarly is 1 after a taken branch that stayed in its page, whose interrupt
// poll comes a cycle before the end of the instruction (see
// m6502.CPU.BranchEarly), and 0 after any other instruction. When the VIC
// held the bus in the branch's third cycle, the poll was before the stall
// (Cliffhanger_BASIC: VICE took the CIA's interrupt that came during such a
// stall only after the next instruction).
func (m *c64) pollEarly() uint64 {
	if m.cpu.BranchEarly {
		return m.cpu.Cycles - m.cpu.BranchPoll
	}
	return 0
}

// pollNMI hands the CPU the NMI edge of CIA 2, as the CPU would have seen it:
// it polls in the second last cycle of an instruction, so an edge in a cycle
// up to two before the end of the one that has just run is taken now. It is
// called at an instruction boundary.
func (m *c64) pollNMI() {
	c := &m.cia[1]
	if c.edgeOK && c.edgeAt+2+m.pollEarly() <= m.cpu.Cycles {
		c.edgeOK = false
		m.cpu.TriggerNMI()
	}
}

// sync brings the timers and the raster interrupt up to date and sets the
// interrupt lines. The interrupt-driven mode calls it before each
// instruction.
func (m *c64) sync() {
	m.syncCIA()
	m.syncVIC()
	m.updateLines()
	m.pollNMI()
}

// rasterLine returns the raster line at a cycle (frame 0 starts at cycle 0).
func (m *c64) rasterLine(now uint64) int {
	if now == 0 {
		return 0
	}
	return int((now - 1) % m.frameCyc / m.cyclesLine)
}

// rasterReg is the raster line that $D011/$D012 show at a cycle: the line,
// except in the first cycle of line 0, where the register still holds the
// last line of the frame (the counter goes to 0 a cycle late; x64sc,
// TestVICEColorRAM: a wait for bit 7 of $D011 to clear left the loop one
// round later in VICE than in the model).
func (m *c64) rasterReg(now uint64) int {
	l := m.rasterLine(now)
	if l == 0 && now > 0 && (now-1)%m.cyclesLine == 0 {
		return int(m.frameCyc/m.cyclesLine) - 1
	}
	return l
}

func (m *c64) rasterCompare() int {
	return int(m.vic[0x12]) | int(m.vic[0x11]&0x80)<<1
}

// nextRasterCycle returns the first cycle after t at which the raster
// reaches the compare line. The compare of line 0 comes a cycle later than
// that of the others, when the counter shows 0 (see rasterReg; x64sc,
// TestVICERasterIRQCycle).
func (m *c64) nextRasterCycle(t uint64) uint64 {
	line := uint64(m.rasterCompare())
	frameStart := t - t%m.frameCyc
	c := frameStart + line*m.cyclesLine
	if line == 0 {
		c++
	}
	for c <= t {
		c += m.frameCyc
	}
	return c
}

// syncVIC sets the raster interrupt flag for every compare match since the
// last call.
func (m *c64) syncVIC() { m.syncVICTo(m.cpu.Cycles) }

// syncVICTo is syncVIC up to the compare at cycle now (the compare of cycle
// c+1 has vicAt c).
func (m *c64) syncVICTo(now uint64) {
	if now <= m.vicLast {
		return
	}
	if m.rasterCompare() < int(m.frameCyc/m.cyclesLine) {
		if next := m.nextRasterCycle(m.vicLast); next <= now {
			m.vicFlags |= 1
			m.vicAt = next
		}
	}
	m.vicLast = now
}

func (m *c64) readVIC(reg uint16) byte {
	switch reg {
	case 0x11:
		return m.vic[0x11]&0x7F | byte(m.rasterReg(m.cpu.Cycles)>>1)&0x80
	case 0x12:
		return byte(m.rasterReg(m.cpu.Cycles))
	case 0x19:
		v := m.vicFlags&0x0F | 0x70
		if m.vicFlags&m.vic[0x1A]&0x0F != 0 {
			v |= 0x80
		}
		return v
	case 0x1A:
		return m.vic[0x1A] | 0xF0
	case 0x13, 0x14, 0x1E, 0x1F:
		// The light pen latches (no light pen) and the collision registers
		// (collisions are not modelled) read 0; they cannot be written.
		return 0
	case 0x16:
		return m.vic[reg] | 0xC0
	case 0x18:
		return m.vic[reg] | 0x01
	}
	if reg >= 0x2F {
		return 0xFF
	}
	if reg >= 0x20 {
		return m.vic[reg] | 0xF0 // the colours have four bits
	}
	return m.vic[reg]
}

func (m *c64) writeVIC(reg uint16, v byte) {
	switch reg {
	case 0x19:
		m.vicFlags &^= v & 0x0F // writing a 1 acknowledges
		m.updateLines()
		return
	case 0x1A:
		m.vic[reg] = v & 0x0F
		m.updateLines()
		return
	}
	if reg == 0x11 || reg == 0x12 {
		// The compares up to the cycle of the write (writeIO brought the flag
		// up to it) use the old value; x64sc compares the new one from the
		// next cycle on.
		old := m.rasterCompare()
		m.vic[reg] = v
		if reg == 0x11 {
			m.vicD011Written()
		}
		m.compareWritten(old)
		return
	}
	if reg < 0x2F {
		m.vic[reg] = v
	}
}

// compareWritten interrupts when a write of $D011 or $D012 made the raster
// compare value equal to the line the raster is in during the next cycle,
// and the old value did not match it: x64sc compares in every cycle, from the
// one after the write, and interrupts when no match becomes a match
// (TestVICERasterCompareWrite). A new line that starts in the next cycle is
// syncVIC's (its compare has the new value too).
func (m *c64) compareWritten(old int) {
	now := m.cpu.Cycles
	line := m.rasterReg(now + 1)
	if c := m.rasterCompare(); c == old || c != line || old == line {
		return
	}
	m.vicFlags |= 1
	m.vicAt = now
	m.updateLines()
}

// vicBus is the slow path of a bus access, taken when a VIC event is due or
// a held span begins: the line events run, and a read that falls into a span
// waits for its end (the CPU is held at its first read; writes go on).
func (m *c64) vicBus(read bool) {
	m.vicTick(m.cpu.Cycles)
	if !read {
		return
	}
	for {
		end := m.vs.stallEnd(m.cpu.Cycles)
		if end == m.cpu.Cycles {
			return
		}
		m.cpu.Cycles = end
		m.vicTick(end)
	}
}
