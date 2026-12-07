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
	cc65SP       = 0x02 // where cc65's sp is on the C64, when the label file does not say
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

// cc65Frame is what the run of a function's prologue found.
type cc65Frame struct {
	base    uint16 // the frame: where the offsets of the debug file start
	argSize int    // the bytes the function pushed first for its register argument
	// argsTotal is how many bytes of stack arguments the function pops when it
	// returns (0 when that was not found: argsKnown is false).
	argsTotal int
	argsKnown bool
}

// cc65MaxPaths bounds the number of paths a run follows.
const cc65MaxPaths = 48

type cc65Path struct {
	cpu  *m6502.CPU
	mem  []byte
	push int // bytes the argument push moved sp by (0 until seen)
	got  bool
	spa  uint16 // the zero page address of sp
}

func (p *cc65Path) sp() int { return int(p.mem[p.spa]) | int(p.mem[p.spa+1])<<8 }

func (p *cc65Path) fork(pc uint16) *cc65Path {
	m := append([]byte(nil), p.mem...)
	c := *p.cpu
	c.Bus = &simBus{m}
	c.PC = pc
	return &cc65Path{cpu: &c, mem: m, push: p.push, got: p.got, spa: p.spa}
}

// cc65FrameBase returns where the frame of the function is, given mem (a
// 64 KiB image of the CPU's view of memory at the stop), the function, the
// stop's address, whether the function takes an argument in registers that it
// pushes first (a parameter without an offset in the debug file) and the zero
// page address of sp.
//
// The run goes from the function's start to the stop. At a branch inside the
// function both ways are followed (a jump to another place of the function is
// followed too); every way that reaches the stop gives the amount sp has moved
// by. The frame is found when all of them agree: then it does not matter
// which way the program took, and declarations after a branch or in a nested
// block are counted. A run that does not end well (a jam, too many steps or
// paths, a stop that no path reaches, ways that disagree) gives no frame.
// A second run, to the function's return, finds how many bytes of stack
// arguments it pops, which gives the size of the last (highest) argument.
func cc65FrameBase(mem []byte, f debuginfo.Function, pc uint16, regParam bool, spa uint16) (cc65Frame, bool) {
	moved, push, ok := cc65Explore(mem, f, int(pc), regParam, spa)
	if !ok || moved < 0 || moved > 0x400 || push > moved {
		return cc65Frame{}, false
	}
	spNow := int(mem[spa]) | int(mem[spa+1])<<8
	fr := cc65Frame{base: uint16(spNow + moved - push), argSize: push}
	if popped, _, ok := cc65Explore(mem, f, -1, regParam, spa); ok && popped < 0 {
		fr.argsTotal, fr.argsKnown = -popped, true
	}
	return fr, true
}

// cc65Explore runs the function on a copy of memory with sp set to a known
// value. With pc >= 0 it follows every way to that address and returns how far
// sp moved down (and by how much for the register argument); with pc < 0 it
// follows every way to the function's return and returns how far sp moved
// down then (negative: the function popped its arguments).
func cc65Explore(mem []byte, f debuginfo.Function, pc int, regParam bool, spa uint16) (moved, push int, ok bool) {
	if len(mem) < 0x10000 || spa >= 0xFF {
		return 0, 0, false
	}
	if regParam && pc == int(f.Start) {
		return 0, 0, false // the argument is not pushed yet
	}
	m := append([]byte(nil), mem...)
	m[spa], m[spa+1] = byte(cc65Top&0xFF), byte(cc65Top>>8)
	cpu := m6502.New(&simBus{m})
	cpu.PC, cpu.SP = f.Start, 0xFF
	end := int(f.End)
	if f.End == 0 {
		end = 0x10000
	}
	inside := func(a uint16) bool { return int(a) >= int(f.Start) && int(a) < end }
	afterFirst := uint16(f.Start) + 3
	queue := []*cc65Path{{cpu: cpu, mem: m, got: !regParam, spa: spa}}
	type key struct {
		pc    uint16
		moved int
	}
	seen := map[key]bool{}
	paths, steps := 1, 0
	found := false
	arrive := func(p *cc65Path) bool {
		mv := cc65Top - p.sp()
		if found && (mv != moved || p.push != push) {
			return false // the ways disagree
		}
		moved, push, found = mv, p.push, true
		return true
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
	run:
		for {
			if steps++; steps > cc65MaxSteps {
				return 0, 0, false
			}
			at := p.cpu.PC
			if pc < 0 && p.mem[at] == 0x60 && p.cpu.SP == 0xFF { // the return of the function itself
				if !arrive(p) {
					return 0, 0, false
				}
				break run
			}
			if inside(at) {
				op := p.mem[at]
				if int(at) == pc {
					if !arrive(p) {
						return 0, 0, false
					}
					break run
				}
				if !p.got && at == afterFirst && p.cpu.Cycles > 0 {
					p.push, p.got = cc65Top-p.sp(), true
				}
				if isFlowEnd(op) {
					k := key{at, cc65Top - p.sp()}
					if seen[k] {
						break run
					}
					seen[k] = true
					switch {
					case m6502.Opcodes[op].Mode == m6502.Relative:
						target := uint16(int(at) + 2 + int(int8(p.mem[at+1])))
						if paths >= cc65MaxPaths {
							return 0, 0, false
						}
						paths++
						if inside(target) {
							queue = append(queue, p.fork(target))
						}
						p.cpu.PC = at + 2
						continue
					case op == 0x4C: // JMP abs
						target := uint16(p.mem[at+1]) | uint16(p.mem[at+2])<<8
						if !inside(target) && pc >= 0 {
							break run
						}
						p.cpu.PC = target
						continue
					case op == 0x60 && pc < 0:
						break run // an RTS that is not the function's own return
					default: // RTS, RTI, BRK, JMP (): this way ends
						break run
					}
				}
			}
			if p.cpu.Step() == 0 || p.cpu.Jammed {
				return 0, 0, false
			}
		}
	}
	if !found || (regParam && push == 0) {
		return 0, 0, false // the stop is not reached, or the argument push not found
	}
	return moved, push, true
}
