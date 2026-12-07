package sid

import (
	"sync"
)

// fakeWrite is one register write seen by a fakeChip, with the cycle (since
// Start) at which the CPU made it.
type fakeWrite struct {
	Cycle uint64
	Reg   uint8
	Val   uint8
}

// fakeChip is a Chip that records writes and makes silence at the right
// rate. Its clock moves only through Clock, as a real chip's does, so a
// write's cycle is exactly the cycle of the CPU access.
type fakeChip struct {
	mu      sync.Mutex
	model   Model
	clock   float64
	rate    float64
	cycle   uint64
	frac    float64
	writes  []fakeWrite
	regs    [32]byte
	mute    [3]bool
	closed  bool
	resets  int
	osc, en byte
	// real, when set, is a chip that gets every write and clock too and
	// answers the reads (OSC3, ENV3, the bus value; realFakeFactory).
	real    Chip
	realBuf []int16

	scopeOn    bool
	scopeBuf   [3][]int16
	scopeSets  int // calls of SetScope
	scopeTakes int // calls of ScopeTake
}

func newFake(m Model) (Chip, error) { return &fakeChip{model: m}, nil }

// fakeFactory returns a factory and the list of chips it made.
func fakeFactory() (ChipFactory, *[]*fakeChip) {
	var chips []*fakeChip
	return func(m Model) (Chip, error) {
		c := &fakeChip{model: m}
		chips = append(chips, c)
		return c, nil
	}, &chips
}

// realFakeFactory is fakeFactory with a real chip (NewChip) behind each fake
// chip, for OSC3 and ENV3.
func realFakeFactory() (ChipFactory, *[]*fakeChip) {
	var chips []*fakeChip
	return func(m Model) (Chip, error) {
		r, err := NewChip(m)
		if err != nil {
			return nil, err
		}
		c := &fakeChip{model: m, real: r}
		chips = append(chips, c)
		return c, nil
	}, &chips
}

func (c *fakeChip) SetModel(m Model) error {
	c.model = m
	if c.real != nil {
		return c.real.SetModel(m)
	}
	return nil
}
func (c *fakeChip) SetSampling(clock float64, method Resample, rate float64) error {
	c.clock, c.rate = clock, rate
	if c.real != nil {
		return c.real.SetSampling(clock, method, rate)
	}
	return nil
}
func (c *fakeChip) Reset() {
	if c.real != nil {
		c.real.Reset()
	}
	c.cycle, c.frac = 0, 0
	c.writes = nil
	c.regs = [32]byte{}
	c.resets++
}
func (c *fakeChip) Write(reg, v uint8) {
	if c.real != nil {
		c.real.Write(reg, v)
	}
	c.writes = append(c.writes, fakeWrite{c.cycle, reg & 31, v})
	c.regs[reg&31] = v
}
func (c *fakeChip) Read(reg uint8) uint8 {
	if c.real != nil {
		// OSC3, ENV3 and the bus value that a write-only register reads as
		// (Mysterious_Mountain tests $D404 after writing $D401).
		return c.real.Read(reg)
	}
	switch reg {
	case 0x1B:
		return c.osc
	case 0x1C:
		return c.en
	}
	return 0
}
func (c *fakeChip) Peek(reg uint8) uint8 {
	if c.real != nil {
		return c.real.Peek(reg)
	}
	return c.Read(reg)
}
func (c *fakeChip) SetVoiceMute(v int, m bool) {
	if v >= 0 && v < 3 {
		c.mute[v] = m
	}
}
func (c *fakeChip) VoiceMuted(v int) bool { return v >= 0 && v < 3 && c.mute[v] }
func (c *fakeChip) EnableFilter(bool)     {}
func (c *fakeChip) Clock(cycles int, dst []int16) ([]int16, error) {
	if c.real != nil {
		var err error
		if c.realBuf, err = c.real.Clock(cycles, c.realBuf[:0]); err != nil {
			return dst, err
		}
	}
	c.cycle += uint64(cycles)
	c.frac += float64(cycles) * c.rate / c.clock
	n := int(c.frac)
	c.frac -= float64(n)
	for i := 0; i < n; i++ {
		dst = append(dst, 0)
		if c.scopeOn {
			for v := 0; v < 3; v++ {
				x := int16(100 * (v + 1))
				if c.mute[v] {
					x = 0
				}
				c.scopeBuf[v] = append(c.scopeBuf[v], x)
			}
		}
	}
	return dst, nil
}
func (c *fakeChip) Close() {
	if c.real != nil && !c.closed {
		c.real.Close()
	}
	c.closed = true
}

// SetScope and ScopeTake: the fake tap makes one sample per voice per audio
// sample, 100, 200 and 300, zero for a muted voice.
func (c *fakeChip) SetScope(on bool) error {
	c.scopeOn = on
	c.scopeSets++
	if !on {
		c.scopeBuf = [3][]int16{}
	}
	return nil
}

func (c *fakeChip) ScopeTake(dst *[3][]int16) {
	c.scopeTakes++
	for v := range dst {
		dst[v] = append(dst[v], c.scopeBuf[v]...)
		c.scopeBuf[v] = c.scopeBuf[v][:0]
	}
}

// writesTo returns the writes to a register.
// tuneWrites is the writes without the one of the reset: the engine starts a
// PSID tune's chips with the volume at 15 (Engine.Start), at cycle 0.
func (c *fakeChip) tuneWrites() []fakeWrite {
	if len(c.writes) > 0 && c.writes[0] == (fakeWrite{0, 0x18, 0x0F}) {
		return c.writes[1:]
	}
	return c.writes
}

// writesTo is the tune's writes to a register (tuneWrites).
func (c *fakeChip) writesTo(reg uint8) []fakeWrite {
	var out []fakeWrite
	for _, w := range c.tuneWrites() {
		if w.Reg == reg {
			out = append(out, w)
		}
	}
	return out
}

// 6502 code helpers for the tests.

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func lda(v byte) []byte             { return []byte{0xA9, v} }
func ldx(v byte) []byte             { return []byte{0xA2, v} }
func sta(a uint16) []byte           { return []byte{0x8D, byte(a), byte(a >> 8)} }
func stx(a uint16) []byte           { return []byte{0x8E, byte(a), byte(a >> 8)} }
func inc(a uint16) []byte           { return []byte{0xEE, byte(a), byte(a >> 8)} }
func ldaAbs(a uint16) []byte        { return []byte{0xAD, byte(a), byte(a >> 8)} }
func jmp(a uint16) []byte           { return []byte{0x4C, byte(a), byte(a >> 8)} }
func jsr(a uint16) []byte           { return []byte{0x20, byte(a), byte(a >> 8)} }
func nop() []byte                   { return []byte{0xEA} }
func rts() []byte                   { return []byte{0x60} }
func rti() []byte                   { return []byte{0x40} }
func sei() []byte                   { return []byte{0x78} }
func cli() []byte                   { return []byte{0x58} }
func pha() []byte                   { return []byte{0x48} }
func pla() []byte                   { return []byte{0x68} }
func staZP(a byte) []byte           { return []byte{0x85, a} }
func ldaZP(a byte) []byte           { return []byte{0xA5, a} }
func incZP(a byte) []byte           { return []byte{0xE6, a} }
func word(a uint16) (byte, byte)    { return byte(a), byte(a >> 8) }
func setVector(v, to uint16) []byte { return cat(lda(byte(to)), sta(v), lda(byte(to>>8)), sta(v+1)) }
