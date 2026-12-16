package vicii

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/m6502"
)

// Machine is a C64 reduced to what the bus timing needs: 64 KB of RAM with the
// processor port, a stub where the KERNAL ROM would be, the VIC-II timing model
// and CIA 1 (so that the system interrupt of a program that leaves it on is
// there). The processor is the built-in 6502 core, run cycle by cycle against
// the model: a read of the CPU waits while BA is low, the registers of the VIC
// change at the cycle of the write, and the interrupt line is polled where the
// 6510 polls it.
//
// Not modelled: the SID (its registers are plain memory), CIA 2 (plain
// memory), the keyboard, the ROMs (the KERNAL area holds a stub that makes the
// IRQ chain and returns from calls), BASIC (a program starts at the SYS
// address of its BASIC stub), the VIC's graphics output and the NMI line.
type Machine struct {
	opt  Options
	Chip *Chip
	CPU  *m6502.CPU
	cia1 *cia

	RAM      [0x10000]byte
	colorRAM [0x400]byte
	kernal   [0x2000]byte
	io       [0x1000]byte // plain memory for the parts of $D000-$DFFF without a model
	ddr      byte
	port     byte

	ticked uint64   // the last cycle the chip has been run to
	last   Cycle    // the chip's state in cycle ticked
	irq    [16]bool // the IRQ line (VIC or CIA) in the cycle k at index k&15

	rec *Recording
	// the instruction being run
	cur       int32
	firstAddr int32
	secondOK  bool
	accessN   int

	// Stalls counts the cycles in which the CPU waited for a read, and
	// WriteInAEC the writes that came in a cycle in which AEC was low (the
	// 6510 cannot do them; the model lets them through and counts them).
	Stalls     uint64
	WriteInAEC uint64
}

// Options of a machine.
type Options struct {
	Variant Variant
	// RecordFrom is the first frame of the recording, RecordFrames how many
	// frames are kept (0: none; at most MaxRecordFrames).
	RecordFrom, RecordFrames int
	// NoSystemIRQ leaves CIA 1's timer off, so the system interrupt does
	// not run (a program that sets its own interrupts with SEI first does
	// not see it either).
	NoSystemIRQ bool
}

// recMargin is how many cycles before the recording an instruction may start
// and still be listed (a long stall plus the instruction).
const recMargin = 100

// MaxRecordFrames bounds a recording.
const MaxRecordFrames = 8

// Recording is what the machine kept of the frames it was asked to record.
type Recording struct {
	Timing Timing
	// FirstCycle is the number of the first recorded cycle (cycles count
	// from 1; the first cycle of frame f is f*CyclesPerFrame+1).
	FirstCycle uint64
	Cycles     []CycleRec
	Instrs     []InstrRec
	Writes     []RegAccess
}

// CPUState is what the CPU did in a cycle.
type CPUState uint8

const (
	// CPUNone: the cycle was not run (the recording was cut short).
	CPUNone CPUState = iota
	// CPURead and CPUWrite: a bus access.
	CPURead
	CPUWrite
	// CPUStalled: the CPU wanted to read and was held (BA low).
	CPUStalled
)

var cpuNames = [...]string{"none", "read", "write", "stalled"}

func (s CPUState) String() string { return cpuNames[s] }

// CycleRec is one recorded cycle.
type CycleRec struct {
	VIC   Cycle
	CPU   CPUState
	Instr int32 // index into Instrs, -1 when the CPU did nothing
	Addr  uint16
	Data  byte
}

// InstrRec is an instruction (or an interrupt sequence) that ran in the
// recording.
type InstrRec struct {
	PC     uint16
	Opcode byte
	// Interrupt: the seven cycles of an IRQ entry (Opcode is not set).
	Interrupt bool
	// Start is the first cycle of the instruction, including the cycles it
	// waited; End the last one.
	Start, End uint64
	// Stalled is the number of cycles it waited for the VIC.
	Stalled int
}

// RegAccess is a write to a VIC register.
type RegAccess struct {
	Cycle uint64
	Line  uint16
	X     uint8
	Reg   uint8
	Value byte
	Instr int32
}

// NewMachine returns a machine in the state of a booted C64, with nothing loaded.
func NewMachine(opt Options) *Machine {
	if opt.RecordFrames > MaxRecordFrames {
		opt.RecordFrames = MaxRecordFrames
	}
	m := &Machine{opt: opt, Chip: NewChip(opt.Variant), cia1: newCIA()}
	m.CPU = m6502.New(m)
	t := m.Chip.Timing()
	m.Chip.SetPower()
	m.ddr, m.port = 0x2F, 0x37
	m.installKernal()
	// The default system interrupt: CIA 1 timer A as the KERNAL sets it,
	// 1/60 s (PAL: 1/50 s on a 50 Hz machine uses the same latch scaled).
	latch := uint16(0x4025)
	if t.Variant == NTSC {
		latch = 0x4295
	}
	m.cia1.latchA, m.cia1.ta = latch, latch
	if !opt.NoSystemIRQ {
		m.cia1.cra, m.cia1.mask = 1, 1
	}
	m.cia1.ddra, m.cia1.ddrb = 0x03, 0
	if opt.RecordFrames > 0 {
		f := t.CyclesPerFrame()
		m.rec = &Recording{
			Timing:     t,
			FirstCycle: uint64(opt.RecordFrom)*uint64(f) + 1,
			Cycles:     make([]CycleRec, opt.RecordFrames*f),
		}
		for i := range m.rec.Cycles {
			m.rec.Cycles[i].Instr = -1
		}
	}
	m.cur = -1
	return m
}

// Recording returns what was recorded (nil without RecordFrames).
func (m *Machine) Recording() *Recording { return m.rec }

// Cycle returns the number of the last cycle the CPU has run.
func (m *Machine) Cycle() uint64 { return m.CPU.Cycles }

// ErrNotPRG is returned for data that is not a program file.
var ErrNotPRG = errors.New("not a C64 program file")

// returnAddr is where a program that ends with RTS lands: the wait for a key of
// the KERNAL, as after a SYS from the READY prompt.
const returnAddr = 0xE5CD

// LoadPRG puts a program file in RAM and sets the CPU up to run it as after a
// SYS from BASIC. The start address is the SYS address of a BASIC stub at
// $0801, else start when it is not zero, else the load address.
func (m *Machine) LoadPRG(prg []byte, start uint16) (uint16, error) {
	if len(prg) < 3 {
		return 0, ErrNotPRG
	}
	load := int(prg[0]) | int(prg[1])<<8
	data := prg[2:]
	if load+len(data) > 0x10000 {
		return 0, fmt.Errorf("%w: it does not fit in memory", ErrNotPRG)
	}
	copy(m.RAM[load:], data)
	pc := start
	if pc == 0 {
		if sys, ok := basicSYS(m.RAM[:], load); ok {
			pc = sys
		} else {
			pc = uint16(load)
		}
	}
	c := m.CPU
	c.A, c.X, c.Y, c.SP = 0, 0, 0, 0xF6
	c.P = 0x20 // interrupts enabled
	c.PC = pc
	ret := returnAddr - 1
	m.RAM[0x0100+0xF7] = byte(ret)
	m.RAM[0x0100+0xF8] = byte(ret >> 8)
	return pc, nil
}

// basicSYS reads the address of a "SYS n" in the first line of a BASIC program
// at load (only $0801 is a BASIC start).
func basicSYS(ram []byte, load int) (uint16, bool) {
	if load != 0x0801 {
		return 0, false
	}
	p := 0x0801 + 4 // after the link and the line number
	for p < 0x0801+64 && ram[p] != 0 {
		if ram[p] == 0x9E { // SYS
			p++
			for ram[p] == ' ' {
				p++
			}
			n, digits := 0, 0
			for ram[p] >= '0' && ram[p] <= '9' && digits < 6 {
				n = n*10 + int(ram[p]-'0')
				p++
				digits++
			}
			if digits > 0 && n < 0x10000 {
				return uint16(n), true
			}
			return 0, false
		}
		p++
	}
	return 0, false
}

// The stub KERNAL: the same entry points as the real ROM's IRQ chain, so a
// program that sets $0314 or $FFFE works. The routines are shorter than the
// real ones (no keyboard scan, no cursor).
const (
	kernalIRQEntry = 0xFF48
	kernalIRQAck   = 0xEA31
	kernalIRQExit  = 0xEA81
	kernalNMIEntry = 0xFE43
	kernalNMIAck   = 0xFE47
	kernalNMIExit  = 0xFEBC
	kernalBRKVec   = 0xFE66
)

func (m *Machine) installKernal() {
	for i := range m.kernal {
		m.kernal[i] = 0x60 // RTS
	}
	put := func(addr uint16, code ...byte) { copy(m.kernal[addr-0xE000:], code) }
	// PHA TXA PHA TYA PHA TSX LDA $0104,X AND #$10 BEQ +3 JMP ($0316) JMP ($0314)
	put(kernalIRQEntry, 0x48, 0x8A, 0x48, 0x98, 0x48, 0xBA, 0xBD, 0x04, 0x01, 0x29, 0x10,
		0xF0, 0x03, 0x6C, 0x16, 0x03, 0x6C, 0x14, 0x03)
	put(kernalIRQAck, 0xAD, 0x0D, 0xDC, 0x4C, kernalIRQExit&0xFF, kernalIRQExit>>8) // LDA $DC0D, JMP exit
	put(kernalIRQExit, 0x68, 0xA8, 0x68, 0xAA, 0x68, 0x40)                          // PLA TAY PLA TAX PLA RTI
	put(kernalNMIEntry, 0x78, 0x6C, 0x18, 0x03)                                     // SEI, JMP ($0318)
	put(kernalNMIAck, 0x48, 0x8A, 0x48, 0x98, 0x48, 0xAD, 0x0D, 0xDD, 0x4C, kernalNMIExit&0xFF, kernalNMIExit>>8)
	put(kernalNMIExit, 0x68, 0xA8, 0x68, 0xAA, 0x68, 0x40)
	put(kernalBRKVec, 0x4C, kernalIRQExit&0xFF, kernalIRQExit>>8)
	put(returnAddr, 0xA5, 0xC6, 0xF0, 0xFC) // LDA $C6, BEQ back: the wait for a key
	put(0xFFFA, kernalNMIEntry&0xFF, kernalNMIEntry>>8, 0x00, 0xE0, kernalIRQEntry&0xFF, kernalIRQEntry>>8)
	copy(m.RAM[0x0314:], []byte{
		kernalIRQAck & 0xFF, kernalIRQAck >> 8,
		kernalBRKVec & 0xFF, kernalBRKVec >> 8,
		kernalNMIAck & 0xFF, kernalNMIAck >> 8,
	})
	// The hardware vectors also in the RAM under the ROM, for a program that
	// switches the KERNAL off and relies on them.
	copy(m.RAM[0xFFFA:], m.kernal[0x1FFA:])
}

// bank returns LORAM, HIRAM and CHAREN as the PLA sees them.
func (m *Machine) bank() byte { return (m.port&m.ddr | ^m.ddr) & 7 }

func (m *Machine) ioVisible() bool {
	b := m.bank()
	return b&3 != 0 && b&4 != 0
}

// advanceTo runs the chip and CIA up to cycle t.
func (m *Machine) advanceTo(t uint64) {
	for m.ticked < t {
		m.tickOne()
	}
}

func (m *Machine) tickOne() {
	cy := m.Chip.Tick()
	m.cia1.tick()
	m.ticked++
	m.last = cy
	m.irq[m.ticked&15] = cy.Has(FlagIRQ) || m.cia1.irq()
	if m.rec != nil && m.ticked >= m.rec.FirstCycle {
		if i := int(m.ticked - m.rec.FirstCycle); i < len(m.rec.Cycles) {
			m.rec.Cycles[i].VIC = cy
		}
	}
}

// slot returns the record of cycle t, or nil.
func (m *Machine) slot(t uint64) *CycleRec {
	if m.rec == nil || t < m.rec.FirstCycle {
		return nil
	}
	i := int(t - m.rec.FirstCycle)
	if i >= len(m.rec.Cycles) {
		return nil
	}
	return &m.rec.Cycles[i]
}

// Read implements m6502.Bus. A read in a cycle in which BA is low waits until
// the VIC lets go of the bus.
func (m *Machine) Read(addr uint16) byte {
	m.noteAccess(addr)
	t := m.CPU.Cycles
	m.advanceTo(t)
	for m.last.BALow {
		if s := m.slot(t); s != nil {
			s.CPU, s.Instr, s.Addr = CPUStalled, m.cur, addr
		}
		m.Stalls++
		if m.cur >= 0 && m.rec != nil {
			m.rec.Instrs[m.cur].Stalled++
		}
		t++
		m.CPU.Cycles = t
		m.advanceTo(t)
	}
	v := m.readMem(addr)
	if s := m.slot(t); s != nil {
		s.CPU, s.Instr, s.Addr, s.Data = CPURead, m.cur, addr, v
	}
	return v
}

// Write implements m6502.Bus.
func (m *Machine) Write(addr uint16, v byte) {
	m.noteAccess(addr)
	t := m.CPU.Cycles
	m.advanceTo(t)
	if m.last.AECLow {
		m.WriteInAEC++
	}
	if s := m.slot(t); s != nil {
		s.CPU, s.Instr, s.Addr, s.Data = CPUWrite, m.cur, addr, v
	}
	m.writeMem(addr, v, t)
}

// noteAccess tells the first two bus accesses of an instruction apart: an IRQ
// entry reads the same address twice (the 6502 core's interrupt sequence),
// every instruction reads the next one.
func (m *Machine) noteAccess(addr uint16) {
	switch m.accessN {
	case 0:
		m.firstAddr = int32(addr)
	case 1:
		if int32(addr) == m.firstAddr && m.rec != nil && m.cur >= 0 {
			m.rec.Instrs[m.cur].Interrupt = true
		}
	}
	m.accessN++
}

func (m *Machine) readMem(addr uint16) byte {
	switch {
	case addr == 0:
		return m.ddr
	case addr == 1:
		return m.port&m.ddr | ^m.ddr&0x37
	case addr >= 0xD000 && addr < 0xE000 && m.ioVisible():
		return m.readIO(addr)
	case addr >= 0xD000 && addr < 0xE000 && m.bank()&3 != 0:
		return 0 // the character ROM is not shipped
	case addr >= 0xE000 && m.bank()&2 != 0:
		return m.kernal[addr-0xE000]
	}
	return m.RAM[addr]
}

func (m *Machine) writeMem(addr uint16, v byte, t uint64) {
	switch {
	case addr == 0:
		m.ddr = v
		m.RAM[0] = v
	case addr == 1:
		m.port = v
		m.RAM[1] = v
	case addr >= 0xD000 && addr < 0xE000 && m.ioVisible():
		m.writeIO(addr, v, t)
	default:
		m.RAM[addr] = v
	}
}

func (m *Machine) readIO(addr uint16) byte {
	switch {
	case addr < 0xD400:
		return m.Chip.Read(int(addr & 0x3F))
	case addr < 0xD800:
		return 0
	case addr < 0xDC00:
		return m.colorRAM[addr-0xD800] | 0xF0
	case addr < 0xDD00:
		return m.cia1.read(byte(addr))
	}
	return m.io[addr-0xD000]
}

func (m *Machine) writeIO(addr uint16, v byte, t uint64) {
	switch {
	case addr < 0xD400:
		reg := int(addr & 0x3F)
		if m.rec != nil && reg < 0x2F && t >= m.rec.FirstCycle && t < m.rec.FirstCycle+uint64(len(m.rec.Cycles)) {
			m.rec.Writes = append(m.rec.Writes, RegAccess{
				Cycle: t, Line: m.last.Line, X: m.last.X, Reg: uint8(reg), Value: v, Instr: m.cur,
			})
		}
		m.Chip.Write(reg, v)
	case addr < 0xD800:
		m.io[addr-0xD000] = v
	case addr < 0xDC00:
		m.colorRAM[addr-0xD800] = v & 0x0F
	case addr < 0xDD00:
		m.cia1.write(byte(addr), v)
	default:
		m.io[addr-0xD000] = v
	}
}

// Step runs one instruction (or the interrupt sequence) and returns the cycles
// it took including the cycles it waited for the VIC.
func (m *Machine) Step() int {
	c := m.CPU
	// The 6510 polls the IRQ line in the second last cycle of the previous
	// instruction (one cycle earlier after a taken branch that stays in its
	// page).
	poll := c.Cycles
	if c.BranchEarly {
		poll = c.BranchPoll
	}
	c.IRQ = poll > 1 && m.lineAt(poll-1)
	start := c.Cycles + 1
	pc := c.PC
	if m.rec != nil && start+recMargin >= m.rec.FirstCycle && start < m.rec.FirstCycle+uint64(len(m.rec.Cycles)) {
		m.cur = int32(len(m.rec.Instrs))
		m.rec.Instrs = append(m.rec.Instrs, InstrRec{PC: pc, Start: start})
	}
	m.accessN = 0
	n := c.Step()
	if c.Jammed && n == 0 {
		c.Cycles++ // time goes on
	}
	m.advanceTo(c.Cycles)
	if m.rec != nil && m.cur >= 0 {
		r := &m.rec.Instrs[m.cur]
		r.End = c.Cycles
		if r.Interrupt {
			r.Opcode = 0
		} else {
			r.Opcode = m.peek(pc)
		}
	}
	m.cur = -1
	return int(c.Cycles - start + 1)
}

// peek reads memory without side effects as the CPU sees it.
func (m *Machine) peek(addr uint16) byte {
	if addr >= 0xD000 && addr < 0xE000 && m.ioVisible() {
		return 0
	}
	if addr >= 0xE000 && m.bank()&2 != 0 {
		return m.kernal[addr-0xE000]
	}
	return m.RAM[addr]
}

// lineAt returns the level of the IRQ line in cycle k (false when it is not in
// the last 16 cycles).
func (m *Machine) lineAt(k uint64) bool {
	if k > m.ticked || m.ticked-k >= 16 {
		return false
	}
	return m.irq[k&15]
}

// ErrCycleLimit is returned when a run was cut at the instruction limit.
var ErrCycleLimit = errors.New("vicii: the run reached its limit")

// RunTo runs instructions until the CPU has passed cycle end, or the context
// is done. The chip is run to end, so the recording is complete.
func (m *Machine) RunTo(ctx context.Context, end uint64) error {
	for i := 0; m.CPU.Cycles < end; i++ {
		if i&0xFFF == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		m.Step()
	}
	m.advanceTo(end)
	return nil
}

// RunFrames runs the machine through the last recorded frame.
func (m *Machine) RunFrames(ctx context.Context) error {
	f := uint64(m.Chip.Timing().CyclesPerFrame())
	end := uint64(m.opt.RecordFrom+m.opt.RecordFrames) * f
	if m.opt.RecordFrames == 0 {
		return errors.New("vicii: no frames to run")
	}
	return m.RunTo(ctx, end)
}
