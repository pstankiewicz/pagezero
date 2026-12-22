// Package heat counts, for every address of the C64, how often the CPU read
// it, wrote it and executed it, from the CPU history of the emulator.
//
// VICE's binary monitor has no access counters, but it keeps the last
// instructions the CPU ran with the registers before each. They are replayed
// here on the 6502 core of the project against a snapshot of memory, with a
// bus that records the addresses touched (the writes are not applied), so
// every addressing mode, the dummy reads of indexed modes and the stack are
// counted as the hardware does them. The result is a sample of what the
// program did, not a complete count: only the history window before each
// stop is seen, and the operand bytes and pointers come from the memory at
// the stop.
//
// Consecutive samples overlap; instructions are counted once, by their cycle
// counter. The counts can be reset, or faded so that old activity dims.
//
// Two more layers are not from the history and are labelled as what they are:
// exact executes of the whole run (from VICE's profiler, set with SetExact)
// and the changes seen between snapshots of RAM taken while the program runs
// (AddChanges: a lower bound, a byte written twice between two snapshots, or
// written back to its old value, counts once or not at all).
package heat

import (
	"image"
	"image/color"
	"math"

	"pagezero/internal/m6502"
)

// Item is one instruction of the history with the registers before it.
type Item struct {
	PC             uint16
	Clock          uint64
	A, X, Y, SP, P uint8
}

// Map holds the counts. The zero value is ready to use.
type Map struct {
	reads, writes, execs []uint32
	changed, exact       []uint32
	exactW               []uint64 // exact writes of a chosen range (SetExactWrites), from exactWLo
	exactWLo, exactWHi   int      // the range, empty when Hi < Lo
	exactWTotal          uint64
	exactTotal           uint64
	changedTotal         uint64
	lastClock            uint64
	have                 bool
	total                uint64 // instructions replayed
}

// Counts of one address: Read, Write and Exec are sampled from the history;
// Exact is the profiler's exact number of executions of an instruction that
// starts here; Changed is how many times a snapshot found the byte changed.
// ExactWrite is the exact number of stores to the address, counted by VICE
// for the range chosen with SetExactWrites; InExactWrites tells whether the
// address is in that range.
type Counts struct {
	Read, Write, Exec, Exact, Changed uint32
	ExactWrite                        uint64
	InExactWrites                     bool
}

func (m *Map) alloc() {
	if m.reads == nil {
		m.reads, m.writes, m.execs = make([]uint32, 0x10000), make([]uint32, 0x10000), make([]uint32, 0x10000)
		m.changed, m.exact = make([]uint32, 0x10000), make([]uint32, 0x10000)
	}
}

// Reset forgets all counts.
func (m *Map) Reset() { *m = Map{} }

// Total is the number of instructions counted since the last reset.
func (m *Map) Total() uint64 { return m.total }

// At returns the counts of an address.
func (m *Map) At(addr uint16) Counts {
	if m.reads == nil {
		return Counts{}
	}
	c := Counts{Read: m.reads[addr], Write: m.writes[addr], Exec: m.execs[addr], Exact: m.exact[addr], Changed: m.changed[addr]}
	if a := int(addr); m.exactW != nil && a >= m.exactWLo && a <= m.exactWHi {
		c.InExactWrites, c.ExactWrite = true, m.exactW[a-m.exactWLo]
	}
	return c
}

// SetExactWrites replaces the exact write layer: counts[i] stores to the
// address start+i, for the range of the chosen watchpoints (the range is cut
// at $FFFF). An empty counts clears the layer.
func (m *Map) SetExactWrites(start uint16, counts []uint64) {
	m.exactW, m.exactWTotal = nil, 0
	m.exactWLo, m.exactWHi = 0, -1
	if len(counts) == 0 {
		return
	}
	m.alloc()
	m.exactWLo = int(start)
	n := min(len(counts), 0x10000-int(start)) // the range is cut at the end of memory
	m.exactW = make([]uint64, n)
	for i, v := range counts[:n] {
		m.exactW[i] = v
		m.exactWTotal += v
	}
	m.exactWHi = int(start) + n - 1
}

// ExactWritesTotal is the number of stores the exact write layer counted.
func (m *Map) ExactWritesTotal() uint64 { return m.exactWTotal }

// SetExact replaces the exact execution counts: counts[i] executions of the
// instruction at addrs[i] (more than one entry for an address are added).
func (m *Map) SetExact(addrs []uint16, counts []uint64) {
	m.alloc()
	clear(m.exact)
	m.exactTotal = 0
	for i, a := range addrs {
		if i >= len(counts) {
			break
		}
		v := min(counts[i], math.MaxUint32)
		m.exact[a] = uint32(min(uint64(m.exact[a])+v, math.MaxUint32))
		m.exactTotal += counts[i]
	}
}

// ExactTotal is the number of instructions the exact layer counted.
func (m *Map) ExactTotal() uint64 { return m.exactTotal }

// AddChanges counts the bytes that differ between two 64 KiB snapshots of RAM
// and returns how many did.
func (m *Map) AddChanges(prev, cur []byte) int {
	if len(prev) < 0x10000 || len(cur) < 0x10000 {
		return 0
	}
	m.alloc()
	n := 0
	for i := 0; i < 0x10000; i++ {
		if prev[i] != cur[i] {
			inc(m.changed, uint16(i))
			n++
		}
	}
	m.changedTotal += uint64(n)
	return n
}

// ChangedTotal is the number of changes seen since the last reset.
func (m *Map) ChangedTotal() uint64 { return m.changedTotal }

// Fade scales every count by num/den (0 <= num < den), so old activity dims.
func (m *Map) Fade(num, den uint32) {
	if m.reads == nil || den == 0 || num >= den {
		return
	}
	for _, p := range [][]uint32{m.reads, m.writes, m.execs, m.changed} {
		for i, v := range p {
			p[i] = uint32(uint64(v) * uint64(num) / uint64(den))
		}
	}
}

func inc(p []uint32, a uint16) {
	if p[a] < math.MaxUint32 {
		p[a]++
	}
}

type recorder struct {
	mem    []byte
	reads  []uint16
	writes []uint16
}

func (r *recorder) Read(a uint16) byte {
	if len(r.reads) < 16 {
		r.reads = append(r.reads, a)
	}
	return r.mem[a]
}

func (r *recorder) Write(a uint16, _ byte) {
	if len(r.writes) < 16 {
		r.writes = append(r.writes, a)
	}
}

// Ingest counts the instructions of a sample (oldest first) that are newer
// than the ones counted before, replaying them against mem, a 64 KiB snapshot
// of the CPU's view of memory. It returns how many it counted.
func (m *Map) Ingest(items []Item, mem []byte) int {
	if len(mem) < 0x10000 {
		return 0
	}
	m.alloc()
	rec := &recorder{mem: mem}
	cpu := m6502.New(rec)
	n := 0
	for _, it := range items {
		if m.have && it.Clock <= m.lastClock {
			continue
		}
		rec.reads, rec.writes = rec.reads[:0], rec.writes[:0]
		cpu.A, cpu.X, cpu.Y, cpu.SP, cpu.PC = it.A, it.X, it.Y, it.SP, it.PC
		cpu.P = m6502.Flags(it.P)
		cpu.IRQ, cpu.Jammed = false, false
		cpu.Step()
		size := int(m6502.Opcodes[mem[it.PC]].Size)
		fetched := 0
		for _, a := range rec.reads {
			if fetched < size && a == it.PC+uint16(fetched) {
				inc(m.execs, a)
				fetched++
				continue
			}
			inc(m.reads, a)
		}
		for _, a := range rec.writes {
			inc(m.writes, a)
		}
		m.lastClock, m.have = it.Clock, true
		m.total++
		n++
	}
	return n
}

// Mode picks what Image shows.
type Mode uint8

// Modes: all three kinds in the colour channels (writes red, reads green,
// executes blue), or one kind in a ramp.
const (
	ModeAll Mode = iota
	ModeWrites
	ModeReads
	ModeExecs
	ModeExactExecs  // exact executes of the whole run (profiler), blue
	ModeChanges     // changes seen between snapshots of RAM, violet
	ModeExactWrites // exact writes of a chosen range (watchpoints), red
	NumModes
)

// Image draws the map as 256 by 256 pixels, one per address, row = high byte,
// column = low byte. Intensity is logarithmic against the largest count.
func (m *Map) Image(mode Mode) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	if m.reads == nil {
		return img
	}
	var maxv [6]uint64
	for i := 0; i < 0x10000; i++ {
		maxv[0] = max(maxv[0], uint64(m.writes[i]))
		maxv[1] = max(maxv[1], uint64(m.reads[i]))
		maxv[2] = max(maxv[2], uint64(m.execs[i]))
		maxv[3] = max(maxv[3], uint64(m.exact[i]))
		maxv[4] = max(maxv[4], uint64(m.changed[i]))
	}
	for _, v := range m.exactW {
		maxv[5] = max(maxv[5], v)
	}
	level := func(v, mx uint64) uint8 {
		if v == 0 || mx == 0 {
			return 0
		}
		f := math.Log2(1+float64(v)) / math.Log2(1+float64(mx))
		return uint8(40 + f*215)
	}
	for i := 0; i < 0x10000; i++ {
		w, r, x := level(uint64(m.writes[i]), maxv[0]), level(uint64(m.reads[i]), maxv[1]), level(uint64(m.execs[i]), maxv[2])
		var c color.NRGBA
		switch mode {
		case ModeWrites:
			c = color.NRGBA{w, w / 3, 0, 255}
		case ModeReads:
			c = color.NRGBA{0, r, r / 3, 255}
		case ModeExecs:
			c = color.NRGBA{x / 3, x / 2, x, 255}
		case ModeExactExecs:
			e := level(uint64(m.exact[i]), maxv[3])
			c = color.NRGBA{e / 3, e / 2, e, 255}
		case ModeChanges:
			e := level(uint64(m.changed[i]), maxv[4])
			c = color.NRGBA{e, e / 4, e, 255}
		case ModeExactWrites:
			// the range is outlined in dark red, so it is found among the zeros
			c = color.NRGBA{0, 0, 0, 255}
			if m.exactW != nil && i >= m.exactWLo && i <= m.exactWHi {
				e := level(m.exactW[i-m.exactWLo], maxv[5])
				c = color.NRGBA{max(e, 60), e / 3, 0, 255}
			}
		default:
			c = color.NRGBA{w, r, x, 255}
		}
		o := (i>>8)*img.Stride + (i&0xFF)*4
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 255
	}
	return img
}
