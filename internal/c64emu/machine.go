// Package c64emu is the built-in C64 emulator: a PAL C64 (6569 VIC-II) or an
// NTSC one (6567R8), fast enough to run beside the IDE and accurate enough for
// typical programs. It
// boots the user's own KERNAL and BASIC ROMs (never shipped, see roms.go),
// runs the cycle-exact 6510 core of internal/m6502 against the VIC-II bus
// timing model of internal/vicii (badlines and sprite DMA stall the CPU, the
// raster interrupt comes at its cycle), and has the two CIAs, the processor
// port and PLA banking, colour RAM, a keyboard matrix and joysticks, the SID
// through an interface (Audio) and the pixel output through another (Video).
//
// Device 8 is a virtual drive (drive.go): the KERNAL LOAD and SAVE routines
// are trapped and served from a folder or a disk image. There is no 1541
// emulation, so fast loaders and custom drive code do not work; VICE is the
// choice for that. See docs/emulator.md.
//
// A Machine is not safe for concurrent use. It runs only when the caller
// calls RunFrame or RunCycles; it has no goroutine or timer of its own.
package c64emu

import (
	"errors"

	"pagezero/internal/m6502"
	"pagezero/internal/vicii"
)

// PAL timing (the default machine). An NTSC machine has the timing of
// vicii.TimingFor(vicii.NTSC): 65 cycles on 263 lines at 1022727 Hz; see
// Machine.Timing.
const (
	CyclesPerLine  = 63
	LinesPerFrame  = 312
	CyclesPerFrame = CyclesPerLine * LinesPerFrame
	ClockHz        = 985248
	resetCycles    = 6 // the CPU's reset sequence before the first fetch
)

// mainsHz is the mains frequency that clocks the CIAs' TOD: 50 Hz where PAL
// machines were sold, 60 Hz for NTSC.
func mainsHz(v vicii.Variant) uint64 {
	if v == vicii.NTSC {
		return 60
	}
	return 50
}

// StandardSetter is implemented by a Video or an Audio that follows the
// machine's video standard: the machine calls SetStandard when a Reset
// switches it (see Machine.SetStandard), before the Audio's Reset.
type StandardSetter interface {
	SetStandard(t vicii.Timing)
}

// VideoBus is what the video output reads: VICRead takes a 14-bit address in
// the current VIC bank (the character ROM shows at $1000-$1FFF in banks 0
// and 2), ColorRead a 10-bit colour RAM address (4 bits of data).
type VideoBus interface {
	VICRead(addr uint16) byte
	ColorRead(addr uint16) byte
}

// Video draws the frame. Step is called once per cycle, after the VIC timing
// model has run the cycle, with the register file as written by the CPU.
// Collisions returns the sprite-sprite and sprite-background collision bits
// found since its last call; the machine latches them into $D01E/$D01F and
// sets the interrupt flags.
type Video interface {
	Step(c vicii.Cycle, regs *[0x40]byte, bus VideoBus)
	Collisions() (spriteSprite, spriteBackground byte)
}

// Audio is the SID. Write gets a register write (reg 0-31) at its CPU cycle,
// Read is asked for $1B (OSC3) and $1C (ENV3) only, Sync is called at the end
// of every frame so the chip can run up to that cycle. Cycles only grow.
type Audio interface {
	Write(cycle uint64, reg, v byte)
	Read(cycle uint64, reg byte) byte
	Sync(cycle uint64)
	// Reset puts the chip in its power-on state (a machine Reset).
	Reset()
}

// Config of a machine.
type Config struct {
	// ROMs are the KERNAL, BASIC and character ROM images (required).
	ROMs *ROMSet
	// Video and Audio are optional.
	Video Video
	Audio Audio
	// Standard is the VIC-II: vicii.PAL (the zero value, a 6569) or
	// vicii.NTSC (a 6567R8).
	Standard vicii.Variant
}

// StopReason says why RunFrame or RunCycles returned.
type StopReason uint8

const (
	// StopNone: the frame or the cycles were run.
	StopNone StopReason = iota
	// StopExec: the execution hook asked to stop before an instruction.
	StopExec
	// StopAccess: the memory hook asked to stop; the instruction that made
	// the access has completed.
	StopAccess
	// StopJam: the CPU executed a JAM opcode; only Reset helps.
	StopJam
)

func (r StopReason) String() string {
	switch r {
	case StopExec:
		return "exec"
	case StopAccess:
		return "access"
	case StopJam:
		return "jam"
	}
	return "none"
}

// Memory configurations of a 4 KB block for CPU reads.
const (
	mRAM uint8 = iota
	mZero
	mBasic
	mKernal
	mChar
	mIO
)

// Machine is a PAL or an NTSC C64.
type Machine struct {
	cpu *m6502.CPU
	vic *vicii.Chip

	timing vicii.Timing  // the VIC's timing
	cpf    uint64        // cycles per frame
	want   vicii.Variant // the standard the next Reset switches to

	cia1, cia2 cia

	ram     [0x10000]byte
	color   [0x400]byte
	kernal  [0x2000]byte
	basic   [0x2000]byte
	chargen [0x1000]byte

	ddr, port byte
	rmap      [16]uint8
	vreg      [0x40]byte // the VIC registers as written
	vicBase   uint16     // the VIC bank from CIA 2
	talking   talkState  // who TALK addressed (see kernalTalk)
	talkChan  byte
	talkBuf   []byte
	talkPos   int
	colFlags  byte // $D019 bits 1 and 2 (collisions)
	colSS     byte // $D01E latch
	colSB     byte // $D01F latch
	sidLast   byte

	video Video
	audio Audio

	ticked  uint64      // the last cycle the chips have been run to
	last    vicii.Cycle // the VIC's state in cycle ticked
	irqRing [16]bool    // IRQ line level in cycle k at k&15
	nmiLine bool        // NMI input active (CIA 2 or RESTORE)
	nmiEdge bool        // an edge the CPU has not taken
	nmiAt   uint64      // its cycle
	restore uint8       // cycles RESTORE holds the NMI line
	base    uint64      // cycle of the last reset
	todK    uint64      // TOD pulses since the reset
	todNext uint64      // cycle of the next TOD pulse
	keys    [8]byte     // pressed keys: row (CIA 1 port A bit) to column bits (port B)
	joy     [2]byte     // joystick 1 and 2, active bits
	typeBuf []byte      // PETSCII waiting for the keyboard buffer
	typeArr [64]byte    // backing store of typeBuf
	stopReq bool        // the access hook asked to stop
	skipSet bool        // do not call the exec hook at skipPC once
	skipPC  uint16      // the instruction the exec hook stopped at
	traps   trapState   // KERNAL traps (traps.go)
	drive   Drive       // device 8 (drive.go)
	auto    *autostart  // pending autostart
	romInfo [3]ROMInfo

	entered     Interrupt // the interrupt sequence run just before the instruction OnExec is asked about
	enteredFrom uint16    // where the interrupted code resumes
	intrNext    Interrupt // the sequence the last Step ran, for the next OnExec call
	intrFrom    uint16

	// OnExec is called before each instruction (not before an interrupt
	// sequence) with its address; returning true stops the run before it.
	// The next run executes that instruction without asking again.
	OnExec func(pc uint16) bool
	// OnAccess is called for every memory access of the CPU, dummy accesses
	// included, after it is made; returning true stops the run when the
	// instruction is complete.
	OnAccess func(addr uint16, v byte, write bool) bool

	lprof *LineProfile // the BASIC line profile that runs (lineprof.go), or nil
}

// ErrNoROMs is returned by New without valid ROM images.
var ErrNoROMs = errors.New("c64emu: the KERNAL, BASIC and character ROM images are needed")

// New makes a machine and resets it.
func New(cfg Config) (*Machine, error) {
	if err := cfg.ROMs.valid(); err != nil {
		return nil, errors.Join(ErrNoROMs, err)
	}
	v := cfg.Standard
	if v != vicii.NTSC {
		v = vicii.PAL
	}
	m := &Machine{video: cfg.Video, audio: cfg.Audio, want: v}
	m.setChip(v)
	copy(m.kernal[:], cfg.ROMs.Kernal)
	copy(m.basic[:], cfg.ROMs.Basic)
	copy(m.chargen[:], cfg.ROMs.Chargen)
	m.romInfo = cfg.ROMs.Info
	m.cpu = m6502.New((*cpuBus)(m))
	m.drive.Device = 8
	m.traps.check(m.kernal[:], cfg.ROMs.Info[kindKernal])
	m.Reset()
	return m, nil
}

// setChip makes the VIC of a standard.
func (m *Machine) setChip(v vicii.Variant) {
	m.vic = vicii.NewChip(v)
	m.timing = m.vic.Timing()
	m.cpf = uint64(m.timing.CyclesPerFrame())
}

// Timing returns the timing of the machine's VIC-II (cycles per line, lines
// per frame, the processor clock).
func (m *Machine) Timing() vicii.Timing { return m.timing }

// SetStandard chooses the VIC-II (vicii.PAL or vicii.NTSC) the machine has
// after its next Reset: like a real C64, the chip cannot change while the
// machine is on. The Video and the Audio are told at that Reset when they
// implement StandardSetter.
func (m *Machine) SetStandard(v vicii.Variant) {
	if v != vicii.NTSC {
		v = vicii.PAL
	}
	m.want = v
}

// PendingStandard is the standard the next Reset gives the machine.
func (m *Machine) PendingStandard() vicii.Variant { return m.want }

// Reset is a hard reset (power cycle): RAM gets the power-on pattern, the
// chips their power-on state and the CPU starts at the KERNAL's reset vector.
// The cycle counter keeps counting. The ROMs, the mounted drive and the hooks
// stay; a pending autostart and typed text are dropped. A standard chosen with
// SetStandard takes effect here.
func (m *Machine) Reset() {
	if m.want != m.timing.Variant {
		m.setChip(m.want)
		if v, ok := m.video.(StandardSetter); ok {
			v.SetStandard(m.timing)
		}
		if a, ok := m.audio.(StandardSetter); ok {
			a.SetStandard(m.timing)
		}
	}
	for i := range m.ram {
		if i&0x40 != 0 {
			m.ram[i] = 0xFF
		} else {
			m.ram[i] = 0
		}
	}
	m.color = [0x400]byte{}
	m.ddr, m.port = 0, 0
	m.updateMap()
	m.vic.Reset()
	m.cia1.reset()
	m.cia2.reset()
	m.vreg = [0x40]byte{}
	m.updateVICBank()
	m.colFlags, m.colSS, m.colSB, m.sidLast = 0, 0, 0, 0
	m.irqRing = [16]bool{}
	m.nmiLine, m.nmiEdge, m.restore = false, false, 0
	m.keys, m.joy = [8]byte{}, [2]byte{}
	m.typeBuf = m.typeArr[:0]
	m.stopReq, m.skipSet = false, false
	m.entered, m.intrNext = IntNone, IntNone
	m.auto = nil
	m.talking, m.talkBuf = talkNone, nil
	m.base = m.cpu.Cycles
	m.ticked = m.base
	m.last = vicii.Cycle{}
	m.todK = 0
	m.todNext = m.todAt(1)
	if m.audio != nil {
		m.audio.Reset()
	}
	m.cpu.Reset()
	m.cpu.Cycles = m.base + resetCycles
}

// todAt is the cycle of TOD pulse k after the reset.
func (m *Machine) todAt(k uint64) uint64 {
	hz := mainsHz(m.timing.Variant)
	return m.base + (k*uint64(m.timing.ClockHz)+hz-1)/hz
}

// Cycles returns the CPU cycle counter. It never goes back, not even at a
// reset.
func (m *Machine) Cycles() uint64 { return m.cpu.Cycles }

// Frame returns the number of frames completed since the last reset.
func (m *Machine) Frame() uint64 { return (m.ticked - m.base) / m.cpf }

// Position returns the raster line and the cycle in it (1-based) of the
// last cycle the VIC has run.
func (m *Machine) Position() (line, cycle int) { return m.vic.Position() }

// Jammed reports whether the CPU is stopped by a JAM opcode.
func (m *Machine) Jammed() bool { return m.cpu.Jammed }

// ROMInfo returns what is known about the ROM images.
func (m *Machine) ROMInfo() [3]ROMInfo { return m.romInfo }

// cpuBus is the machine as the CPU's bus.
type cpuBus Machine

func (b *cpuBus) Read(addr uint16) byte     { return (*Machine)(b).cpuRead(addr) }
func (b *cpuBus) Write(addr uint16, v byte) { (*Machine)(b).cpuWrite(addr, v) }

// videoBus is the machine as the video output's bus.
type videoBus Machine

func (b *videoBus) VICRead(addr uint16) byte {
	m := (*Machine)(b)
	addr &= 0x3FFF
	if addr&0x3000 == 0x1000 && m.vicBase&0x4000 == 0 {
		return m.chargen[addr&0x0FFF]
	}
	return m.ram[m.vicBase|addr]
}

func (b *videoBus) ColorRead(addr uint16) byte { return (*Machine)(b).color[addr&0x3FF] }

// VideoBus returns the machine's bus as the video output sees it.
func (m *Machine) VideoBus() VideoBus { return (*videoBus)(m) }

// VICRegisters returns the VIC registers as the CPU wrote them.
func (m *Machine) VICRegisters() *[0x40]byte { return &m.vreg }

// tick runs the chips one cycle.
func (m *Machine) tick() {
	cy := m.vic.Tick()
	m.ticked++
	m.last = cy
	m.cia1.tick()
	m.cia2.tick()
	if m.ticked >= m.todNext {
		m.todK++
		m.todNext = m.todAt(m.todK + 1)
		m.cia1.todPulse()
		m.cia2.todPulse()
	}
	if m.video != nil {
		m.video.Step(cy, &m.vreg, (*videoBus)(m))
		// Polled every cycle, after the pixels of that cycle, so a collision
		// interrupt comes when the pixels meet and not a line later.
		m.pollCollisions()
	}
	irq := cy.Flags&vicii.FlagIRQ != 0 || m.cia1.line
	if m.colFlags != 0 && m.colFlags&m.vic.Reg(vicii.RegIRQMask)&6 != 0 {
		irq = true
	}
	m.irqRing[m.ticked&15] = irq
	nmi := m.cia2.line || m.restore > 0
	if m.restore > 0 {
		m.restore--
	}
	if nmi && !m.nmiLine {
		m.nmiEdge, m.nmiAt = true, m.ticked
	}
	m.nmiLine = nmi
}

// advanceTo runs the chips up to cycle t.
func (m *Machine) advanceTo(t uint64) {
	for m.ticked < t {
		m.tick()
	}
}

func (m *Machine) cpuRead(addr uint16) byte {
	t := m.cpu.Cycles
	for m.ticked < t {
		m.tick()
	}
	// The CPU waits while BA is low.
	for m.last.BALow {
		t++
		m.tick()
	}
	m.cpu.Cycles = t
	v := m.read(addr)
	if m.OnAccess != nil && m.OnAccess(addr, v, false) {
		m.stopReq = true
	}
	return v
}

func (m *Machine) cpuWrite(addr uint16, v byte) {
	t := m.cpu.Cycles
	for m.ticked < t {
		m.tick()
	}
	m.write(addr, v)
	if m.OnAccess != nil && m.OnAccess(addr, v, true) {
		m.stopReq = true
	}
}

// pollLines sets the CPU's interrupt inputs at an instruction boundary: the
// 6510 polls in the second last cycle of an instruction (one cycle earlier
// after a taken branch that stays in its page).
func (m *Machine) pollLines() {
	c := m.cpu
	poll := c.Cycles
	if c.BranchEarly {
		poll = c.BranchPoll
	}
	if poll == 0 {
		c.IRQ = false
		return
	}
	k := poll - 1
	c.IRQ = k <= m.ticked && m.ticked-k < 16 && m.irqRing[k&15]
	if m.nmiEdge && m.nmiAt <= k {
		m.nmiEdge = false
		c.TriggerNMI()
	}
}

// frameEnd is the last cycle of the frame being run.
func (m *Machine) frameEnd() uint64 {
	n := (m.ticked - m.base) / m.cpf
	return m.base + (n+1)*m.cpf
}

// RunFrame runs to the end of the current frame (a PAL frame is 19656
// cycles, an NTSC frame 17095). A hook can stop it earlier; the next call goes on to the same
// frame end.
func (m *Machine) RunFrame() StopReason {
	end := m.frameEnd()
	if r := m.run(end); r != StopNone {
		return r
	}
	m.advanceTo(end)
	m.endFrame(end)
	return StopNone
}

// RunCycles runs at least n cycles (the last instruction is completed).
func (m *Machine) RunCycles(n int) StopReason {
	if n <= 0 {
		return StopNone
	}
	end := m.cpu.Cycles + uint64(n)
	for {
		fe := m.frameEnd()
		if fe > end {
			return m.run(end)
		}
		if r := m.run(fe); r != StopNone {
			return r
		}
		m.advanceTo(fe)
		m.endFrame(fe)
	}
}

// endFrame is the work done once per frame.
func (m *Machine) endFrame(end uint64) {
	if m.audio != nil {
		m.audio.Sync(end)
	}
	m.feedKeyboard()
	if m.auto != nil {
		m.autoFallback()
	}
}

// trapCycles is what a served KERNAL trap costs: the 6 cycles of an RTS.
const trapCycles = 6

// run executes instructions until the CPU reaches cycle end.
func (m *Machine) run(end uint64) StopReason {
	c := m.cpu
	for c.Cycles < end {
		if c.Jammed {
			c.Cycles = end
			m.advanceTo(end)
			return StopJam
		}
		m.pollLines()
		stepPC, before := -1, c.Cycles
		if !c.InterruptDue() {
			pc := c.PC
			stepPC = int(pc)
			if m.OnExec != nil {
				m.entered, m.enteredFrom = m.intrNext, m.intrFrom
				m.intrNext = IntNone
				if m.skipSet && pc == m.skipPC {
					m.skipSet = false
				} else if m.OnExec(pc) {
					m.skipSet, m.skipPC = true, pc
					m.intrNext, m.intrFrom = m.entered, m.enteredFrom // asked again on the next run
					m.entered = IntNone
					return StopExec
				}
				m.entered = IntNone
			}
			// The hook is asked first, so a breakpoint on a trapped entry
			// stops there as on a real CPU. A trap that served the call
			// counts as one instruction that takes the cycles of the RTS
			// (the work itself takes no time): a single step over it
			// stops at the return address.
			if pc >= 0xE000 && m.rmap[0xE] == mKernal && m.trap(pc) {
				c.Cycles += trapCycles
				if p := m.lprof; p != nil {
					m.lineTick(p, int(pc), c.Cycles-before)
				}
				if m.stopReq { // a watchpoint on memory the LOAD wrote
					m.stopReq = false
					m.advanceTo(c.Cycles)
					return StopAccess
				}
				continue
			}
		} else if m.OnExec != nil {
			m.intrNext, m.intrFrom = IntIRQ, c.PC
			if c.NMIPending() {
				m.intrNext = IntNMI
			}
		}
		c.Step()
		if p := m.lprof; p != nil {
			m.lineTick(p, stepPC, c.Cycles-before)
		}
		if m.stopReq {
			m.stopReq = false
			m.advanceTo(c.Cycles)
			return StopAccess
		}
	}
	m.advanceTo(c.Cycles)
	return StopNone
}

// Registers is the CPU state.
type Registers struct {
	A, X, Y, SP, P byte
	PC             uint16
}

// Registers returns the CPU registers.
func (m *Machine) Registers() Registers {
	c := m.cpu
	return Registers{A: c.A, X: c.X, Y: c.Y, SP: c.SP, P: byte(c.P) | 0x20, PC: c.PC}
}

// SetRegisters sets the CPU registers.
func (m *Machine) SetRegisters(r Registers) {
	c := m.cpu
	c.A, c.X, c.Y, c.SP, c.P, c.PC = r.A, r.X, r.Y, r.SP, m6502.Flags(r.P), r.PC
	m.skipSet = false
}

// Restore presses RESTORE: a short pulse on the NMI line (it makes no edge
// while CIA 2 holds the line).
func (m *Machine) Restore() { m.restore = 2 }
