package ide

import (
	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
)

// cc65 keeps its own software stack, pointed to by sp in zero page ($02/$03
// on the C64), and pushes every local variable as it is declared: the debug
// file gives each stack variable an offset from the frame, the value sp had
// after the callee pushed its last argument. At a stop sp is lower than that
// by however much the function has pushed so far, which depends on where in
// the function the stop is. The pushes are done by library helpers (pusha,
// pushax, decsp4, subysp ...) whose names the debug file does not carry, so
// the way to learn the amount is to run the function's code from its start
// up to the stop on the 6502 core against a copy of memory, with the stack
// pointer set to a known value, and look at how far it moved. That executes
// the program's own helpers exactly, whatever they are.
//
// The run ends at the stop, or at the first branch, jump or return of the
// function's own code: locals are declared at the top of a function (C89, as
// cc65 requires) and the pushes are done by then. A run that does not end
// well (a jam, too many steps) gives no frame, and the variables are shown as
// not available.

const (
	cc65SP       = 0x02 // the zero page address of cc65's sp on the C64
	cc65MaxSteps = 20000
	cc65Top      = 0x8000 // the stack pointer the run starts with
)

type simBus struct{ mem []byte }

func (b *simBus) Read(a uint16) byte     { return b.mem[a] }
func (b *simBus) Write(a uint16, v byte) { b.mem[a] = v }

// isFlowEnd reports an opcode after which straight-line code ends.
func isFlowEnd(op byte) bool {
	switch op {
	case 0x4C, 0x6C, 0x60, 0x40, 0x00: // JMP, JMP (), RTS, RTI, BRK
		return true
	}
	return m6502.Opcodes[op].Mode == m6502.Relative
}

// cc65FrameBase returns where the frame of the function is, given mem (a
// 64 KiB image of the CPU's view of memory at the stop), the function, the
// stop's address and whether the function takes an argument in registers
// that it pushes first (a parameter without an offset in the debug file).
func cc65FrameBase(mem []byte, f debuginfo.Function, pc uint16, regParam bool) (uint16, bool) {
	if len(mem) < 0x10000 {
		return 0, false
	}
	if regParam && pc == f.Start {
		return 0, false // the argument is not pushed yet
	}
	spNow := int(mem[cc65SP]) | int(mem[cc65SP+1])<<8
	m := append([]byte(nil), mem...)
	m[cc65SP], m[cc65SP+1] = byte(cc65Top&0xFF), byte(cc65Top>>8)
	cpu := m6502.New(&simBus{m})
	cpu.PC, cpu.SP = f.Start, 0xFF
	sp := func() int { return int(m[cc65SP]) | int(m[cc65SP+1])<<8 }
	end := int(f.End)
	if f.End == 0 {
		end = 0x10000
	}
	paramPush, afterFirst := 0, uint16(f.Start)+3
	gotParam := !regParam
	for steps := 0; steps < cc65MaxSteps; steps++ {
		at := cpu.PC
		if int(at) >= int(f.Start) && int(at) < end {
			if at == pc || isFlowEnd(m[at]) {
				break
			}
			if !gotParam && at == afterFirst && steps > 0 {
				paramPush, gotParam = cc65Top-sp(), true
			}
		}
		if cpu.Step() == 0 || cpu.Jammed {
			return 0, false
		}
	}
	if !gotParam {
		return 0, false // the argument push was not found
	}
	moved := cc65Top - sp()
	if moved < 0 || moved > 0x400 || paramPush > moved {
		return 0, false
	}
	return uint16(spNow + moved - paramPush), true
}
