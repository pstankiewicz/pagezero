package asmtest

import (
	"context"

	"pagezero/internal/m6502"
)

// Session is a machine that keeps its registers and memory from one run to
// the next, for the scratchpad: the same memory model as the unit tests (RAM,
// the user's C64 ROMs when there are any, the I/O area as plain memory), but
// the code of each entry is loaded on top of what the earlier ones left.
// A Session is not safe for concurrent use.
type Session struct {
	m    *machine
	roms *ROMs
}

// NewSession makes a machine in its reset state. roms may be nil.
func NewSession(roms *ROMs) *Session {
	s := &Session{roms: roms}
	s.Reset()
	return s
}

// Reset puts the machine back in its starting state: memory as after the
// ROMs' set-up (or all zero without ROMs), A, X and Y zero, SP $FF, only the
// I flag set.
func (s *Session) Reset() {
	s.m = newMachine(Program{}, s.roms)
	c := &s.m.cpu
	c.A, c.X, c.Y, c.SP = 0, 0, 0, 0xFF
	c.P = m6502.FlagI
	c.PC = 0
}

// Entry is the code of one run: Data is loaded at Load and run from Start.
// Code lists the ranges of Data that are instructions, as [Lo, Hi) addresses:
// their bytes are not reported as changes unless the run changes them again
// (a data range is reported, since loading it is the point of the entry).
type Entry struct {
	Load  uint16
	Data  []byte
	Start uint16
	Code  [][2]int
}

// Change is one byte that a run changed.
type Change struct {
	Addr     uint16
	Old, New byte
}

// Why a run stopped.
const (
	StopRTS      = "rts"      // the code returned (RTS to its caller)
	StopEnd      = "end"      // the CPU went past the last byte of the entry
	StopBRK      = "brk"      // a BRK is next; it is not executed
	StopJam      = "jam"      // a JAM opcode stopped the CPU
	StopLimit    = "limit"    // the cycle limit was reached
	StopCanceled = "canceled" // ctx ended the run
)

// Outcome is the machine after a run.
type Outcome struct {
	A, X, Y, SP byte
	PC          uint16
	P           m6502.Flags
	Cycles      uint64 // used by this run
	Stop        string
	// Changes lists the bytes the run changed, by address, at most the cap
	// given to Run; NChanges is how many changed in all.
	Changes  []Change
	NChanges int
}

// Run loads the entry and runs it from e.Start until it returns, runs off its
// end, meets a BRK or a JAM, uses limit cycles or ctx ends. Registers and
// memory stay as the run left them, except that SP is back where it was when
// the run returned or ran off the end.
func (s *Session) Run(ctx context.Context, e Entry, limit uint64, maxChanges int) Outcome {
	m := s.m
	c := &m.cpu
	end := int(e.Load) + len(e.Data)
	// The return address of an RTS from the entry's top level.
	ret := uint16(sentinel - 1)
	m.Write(0x0100|uint16(c.SP), byte(ret>>8))
	c.SP--
	m.Write(0x0100|uint16(c.SP), byte(ret))
	c.SP--
	sp := c.SP + 2
	c.PC = e.Start
	c.IRQ, c.Jammed = false, false

	ramBefore := m.ram
	ioBefore := m.io
	for i, b := range e.Data {
		if int(e.Load)+i > 0xFFFF {
			break
		}
		m.Write(e.Load+uint16(i), b)
	}
	start := c.Cycles
	stop := ""
	for n := 0; stop == ""; n++ {
		pc := c.PC
		switch {
		case pc == sentinel && c.SP == sp:
			stop = StopRTS
		case int(pc) == end && c.SP == sp-2:
			c.SP = sp
			stop = StopEnd
		case c.Cycles-start >= limit:
			stop = StopLimit
		case n&0xFFF == 0xFFF && ctx.Err() != nil:
			stop = StopCanceled
		case m.Read(pc) == 0x00:
			stop = StopBRK
		default:
			c.Step()
			if c.Jammed {
				stop = StopJam
				c.PC = c.JamPC
			}
		}
	}
	out := Outcome{A: c.A, X: c.X, Y: c.Y, SP: c.SP, PC: c.PC, P: c.P &^ m6502.FlagB,
		Cycles: c.Cycles - start, Stop: stop}
	note := func(a uint16, old, v byte) {
		if loaded(e, a) == int(v) {
			return // the entry's own instruction byte, as loaded
		}
		out.NChanges++
		if len(out.Changes) < maxChanges {
			out.Changes = append(out.Changes, Change{a, old, v})
		}
	}
	for a := range m.ram {
		switch {
		case m.ram[a] != ramBefore[a]:
			note(uint16(a), ramBefore[a], m.ram[a])
		case a>>12 == 0xD && m.io[a-0xD000] != ioBefore[a-0xD000]:
			note(uint16(a), ioBefore[a-0xD000], m.io[a-0xD000])
		}
	}
	return out
}

// loaded returns the byte of the entry's instruction ranges at a, or -1 when
// a is not in one.
func loaded(e Entry, a uint16) int {
	for _, r := range e.Code {
		if int(a) >= r[0] && int(a) < r[1] && int(a)-int(e.Load) < len(e.Data) && int(a) >= int(e.Load) {
			return int(e.Data[int(a)-int(e.Load)])
		}
	}
	return -1
}
