package vicii

import (
	"context"
	"errors"
)

// The Frame X-ray's data layer: run a program and keep one frame of it, say who
// had the bus in each cycle, and count what the VIC took from the CPU.

// MaxFrame is the highest frame number Record accepts (about 20 s on PAL).
const MaxFrame = 1000

// Job is what Record runs.
type Job struct {
	PRG     []byte  // the program file, with its load address
	Variant Variant // the chip
	Start   uint16  // where to start; 0: the SYS address of a BASIC stub, else the load address
	Frame   int     // the frame to keep, counted from the start of the program
	NoIRQ   bool    // leave the system interrupt off
}

// ErrFrame is returned for a frame number outside 0..MaxFrame.
var ErrFrame = errors.New("vicii: frame out of range")

// Record runs the program up to the end of the frame Job.Frame and returns that
// frame. progress, when it is not nil, is called with a number from 0 to 1 at
// the end of every frame that was run; the run stops with the context's error
// when ctx is done.
func Record(ctx context.Context, j Job, progress func(float64)) (*Recording, error) {
	if j.Frame < 0 || j.Frame > MaxFrame {
		return nil, ErrFrame
	}
	m := NewMachine(Options{Variant: j.Variant, RecordFrom: j.Frame, RecordFrames: 1, NoSystemIRQ: j.NoIRQ})
	if _, err := m.LoadPRG(j.PRG, j.Start); err != nil {
		return nil, err
	}
	f := uint64(m.Chip.Timing().CyclesPerFrame())
	last := j.Frame + 1
	for k := 1; k <= last; k++ {
		if err := m.RunTo(ctx, uint64(k)*f); err != nil {
			return nil, err
		}
		if progress != nil {
			progress(float64(k) / float64(last))
		}
	}
	return m.Recording(), nil
}

// Owner says who used the processor's bus slot (phase 2) of a cycle.
type Owner uint8

const (
	// OwnerCPU: the CPU read.
	OwnerCPU Owner = iota
	// OwnerCPUWrite: the CPU wrote (it may do so while BA is low).
	OwnerCPUWrite
	// OwnerBadline: the CPU was held for the c-accesses of a bad line (the
	// three cycles of lead included).
	OwnerBadline
	// OwnerSprite: the CPU was held for sprite data (the lead included).
	OwnerSprite
	// OwnerNone: the CPU did not run (it was jammed or the cycle was not
	// run).
	OwnerNone
	numOwners
)

// NumOwners is the number of owners.
const NumOwners = int(numOwners)

// Frame is one recorded frame with the bus owner of each cycle.
type Frame struct {
	Rec    *Recording
	Timing Timing
	Owners []Owner // Timing.Lines*Timing.Cycles entries, line by line
}

// Frame makes the Frame of the n-th frame of the recording.
func (r *Recording) Frame(n int) *Frame {
	t := r.Timing
	per := t.CyclesPerFrame()
	if n < 0 || (n+1)*per > len(r.Cycles) {
		return nil
	}
	f := &Frame{Rec: r, Timing: t, Owners: make([]Owner, per)}
	cs := r.Cycles[n*per : (n+1)*per]
	// The cause of a stall is the access that ends it: the lead cycles of a
	// run belong to the first access after them, so go backwards.
	next := OwnerBadline
	for i := per - 1; i >= 0; i-- {
		c := &cs[i]
		switch c.VIC.Ph2.Kind {
		case AccC:
			next = OwnerBadline
		case AccS:
			next = OwnerSprite
		}
		switch c.CPU {
		case CPURead:
			f.Owners[i] = OwnerCPU
		case CPUWrite:
			f.Owners[i] = OwnerCPUWrite
		case CPUStalled:
			f.Owners[i] = next
		default:
			f.Owners[i] = OwnerNone
		}
	}
	return f
}

// At returns the recorded cycle of a line and a cycle number (1-based), or nil
// outside the frame.
func (f *Frame) At(line, x int) *CycleRec {
	if line < 0 || line >= f.Timing.Lines || x < 1 || x > f.Timing.Cycles {
		return nil
	}
	return &f.Rec.Cycles[line*f.Timing.Cycles+x-1]
}

// OwnerAt returns the owner of a cycle (OwnerNone outside the frame).
func (f *Frame) OwnerAt(line, x int) Owner {
	if line < 0 || line >= f.Timing.Lines || x < 1 || x > f.Timing.Cycles {
		return OwnerNone
	}
	return f.Owners[line*f.Timing.Cycles+x-1]
}

// Instr returns the instruction a cycle belongs to, or nil.
func (f *Frame) Instr(line, x int) *InstrRec {
	c := f.At(line, x)
	if c == nil || c.Instr < 0 || int(c.Instr) >= len(f.Rec.Instrs) {
		return nil
	}
	return &f.Rec.Instrs[c.Instr]
}

// Stats counts the cycles of a frame by owner.
type Stats struct {
	Cycles   int // all cycles of the frame
	ByOwner  [NumOwners]int
	Badlines int // lines with a bad line
	IRQs     int // raster interrupt flags set
	Writes   int // writes to VIC registers
}

// Stats counts the frame.
func (f *Frame) Stats() Stats {
	s := Stats{Cycles: len(f.Owners)}
	for _, o := range f.Owners {
		s.ByOwner[o]++
	}
	for l := 0; l < f.Timing.Lines; l++ {
		for x := 1; x <= f.Timing.Cycles; x++ {
			c := f.At(l, x)
			if c.VIC.Has(FlagCStart) {
				s.Badlines++
			}
			if c.VIC.Has(FlagRasterIRQ) {
				s.IRQs++
			}
		}
	}
	first := f.Rec.FirstCycle
	for _, w := range f.Rec.Writes {
		if w.Cycle >= first && w.Cycle < first+uint64(len(f.Owners)) {
			s.Writes++
		}
	}
	return s
}

// LineStolen returns the cycles of a line in which the VIC held the CPU.
func (f *Frame) LineStolen(line int) int {
	n := 0
	for x := 1; x <= f.Timing.Cycles; x++ {
		if o := f.OwnerAt(line, x); o == OwnerBadline || o == OwnerSprite {
			n++
		}
	}
	return n
}

// WritesAt lists the VIC register writes of a cycle.
func (f *Frame) WritesAt(line, x int) []RegAccess {
	if line < 0 || line >= f.Timing.Lines || x < 1 || x > f.Timing.Cycles {
		return nil
	}
	cyc := f.Rec.FirstCycle + uint64(line*f.Timing.Cycles+x-1)
	var out []RegAccess
	for _, w := range f.Rec.Writes {
		if w.Cycle == cyc {
			out = append(out, w)
		}
	}
	return out
}
