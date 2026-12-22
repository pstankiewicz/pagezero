package m6502

// This file is the CPU core: an NMOS 6502/6510 that runs all 256 opcodes,
// documented and undocumented, and counts cycles on the bus. Every cycle of
// an instruction is one bus access (the real chip also touches the bus in the
// cycles that do no useful work: the dummy reads of indexed and implied
// instructions, the dummy write of a read-modify-write), so a device on the
// bus sees a write at the right cycle of the instruction. The cycle counts
// match the table in opcodes.go; a test checks every opcode against it.
//
// Not modelled: the exact cycle at which an interrupt line is sampled (it is
// looked at between instructions, with the one-instruction delay of CLI, SEI
// and PLP), the VIC holding the bus (a Bus implementation can model that by
// advancing Cycles inside Read, as internal/sid/vic.go does), and the analog
// behaviour of the unstable opcodes (measured on x64sc: LXA ORs $EE into A, ANE
// $EF; the stores SHA, SHX, SHY and TAS and LAS agree with it, see
// internal/sid/unstable_probe_test.go).

// Bus is the memory the CPU sees. Read may have side effects (I/O); the CPU
// calls it for dummy reads too, as the hardware does.
type Bus interface {
	Read(addr uint16) byte
	Write(addr uint16, v byte)
}

// Vectors of the 6502.
const (
	VectorNMI   = 0xFFFA
	VectorReset = 0xFFFC
	VectorIRQ   = 0xFFFE
)

// operation is the work of an opcode, decoded from its mnemonic once.
type operation uint8

const (
	opInvalid operation = iota
	opADC
	opAND
	opASL
	opBCC
	opBCS
	opBEQ
	opBIT
	opBMI
	opBNE
	opBPL
	opBRK
	opBVC
	opBVS
	opCLC
	opCLD
	opCLI
	opCLV
	opCMP
	opCPX
	opCPY
	opDEC
	opDEX
	opDEY
	opEOR
	opINC
	opINX
	opINY
	opJMP
	opJSR
	opLDA
	opLDX
	opLDY
	opLSR
	opNOP
	opORA
	opPHA
	opPHP
	opPLA
	opPLP
	opROL
	opROR
	opRTI
	opRTS
	opSBC
	opSEC
	opSED
	opSEI
	opSTA
	opSTX
	opSTY
	opTAX
	opTAY
	opTSX
	opTXA
	opTXS
	opTYA
	// Undocumented.
	opSLO
	opRLA
	opSRE
	opRRA
	opSAX
	opLAX
	opDCP
	opISC
	opANC
	opALR
	opARR
	opANE
	opLXA
	opSBX
	opLAS
	opTAS
	opSHA
	opSHX
	opSHY
	opJAM
)

var operationByName = map[string]operation{
	"ADC": opADC, "AND": opAND, "ASL": opASL, "BCC": opBCC, "BCS": opBCS,
	"BEQ": opBEQ, "BIT": opBIT, "BMI": opBMI, "BNE": opBNE, "BPL": opBPL,
	"BRK": opBRK, "BVC": opBVC, "BVS": opBVS, "CLC": opCLC, "CLD": opCLD,
	"CLI": opCLI, "CLV": opCLV, "CMP": opCMP, "CPX": opCPX, "CPY": opCPY,
	"DEC": opDEC, "DEX": opDEX, "DEY": opDEY, "EOR": opEOR, "INC": opINC,
	"INX": opINX, "INY": opINY, "JMP": opJMP, "JSR": opJSR, "LDA": opLDA,
	"LDX": opLDX, "LDY": opLDY, "LSR": opLSR, "NOP": opNOP, "ORA": opORA,
	"PHA": opPHA, "PHP": opPHP, "PLA": opPLA, "PLP": opPLP, "ROL": opROL,
	"ROR": opROR, "RTI": opRTI, "RTS": opRTS, "SBC": opSBC, "SEC": opSEC,
	"SED": opSED, "SEI": opSEI, "STA": opSTA, "STX": opSTX, "STY": opSTY,
	"TAX": opTAX, "TAY": opTAY, "TSX": opTSX, "TXA": opTXA, "TXS": opTXS,
	"TYA": opTYA,
	"SLO": opSLO, "RLA": opRLA, "SRE": opSRE, "RRA": opRRA, "SAX": opSAX,
	"LAX": opLAX, "DCP": opDCP, "ISC": opISC, "ANC": opANC, "ALR": opALR,
	"ARR": opARR, "ANE": opANE, "LXA": opLXA, "SBX": opSBX, "LAS": opLAS,
	"TAS": opTAS, "SHA": opSHA, "SHX": opSHX, "SHY": opSHY, "JAM": opJAM,
}

// access says how an instruction uses its memory operand.
type access uint8

const (
	accNone  access = iota // no memory operand (or a jump target)
	accRead                // reads it
	accWrite               // writes it
	accRMW                 // reads, writes the old value back, writes the new one
)

type decoded struct {
	op   operation
	mode Mode
	acc  access
}

var decodeTable [256]decoded

// buildDecodeTable fills decodeTable from Opcodes; the init function of
// opcodes.go calls it after the matrix is parsed.
func buildDecodeTable() {
	for code, o := range Opcodes {
		op, ok := operationByName[o.Mnemonic]
		if !ok {
			panic("m6502: no operation for " + o.Mnemonic)
		}
		d := decoded{op: op, mode: o.Mode}
		switch op {
		case opLDA, opLDX, opLDY, opADC, opSBC, opAND, opORA, opEOR, opCMP, opCPX, opCPY,
			opBIT, opLAX, opLAS, opNOP, opANC, opALR, opARR, opANE, opLXA, opSBX:
			if o.Mode != Implied && o.Mode != Accumulator {
				d.acc = accRead
			}
		case opSTA, opSTX, opSTY, opSAX, opSHA, opSHX, opSHY, opTAS:
			d.acc = accWrite
		case opASL, opLSR, opROL, opROR, opINC, opDEC, opSLO, opRLA, opSRE, opRRA, opDCP, opISC:
			if o.Mode != Accumulator {
				d.acc = accRMW
			}
		}
		decodeTable[code] = d
	}
}

// CPU is the processor. The zero value is not usable: set Bus and call Reset
// or set the registers directly.
type CPU struct {
	A, X, Y, SP byte
	PC          uint16
	P           Flags // status; bit 5 reads as set, B only exists on the stack

	// Cycles counts bus cycles since the CPU was created. It is advanced
	// before each bus access, so a device that reads it from inside Read or
	// Write sees the number of the cycle in which the access happens.
	Cycles uint64

	// IRQ is the level of the IRQ line (true: asserted). NMI latches an edge
	// when set to true through TriggerNMI.
	IRQ bool
	nmi bool

	// pollI is the I flag as the interrupt poll sees it at the next
	// instruction boundary (CLI, SEI and PLP take effect one instruction
	// late).
	pollI bool

	// baseHi and crossed describe the last indexed address: the high byte
	// before the index was added and whether the index crossed a page
	// (needed by the SHA, SHX, SHY and TAS family).
	baseHi  byte
	crossed bool

	// BranchEarly is set when the last instruction was a taken branch that
	// stayed in its page. The chip polls the interrupt lines one cycle earlier
	// in it (before its third cycle), so a line that goes active in its last
	// cycle is taken only after the next instruction. A host that models the
	// poll reads it at the instruction boundary.
	BranchEarly bool
	// BranchPoll is the cycle of that poll (before the branch's third cycle,
	// so before a stall of the bus in it: an interrupt that comes during
	// the stall is taken only after the next instruction).
	BranchPoll uint64

	// Jammed is set when a JAM opcode was executed; the CPU does nothing
	// more (Step returns 0 cycles) until Reset.
	Jammed bool
	// JamPC is the address of the JAM opcode.
	JamPC uint16

	Bus Bus
}

// New returns a CPU on the bus, not yet reset.
func New(bus Bus) *CPU { return &CPU{Bus: bus, SP: 0xFD, P: FlagI, pollI: true} }

// Reset puts the registers in the power-on state and loads PC from the reset
// vector. It does not count cycles for the reset sequence.
func (c *CPU) Reset() {
	c.A, c.X, c.Y, c.SP = 0, 0, 0, 0xFD
	c.P = FlagI
	c.pollI = true
	c.IRQ, c.nmi, c.Jammed = false, false, false
	c.PC = uint16(c.Bus.Read(VectorReset)) | uint16(c.Bus.Read(VectorReset+1))<<8
}

// Idle moves the cycle counter to t, as if the CPU had run instructions up to
// it that change no register and touch nothing (a host's JMP to itself): the
// interrupt poll after them sees the I flag as it is now, and the last
// instruction was no branch.
func (c *CPU) Idle(t uint64) {
	c.Cycles = t
	c.pollI = c.flag(FlagI)
	c.BranchEarly = false
}

// TriggerNMI records a falling edge of the NMI line; the CPU takes it at the
// next instruction boundary.
func (c *CPU) TriggerNMI() { c.nmi = true }

// NMIPending reports a recorded NMI edge that was not taken yet.
func (c *CPU) NMIPending() bool { return c.nmi }

// InterruptDue reports whether the next Step runs an interrupt sequence (an
// NMI edge was recorded, or the IRQ line is active and the interrupt poll
// sees the I flag clear) instead of the instruction at PC.
func (c *CPU) InterruptDue() bool { return !c.Jammed && (c.nmi || (c.IRQ && !c.pollI)) }

const flagU Flags = 1 << 5 // the unused bit that always reads as 1

func (c *CPU) rd(addr uint16) byte {
	c.Cycles++
	return c.Bus.Read(addr)
}

func (c *CPU) wr(addr uint16, v byte) {
	c.Cycles++
	c.Bus.Write(addr, v)
}

func (c *CPU) fetch() byte {
	v := c.rd(c.PC)
	c.PC++
	return v
}

func (c *CPU) push(v byte) {
	c.wr(0x0100|uint16(c.SP), v)
	c.SP--
}

func (c *CPU) pull() byte {
	c.SP++
	return c.rd(0x0100 | uint16(c.SP))
}

func (c *CPU) setNZ(v byte) {
	c.P &^= FlagN | FlagZ
	if v == 0 {
		c.P |= FlagZ
	}
	c.P |= Flags(v & 0x80)
}

func (c *CPU) flag(f Flags) bool { return c.P&f != 0 }

func (c *CPU) setFlag(f Flags, on bool) {
	if on {
		c.P |= f
	} else {
		c.P &^= f
	}
}

// interrupt runs the 7-cycle interrupt sequence through the vector.
func (c *CPU) interrupt(vector uint16, brk bool) {
	if brk {
		c.fetch() // the byte after BRK is read and skipped
	} else {
		c.rd(c.PC)
		c.rd(c.PC)
	}
	c.push(byte(c.PC >> 8))
	c.push(byte(c.PC))
	p := byte(c.P) | byte(flagU)
	if brk {
		p |= byte(FlagB)
	} else {
		p &^= byte(FlagB)
	}
	c.push(p)
	c.P |= FlagI
	lo := c.rd(vector)
	hi := c.rd(vector + 1)
	c.PC = uint16(lo) | uint16(hi)<<8
	c.pollI = true
}

// Step runs one instruction, or the interrupt sequence when an interrupt is
// pending, and returns the cycles it took. A jammed CPU returns 0.
func (c *CPU) Step() int {
	if c.Jammed {
		return 0
	}
	start := c.Cycles
	switch {
	case c.nmi:
		c.nmi = false
		c.interrupt(VectorNMI, false)
		return int(c.Cycles - start)
	case c.IRQ && !c.pollI:
		c.interrupt(VectorIRQ, false)
		return int(c.Cycles - start)
	}
	pc := c.PC
	c.BranchEarly = false
	code := c.fetch()
	d := decodeTable[code]
	iBefore := c.flag(FlagI)
	c.execute(pc, d)
	switch d.op {
	case opCLI, opSEI, opPLP:
		c.pollI = iBefore
	default:
		c.pollI = c.flag(FlagI)
	}
	return int(c.Cycles - start)
}

// operandAddress returns the effective address of a memory operand, doing the
// bus accesses of the addressing mode. For indexed modes it makes the dummy
// read of the page-crossing cycle when the instruction always has it (write
// and read-modify-write) or when the index crosses a page.
func (c *CPU) operandAddress(m Mode, acc access) uint16 {
	switch m {
	case Immediate:
		a := c.PC
		c.PC++
		return a
	case ZeroPage:
		return uint16(c.fetch())
	case ZeroPageX:
		b := c.fetch()
		c.rd(uint16(b))
		return uint16(b + c.X)
	case ZeroPageY:
		b := c.fetch()
		c.rd(uint16(b))
		return uint16(b + c.Y)
	case Absolute:
		lo := c.fetch()
		hi := c.fetch()
		return uint16(lo) | uint16(hi)<<8
	case AbsoluteX, AbsoluteY:
		idx := c.X
		if m == AbsoluteY {
			idx = c.Y
		}
		lo := c.fetch()
		hi := c.fetch()
		base := uint16(lo) | uint16(hi)<<8
		ea := base + uint16(idx)
		c.baseHi, c.crossed = hi, ea&0xFF00 != base&0xFF00
		if acc != accRead || c.crossed {
			c.rd(base&0xFF00 | ea&0x00FF) // the read before the carry is fixed
		}
		return ea
	case IndirectX:
		b := c.fetch()
		c.rd(uint16(b))
		p := b + c.X
		lo := c.rd(uint16(p))
		hi := c.rd(uint16(p + 1))
		return uint16(lo) | uint16(hi)<<8
	case IndirectY:
		b := c.fetch()
		lo := c.rd(uint16(b))
		hi := c.rd(uint16(b + 1))
		base := uint16(lo) | uint16(hi)<<8
		ea := base + uint16(c.Y)
		c.baseHi, c.crossed = byte(base>>8), ea&0xFF00 != base&0xFF00
		if acc != accRead || c.crossed {
			c.rd(base&0xFF00 | ea&0x00FF)
		}
		return ea
	}
	panic("m6502: operandAddress for a mode without a memory operand")
}

func (c *CPU) execute(pc uint16, d decoded) {
	op := d.op

	// Operations with no memory operand, jumps and stack work.
	switch op {
	case opBCC, opBCS, opBEQ, opBMI, opBNE, opBPL, opBVC, opBVS:
		c.branch(op)
		return
	case opBRK:
		c.interrupt(VectorIRQ, true)
		return
	case opJSR:
		lo := c.fetch()
		c.rd(0x0100 | uint16(c.SP))
		c.push(byte(c.PC >> 8))
		c.push(byte(c.PC))
		hi := c.fetch()
		c.PC = uint16(lo) | uint16(hi)<<8
		return
	case opRTS:
		c.rd(c.PC)
		c.rd(0x0100 | uint16(c.SP))
		lo := c.pull()
		hi := c.pull()
		c.PC = uint16(lo) | uint16(hi)<<8
		c.rd(c.PC)
		c.PC++
		return
	case opRTI:
		c.rd(c.PC)
		c.rd(0x0100 | uint16(c.SP))
		p := Flags(c.pull())
		c.P = p&^FlagB | flagU
		lo := c.pull()
		hi := c.pull()
		c.PC = uint16(lo) | uint16(hi)<<8
		return
	case opJMP:
		if d.mode == Absolute {
			lo := c.fetch()
			hi := c.fetch()
			c.PC = uint16(lo) | uint16(hi)<<8
			return
		}
		lo := c.fetch()
		hi := c.fetch()
		ptr := uint16(lo) | uint16(hi)<<8
		l := c.rd(ptr)
		h := c.rd(ptr&0xFF00 | (ptr+1)&0x00FF) // the page wrap bug of the NMOS 6502
		c.PC = uint16(l) | uint16(h)<<8
		return
	case opPHA:
		c.rd(c.PC)
		c.push(c.A)
		return
	case opPHP:
		c.rd(c.PC)
		c.push(byte(c.P | FlagB | flagU))
		return
	case opPLA:
		c.rd(c.PC)
		c.rd(0x0100 | uint16(c.SP))
		c.A = c.pull()
		c.setNZ(c.A)
		return
	case opPLP:
		c.rd(c.PC)
		c.rd(0x0100 | uint16(c.SP))
		c.P = Flags(c.pull())&^FlagB | flagU
		return
	case opJAM:
		c.Jammed = true
		c.JamPC = pc
		c.Cycles++ // the CPU stops here; count one cycle so time advances
		return
	}

	// Implied and accumulator operations: one dummy read of the next byte.
	if d.mode == Implied || d.mode == Accumulator {
		c.rd(c.PC)
		c.implied(op, d.mode)
		return
	}

	ea := c.operandAddress(d.mode, d.acc)
	switch d.acc {
	case accRead:
		c.readOp(op, c.rd(ea))
	case accWrite:
		c.writeOp(op, ea)
	case accRMW:
		v := c.rd(ea)
		c.wr(ea, v) // the old value is written back first
		c.wr(ea, c.rmwOp(op, v))
	}
}

func (c *CPU) branch(op operation) {
	var take bool
	switch op {
	case opBCC:
		take = !c.flag(FlagC)
	case opBCS:
		take = c.flag(FlagC)
	case opBEQ:
		take = c.flag(FlagZ)
	case opBNE:
		take = !c.flag(FlagZ)
	case opBMI:
		take = c.flag(FlagN)
	case opBPL:
		take = !c.flag(FlagN)
	case opBVC:
		take = !c.flag(FlagV)
	case opBVS:
		take = c.flag(FlagV)
	}
	off := int8(c.fetch())
	if !take {
		return
	}
	poll := c.Cycles
	c.rd(c.PC)
	target := uint16(int32(c.PC) + int32(off))
	if target&0xFF00 != c.PC&0xFF00 {
		c.rd(c.PC&0xFF00 | target&0x00FF)
	} else {
		c.BranchEarly = true
		c.BranchPoll = poll
	}
	c.PC = target
}

func (c *CPU) implied(op operation, m Mode) {
	switch op {
	case opASL, opLSR, opROL, opROR:
		c.A = c.shift(op, c.A)
	case opCLC:
		c.P &^= FlagC
	case opCLD:
		c.P &^= FlagD
	case opCLI:
		c.P &^= FlagI
	case opCLV:
		c.P &^= FlagV
	case opSEC:
		c.P |= FlagC
	case opSED:
		c.P |= FlagD
	case opSEI:
		c.P |= FlagI
	case opDEX:
		c.X--
		c.setNZ(c.X)
	case opDEY:
		c.Y--
		c.setNZ(c.Y)
	case opINX:
		c.X++
		c.setNZ(c.X)
	case opINY:
		c.Y++
		c.setNZ(c.Y)
	case opTAX:
		c.X = c.A
		c.setNZ(c.X)
	case opTAY:
		c.Y = c.A
		c.setNZ(c.Y)
	case opTSX:
		c.X = c.SP
		c.setNZ(c.X)
	case opTXA:
		c.A = c.X
		c.setNZ(c.A)
	case opTXS:
		c.SP = c.X
	case opTYA:
		c.A = c.Y
		c.setNZ(c.A)
	case opNOP:
	}
}

// shift does ASL, LSR, ROL and ROR on a value and sets N, Z and C.
func (c *CPU) shift(op operation, v byte) byte {
	carryIn := byte(0)
	if c.flag(FlagC) {
		carryIn = 1
	}
	var out byte
	switch op {
	case opASL:
		c.setFlag(FlagC, v&0x80 != 0)
		out = v << 1
	case opLSR:
		c.setFlag(FlagC, v&1 != 0)
		out = v >> 1
	case opROL:
		c.setFlag(FlagC, v&0x80 != 0)
		out = v<<1 | carryIn
	case opROR:
		c.setFlag(FlagC, v&1 != 0)
		out = v>>1 | carryIn<<7
	}
	c.setNZ(out)
	return out
}

func (c *CPU) compare(reg, v byte) {
	c.setFlag(FlagC, reg >= v)
	c.setNZ(reg - v)
}

func (c *CPU) adc(v byte) {
	carry := 0
	if c.flag(FlagC) {
		carry = 1
	}
	a := int(c.A)
	bin := a + int(v) + carry
	if !c.flag(FlagD) {
		c.setFlag(FlagV, (a^int(v))&0x80 == 0 && (a^bin)&0x80 != 0)
		c.setFlag(FlagC, bin > 0xFF)
		c.A = byte(bin)
		c.setNZ(c.A)
		return
	}
	// NMOS decimal mode: Z comes from the binary sum, N and V from the
	// intermediate result.
	tmp := a&0x0F + int(v)&0x0F + carry
	if tmp > 9 {
		tmp += 6
	}
	if tmp <= 0x0F {
		tmp = tmp&0x0F + a&0xF0 + int(v)&0xF0
	} else {
		tmp = tmp&0x0F + a&0xF0 + int(v)&0xF0 + 0x10
	}
	c.setFlag(FlagZ, bin&0xFF == 0)
	c.setFlag(FlagN, tmp&0x80 != 0)
	c.setFlag(FlagV, (a^int(v))&0x80 == 0 && (a^tmp)&0x80 != 0)
	if tmp&0x1F0 > 0x90 {
		tmp += 0x60
	}
	c.setFlag(FlagC, tmp&0xFF0 > 0xF0)
	c.A = byte(tmp)
}

func (c *CPU) sbc(v byte) {
	borrow := 1
	if c.flag(FlagC) {
		borrow = 0
	}
	a := int(c.A)
	bin := a - int(v) - borrow
	c.setFlag(FlagV, (a^int(v))&0x80 != 0 && (a^bin)&0x80 != 0)
	c.setFlag(FlagC, bin >= 0)
	c.setNZ(byte(bin))
	if !c.flag(FlagD) {
		c.A = byte(bin)
		return
	}
	lo := a&0x0F - int(v)&0x0F - borrow
	var res int
	if lo&0x10 != 0 {
		res = (lo-6)&0x0F | (a&0xF0 - int(v)&0xF0 - 0x10)
	} else {
		res = lo&0x0F | (a&0xF0 - int(v)&0xF0)
	}
	if res&0x100 != 0 {
		res -= 0x60
	}
	c.A = byte(res)
}

func (c *CPU) arr(v byte) {
	t := c.A & v
	carryIn := byte(0)
	if c.flag(FlagC) {
		carryIn = 0x80
	}
	if !c.flag(FlagD) {
		t = t>>1 | carryIn
		c.setNZ(t)
		c.setFlag(FlagC, t&0x40 != 0)
		c.setFlag(FlagV, (t&0x40)^((t&0x20)<<1) != 0)
		c.A = t
		return
	}
	t2 := t
	t = t>>1 | carryIn
	c.setNZ(t)
	c.setFlag(FlagV, (t^t2)&0x40 != 0)
	if t2&0x0F+t2&1 > 5 {
		t = t&0xF0 | (t+6)&0x0F
	}
	if int(t2&0xF0)+int(t2&0x10) > 0x50 {
		t = t&0x0F | (t+0x60)&0xF0
		c.P |= FlagC
	} else {
		c.P &^= FlagC
	}
	c.A = t
}

// readOp runs an instruction that reads its operand.
func (c *CPU) readOp(op operation, v byte) {
	switch op {
	case opLDA:
		c.A = v
		c.setNZ(v)
	case opLDX:
		c.X = v
		c.setNZ(v)
	case opLDY:
		c.Y = v
		c.setNZ(v)
	case opADC:
		c.adc(v)
	case opSBC:
		c.sbc(v)
	case opAND:
		c.A &= v
		c.setNZ(c.A)
	case opORA:
		c.A |= v
		c.setNZ(c.A)
	case opEOR:
		c.A ^= v
		c.setNZ(c.A)
	case opCMP:
		c.compare(c.A, v)
	case opCPX:
		c.compare(c.X, v)
	case opCPY:
		c.compare(c.Y, v)
	case opBIT:
		c.setFlag(FlagZ, c.A&v == 0)
		c.P = c.P&^(FlagN|FlagV) | Flags(v)&(FlagN|FlagV)
	case opNOP:
	case opLAX:
		c.A, c.X = v, v
		c.setNZ(v)
	case opLAS:
		r := v & c.SP
		c.A, c.X, c.SP = r, r, r
		c.setNZ(r)
	case opANC:
		c.A &= v
		c.setNZ(c.A)
		c.setFlag(FlagC, c.A&0x80 != 0)
	case opALR:
		c.A &= v
		c.A = c.shift(opLSR, c.A)
	case opARR:
		c.arr(v)
	case opANE:
		c.A = (c.A | 0xEF) & c.X & v
		c.setNZ(c.A)
	case opLXA:
		c.A = (c.A | 0xEE) & v
		c.X = c.A
		c.setNZ(c.A)
	case opSBX:
		t := int(c.A&c.X) - int(v)
		c.setFlag(FlagC, t >= 0)
		c.X = byte(t)
		c.setNZ(c.X)
	}
}

// writeOp runs an instruction that stores a register.
func (c *CPU) writeOp(op operation, ea uint16) {
	switch op {
	case opSTA:
		c.wr(ea, c.A)
	case opSTX:
		c.wr(ea, c.X)
	case opSTY:
		c.wr(ea, c.Y)
	case opSAX:
		c.wr(ea, c.A&c.X)
	case opSHA, opSHX, opSHY, opTAS:
		var reg byte
		switch op {
		case opSHA:
			reg = c.A & c.X
		case opSHX:
			reg = c.X
		case opSHY:
			reg = c.Y
		case opTAS:
			c.SP = c.A & c.X
			reg = c.SP
		}
		// The stored value is the register ANDed with the high byte of the
		// base address plus one. When the index crossed a page the high byte
		// of the target is replaced by that value as well.
		v := reg & (c.baseHi + 1)
		if c.crossed {
			ea = uint16(v)<<8 | ea&0x00FF
		}
		c.wr(ea, v)
	}
}

// rmwOp runs a read-modify-write instruction and returns the value to store.
func (c *CPU) rmwOp(op operation, v byte) byte {
	switch op {
	case opASL, opLSR, opROL, opROR:
		return c.shift(op, v)
	case opINC:
		v++
		c.setNZ(v)
		return v
	case opDEC:
		v--
		c.setNZ(v)
		return v
	case opSLO:
		v = c.shift(opASL, v)
		c.A |= v
		c.setNZ(c.A)
		return v
	case opRLA:
		v = c.shift(opROL, v)
		c.A &= v
		c.setNZ(c.A)
		return v
	case opSRE:
		v = c.shift(opLSR, v)
		c.A ^= v
		c.setNZ(c.A)
		return v
	case opRRA:
		v = c.shift(opROR, v)
		c.adc(v)
		return v
	case opDCP:
		v--
		c.compare(c.A, v)
		return v
	case opISC:
		v++
		c.sbc(v)
		return v
	}
	return v
}
