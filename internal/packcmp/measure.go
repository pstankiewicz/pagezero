// Package packcmp compares packers: it packs one program with every
// installed packer and measures how long each packed program takes to unpack
// on the built-in 6502 core.
package packcmp

import (
	"context"
	"errors"

	"pagezero/internal/m6502"
	"pagezero/internal/toolchain"
)

// CyclesPerFramePAL is a PAL frame: 312 lines of 63 cycles.
const CyclesPerFramePAL = 312 * 63

// DefaultMaxCycles bounds a measurement: about 1000 PAL frames. A packed
// program that does not reach its entry point in that time is reported as
// "did not finish".
const DefaultMaxCycles = 20_000_000

// Errors of Measure.
var (
	ErrNoSys      = errors.New("packcmp: the packed program has no SYS line")
	ErrTimeout    = errors.New("packcmp: the unpacking did not finish")
	ErrJammed     = errors.New("packcmp: the processor jammed while unpacking")
	ErrBadProgram = errors.New("packcmp: not a program file")
)

// Measurement is what Measure found.
type Measurement struct {
	Cycles uint64
	// Differs says the memory at the entry point does not hold the original
	// program (outside the zero page and the stack, which decrunchers use).
	Differs bool
}

// ram is a flat 64 KB: a decruncher runs with the I/O area and the ROMs
// switched out or in; either way the program cares about RAM only. Only the
// raster line of the VIC moves (one line per 63 cycles), so that code that
// waits for a line goes on.
type ram struct {
	mem [0x10000]byte
	cpu m6502.CPU
}

func (r *ram) Read(a uint16) byte {
	switch a {
	case 0xD012:
		return byte(r.cpu.Cycles / 63 % 312)
	case 0xD011:
		return r.mem[a]&0x7F | byte(r.cpu.Cycles/63%312>>8)<<7
	}
	return r.mem[a]
}

func (r *ram) Write(a uint16, v byte) { r.mem[a] = v }

func load(m *ram, prg []byte) (int, bool) {
	if len(prg) < 3 || len(prg) > 0x10002 {
		return 0, false
	}
	at := int(prg[0]) | int(prg[1])<<8
	if at+len(prg)-2 > 0x10000 {
		return 0, false
	}
	copy(m.mem[at:], prg[2:])
	return at, true
}

// Measure runs the packed program from the address of its SYS line until the
// processor reaches entry, and returns the cycles that took. original is the
// unpacked program file; when the run ends, the memory it covers is compared
// with it. A run that needs more than maxCycles ends with ErrTimeout (0 means
// DefaultMaxCycles); cancelling ctx ends it with ctx's error.
func Measure(ctx context.Context, packed, original []byte, entry int, maxCycles uint64) (Measurement, error) {
	if maxCycles == 0 {
		maxCycles = DefaultMaxCycles
	}
	start, ok := toolchain.SysAddress(packed)
	if !ok {
		return Measurement{}, ErrNoSys
	}
	m := new(ram)
	m.cpu.Bus = m
	if _, ok := load(m, packed); !ok {
		return Measurement{}, ErrBadProgram
	}
	c := &m.cpu
	c.SP, c.P, c.PC = 0xFF, m6502.FlagI, uint16(start)
	for n := 0; ; n++ {
		if int(c.PC) == entry {
			break
		}
		if c.Cycles >= maxCycles {
			return Measurement{Cycles: c.Cycles}, ErrTimeout
		}
		if n&0xFFF == 0xFFF && ctx.Err() != nil {
			return Measurement{Cycles: c.Cycles}, ctx.Err()
		}
		c.Step()
		if c.Jammed {
			return Measurement{Cycles: c.Cycles}, ErrJammed
		}
	}
	res := Measurement{Cycles: c.Cycles}
	if len(original) >= 3 {
		at := int(original[0]) | int(original[1])<<8
		for i, b := range original[2:] {
			if a := at + i; a >= 0x200 && a < 0x10000 && m.mem[a] != b {
				res.Differs = true
				break
			}
		}
	}
	return res, nil
}
