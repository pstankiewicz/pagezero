package sid

// cia is the part of a MOS 6526 that SID tunes use: the two 16-bit timers
// the interrupt control register and the time-of-day clock. The ports read
// as "nothing pressed"; the serial register is not modelled.
//
// The state is advanced lazily: advance(n) moves it forward by n CPU cycles,
// splitting the span at every underflow, so reads, writes and "when is the
// next interrupt" questions are exact without ticking every cycle.
type cia struct {
	// Timers: counter and latch.
	ta, tb         uint16
	latchA, latchB uint16
	cra, crb       byte
	// Interrupt control: the enabled mask and the flags that are set.
	mask, data byte
	// Port registers.
	pra, prb, ddra, ddrb byte

	// aUnderflows counts every underflow of timer A since the CIA was
	// created; the player uses it to see ticks that happened while it was
	// busy.
	aUnderflows uint64

	// cyc counts the cycles the chip has been advanced since reset; the
	// time-of-day pin is driven from it.
	cyc uint64
	tod tod

	// sdr is the serial data register ($0C). The shift register is not
	// modelled (no tune is known that uses the serial port as a port); the
	// register keeps what was written and gives it back, which is what a
	// 6526 in input mode does and what tunes rely on: a write of $40 makes
	// $DD0C an RTI opcode that JMP $DD0C executes.
	sdr byte

	// delayA and delayB are the number of cycles after a timer is started
	// before it counts: a start with a force load takes one cycle more than
	// the start of a timer that holds its latch (checked against VICE, see
	// TestVICECIAReads).
	delayA, delayB uint64

	// bCount: timer A underflowed in the last cycle advanced, and timer B,
	// counting those underflows, counts it in the next cycle (VICE: the NMI
	// of a timer B at 0 that counts A comes a cycle after A's would;
	// TestVICECrossNMI, tb rows; Hava_Nagila).
	bCount bool

	// old holds the counters (and whether they counted) as they were one and
	// two cycles ago: a read of a timer register gives the value of two cycles
	// ago, and the value 0 shows as the latch (VICE, same probe). The flag of
	// an underflow is not delayed like that.
	old [3]ciaCount

	// t is the cycle the chip has been advanced to (the CPU's cycle
	// counter, see syncCIA).
	t uint64

	// The interrupt timing was measured against VICE (x64sc), see
	// nmi_probe_test.go. A timer that underflows in cycle u shows its flag
	// to reads from cycle u+1 on: pend holds that cycle for the flags of
	// timer A and B (0: none). The line of the chip goes active when the
	// flag and the mask are both set at the end of a cycle e: for a flag,
	// e = u+1; for a mask write in cycle k, e = k+1. The CPU takes an NMI
	// after an instruction whose second last cycle p has p > e. A read of
	// the ICR or a write that disables the interrupt in a cycle up to e
	// takes the edge back.
	pend [2]uint64
	// ir is bit 7 of the ICR: set when an enabled flag is set (or a flag is
	// enabled), cleared by a read of the ICR. Clearing the mask does not clear
	// it (VICE, Power_at_Sea: STA $DD0D #$7F, LDA $DD0D in the NMI routine
	// reads $81).
	ir bool
	// level is data&mask at the last change; edgeAt is the cycle e of an
	// edge of the line the CPU has not taken yet (only kept when nmi is
	// set: CIA 2 is wired to the NMI input).
	level  bool
	lineAt uint64 // cycle e at which level went active
	fellAt uint64 // cycle in which it went inactive again (a read or write)
	fell   bool
	// keep: the mask was cleared one cycle after the line became active; the
	// IRQ still comes, but only from the second instruction boundary after
	// the write (keepFrom; VICE, "dis" rows of the probe; the NMI is not
	// like that).
	keep     bool
	keepFrom uint64
	// held: the mask was cleared when the IRQ line had been active for more
	// than a cycle: the line stays active until the ICR is read (VICE; the
	// flag of the KERNAL's timer interrupt that a tune leaves pending behind
	// SEI and masks off, Eternal, is taken at its CLI).
	held   bool
	nmi    bool
	edgeAt uint64
	edgeOK bool
}

// ciaCount is a snapshot of the two counters.
type ciaCount struct {
	ta, tb     uint16
	aRun, bRun bool
}

const (
	ciaTA  = 1 << iota // ICR bit: timer A
	ciaTB              // ICR bit: timer B
	ciaALM             // ICR bit: time-of-day alarm
)

// reset puts the chip in its power-on state; the time-of-day clock rate,
// which belongs to the machine, stays.
func (c *cia) reset() {
	num, den, nmi := c.tod.num, c.tod.den, c.nmi
	*c = cia{ta: 0xFFFF, tb: 0xFFFF, latchA: 0xFFFF, latchB: 0xFFFF, nmi: nmi}
	c.tod.reset(num, den)
}

// raise notes that data and mask may have become active at the end of cycle
// e: the first time they do, the line makes an edge.
func (c *cia) raise(e uint64) {
	on := c.data&c.mask&0x1F != 0
	if on {
		c.ir = true
	}
	if on && !c.level {
		c.lineAt, c.fell, c.keep = e, false, false
		if c.nmi && !c.edgeOK {
			c.edgeAt, c.edgeOK = e, true
		}
	}
	c.level = on
}

// promote makes the flags of underflows visible whose cycle is up to limit.
func (c *cia) promote(limit uint64) {
	for i := range c.pend {
		if at := c.pend[i]; at != 0 && at <= limit {
			c.pend[i] = 0
			c.data |= 1 << i
			c.raise(at)
		}
	}
}

// flag records an underflow of a timer in cycle u.
func (c *cia) flag(bit byte, u uint64) {
	i := 0
	if bit == ciaTB {
		i = 1
	}
	c.promote(u)
	c.pend[i] = u + 1
}

// clearEdge takes back an edge that is at cycle from or later (the flag or
// the mask went away before the CPU could see it).
func (c *cia) clearEdge(from uint64) {
	if c.edgeOK && c.edgeAt >= from {
		c.edgeOK = false
	}
}

// irq reports whether the CPU, polling at the instruction boundary c.t, sees
// the IRQ line of the chip active: the line has been active since e, and the
// CPU polls in the second last cycle of the instruction that ends at c.t, so
// it needs c.t >= e+2 (the same rule as for the NMI edge; checked against
// VICE in TestVICECrossIRQ).
//
// An access that takes the line away in the last cycle of an instruction
// (BIT $DC0D, say) is too late: the CPU has polled in the cycle before.
func (c *cia) irq(early uint64) bool {
	t := c.t - early
	if c.data&c.mask&0x1F != 0 {
		return t >= c.lineAt+2
	}
	if c.held {
		return t >= c.lineAt+2
	}
	if c.keep && c.data&0x1F != 0 {
		return t >= c.keepFrom
	}
	return c.fell && t >= c.lineAt+2 && t <= c.fellAt+1
}

// drop notes that the line went inactive in the cycle of this access.
func (c *cia) drop() {
	if c.level {
		c.level, c.fell, c.fellAt = false, true, c.t
	}
}

func (c *cia) aRunning() bool { return c.cra&0x01 != 0 && c.cra&0x20 == 0 }

// bMode: 0 counts cycles, 2 counts underflows of timer A.
func (c *cia) bMode() byte { return c.crb >> 5 & 3 }

func (c *cia) bRunning() bool {
	if c.crb&0x01 == 0 {
		return false
	}
	m := c.bMode()
	return m == 0 || m == 2
}

// advance moves the timers n cycles forward.
func (c *cia) advance(n uint64) {
	t := c.t
	switch {
	case n == 0:
	case n == 1:
		c.old[2], c.old[1], c.old[0] = c.old[1], c.old[0], c.count()
		c.step(1)
	case n == 2:
		c.old[2] = c.old[0]
		c.old[1] = c.count()
		c.step(1)
		c.old[0] = c.count()
		c.step(1)
	default:
		if n > 3 {
			c.step(n - 3)
		}
		c.old[2] = c.count()
		c.step(1)
		c.old[1] = c.count()
		c.step(1)
		c.old[0] = c.count()
		c.step(1)
	}
	c.cyc += n
	c.t = t + n
	c.todAdvance()
	c.promote(c.t)
}

// step moves the timers k cycles forward and the base cycle with them.
func (c *cia) step(k uint64) {
	c.advanceTimers(k)
	c.t += k
}

// count takes a snapshot of the counters.
func (c *cia) count() ciaCount {
	return ciaCount{c.ta, c.tb, c.aRunning() && c.delayA == 0, c.bRunning() && c.delayB == 0}
}

// loaded notes that a write changed the counters: what the reads show for the
// two cycles before it is the new value.
func (c *cia) loaded() {
	c.old[0], c.old[1], c.old[2] = c.count(), c.count(), c.count()
}

// shownA and shownB are the values a read of the counter gives.
func (c *cia) shownA() uint16 {
	if o := c.old[1]; o.ta == 0 && o.aRun {
		return c.latchA
	}
	return c.old[1].ta
}

func (c *cia) shownB() uint16 {
	if c.bMode() != 0 {
		// Counting the underflows of A (a cycle after them, see bCount): a
		// counter at 0 shows as the latch only in the cycle before it
		// reloads.
		if c.old[1].tb == 0 && c.old[0].tb != 0 {
			return c.latchB
		}
		return c.old[1].tb
	}
	if o := c.old[1]; o.tb == 0 && o.bRun {
		return c.latchB
	}
	return c.old[1].tb
}

func (c *cia) advanceTimers(n uint64) {
	var pos uint64 // cycles done since c.t
	for n > 0 {
		if c.bCount {
			c.bCount = false
			if c.bRunning() && c.delayB == 0 && c.bMode() == 2 {
				if c.tb == 0 {
					c.underflowB(c.t + pos + 1)
				} else {
					c.tb--
				}
			}
		}
		step := n
		aWait, bWait := c.delayA > 0, c.delayB > 0
		if aWait && c.delayA < step {
			step = c.delayA
		}
		if bWait && c.delayB < step {
			step = c.delayB
		}
		aRun, bRun := c.aRunning() && !aWait, c.bRunning() && !bWait
		bCycles := bRun && c.bMode() == 0
		if aRun && uint64(c.ta)+1 < step {
			step = uint64(c.ta) + 1
		}
		if bCycles && uint64(c.tb)+1 < step {
			step = uint64(c.tb) + 1
		}
		n -= step
		pos += step
		if aWait {
			c.delayA -= step
		}
		if bWait {
			c.delayB -= step
		}
		aUnder := false
		if aRun {
			if uint64(c.ta)+1 == step {
				aUnder = true
				c.ta = c.latchA
				c.flag(ciaTA, c.t+pos)
				c.aUnderflows++
				if c.cra&0x08 != 0 { // one shot
					c.cra &^= 0x01
				}
			} else {
				c.ta -= uint16(step)
			}
		}
		if bCycles {
			if uint64(c.tb)+1 == step {
				c.underflowB(c.t + pos)
			} else {
				c.tb -= uint16(step)
			}
		} else if aUnder {
			c.bCount = true // counted in the next cycle, see bCount
		}
	}
}

func (c *cia) underflowB(u uint64) {
	c.tb = c.latchB
	c.flag(ciaTB, u)
	if c.crb&0x08 != 0 {
		c.crb &^= 0x01
	}
}

// nextA returns the number of cycles until the next underflow of timer A, or
// 0 and false when the timer does not run.
func (c *cia) nextA() (uint64, bool) {
	if !c.aRunning() {
		return 0, false
	}
	return uint64(c.ta) + 1 + c.delayA, true
}

// nextIRQ returns the number of cycles until the chip next asserts its IRQ
// line, if it is not asserted already: the first underflow of a timer whose
// interrupt is enabled.
func (c *cia) nextIRQ() (uint64, bool) {
	best, ok := uint64(0), false
	consider := func(n uint64) {
		if !ok || n < best {
			best, ok = n, true
		}
	}
	if c.mask&ciaTA != 0 {
		if n, run := c.nextA(); run {
			consider(n)
		}
	}
	// A flag that will be visible, or an edge the CPU has not taken, is
	// answered a little later (two cycles for the CPU's poll).
	const late = 2
	at := func(t uint64) uint64 {
		if t+late <= c.t {
			return 1
		}
		return t + late - c.t
	}
	for i, p := range c.pend {
		if p != 0 && c.mask&(1<<i) != 0 {
			consider(at(p))
		}
	}
	if c.edgeOK {
		consider(at(c.edgeAt))
	}
	// (three after a taken branch, which polls a cycle early)
	if !c.nmi && c.data&c.mask&0x1F != 0 && c.t < c.lineAt+3 {
		consider(at(c.lineAt))
	}
	if c.mask&ciaALM != 0 {
		// The alarm can only match when the clock counts; ask again at
		// the next pin pulse.
		if n, ok := c.todNextPulse(); ok {
			consider(n)
		}
	}
	if c.mask&ciaTB != 0 && c.bRunning() {
		switch c.bMode() {
		case 0:
			consider(uint64(c.tb) + 1 + c.delayB)
		case 2:
			// B counts A underflows: tb+1 of them, each a cycle after
			// it (bCount). A period is latchA+1.
			if c.bCount && c.tb == 0 {
				consider(1)
			} else if n, run := c.nextA(); run {
				tb := uint64(c.tb)
				if c.bCount {
					tb--
				}
				consider(n + 1 + tb*(uint64(c.latchA)+1))
			}
		}
	}
	return best, ok
}

func (c *cia) read(reg byte) byte {
	switch reg & 0x0F {
	case 0x00:
		return c.pra | ^c.ddra // nothing pressed: the input bits read high
	case 0x01:
		return c.prb | ^c.ddrb
	case 0x02:
		return c.ddra
	case 0x03:
		return c.ddrb
	case 0x04:
		return byte(c.shownA())
	case 0x05:
		return byte(c.shownA() >> 8)
	case 0x06:
		return byte(c.shownB())
	case 0x07:
		return byte(c.shownB() >> 8)
	case 0x08, 0x09, 0x0A, 0x0B:
		return c.todRead(reg & 3)
	case 0x0C:
		return c.sdr
	case 0x0D:
		v := c.data & 0x1F
		if v&c.mask != 0 || c.ir {
			v |= 0x80
		}
		c.ir = false
		c.data = 0
		c.keep, c.held = false, false
		c.drop()
		c.clearEdge(c.t)
		return v
	case 0x0E:
		return c.cra &^ 0x10
	case 0x0F:
		return c.crb &^ 0x10
	}
	return 0
}

func (c *cia) write(reg, v byte) {
	switch reg & 0x0F {
	case 0x00:
		c.pra = v
	case 0x01:
		c.prb = v
	case 0x02:
		c.ddra = v
	case 0x03:
		c.ddrb = v
	case 0x04:
		c.latchA = c.latchA&0xFF00 | uint16(v)
	case 0x05:
		c.latchA = c.latchA&0x00FF | uint16(v)<<8
		if c.cra&0x01 == 0 {
			c.ta = c.latchA
			c.loaded()
		}
	case 0x06:
		c.latchB = c.latchB&0xFF00 | uint16(v)
	case 0x07:
		c.latchB = c.latchB&0x00FF | uint16(v)<<8
		if c.crb&0x01 == 0 {
			c.tb = c.latchB
			c.loaded()
		}
	case 0x08, 0x09, 0x0A, 0x0B:
		c.todWrite(reg&3, v)
	case 0x0C:
		c.sdr = v
	case 0x0D:
		if v&0x80 != 0 {
			c.mask |= v & 0x1F
			c.raise(c.t + 1)
		} else {
			c.mask &^= v & 0x1F
			if c.data&c.mask&0x1F == 0 {
				if !c.nmi && c.level && c.lineAt+1 == c.t {
					c.keep, c.keepFrom, c.level = true, c.t+2, false
				} else if !c.nmi && c.level && c.t > c.lineAt+1 {
					c.held = true
				} else {
					c.drop()
				}
				c.clearEdge(c.t + 1)
			}
		}
	case 0x0E:
		if v&0x10 != 0 {
			c.ta = c.latchA
			c.loaded()
		}
		if v&1 != 0 && (c.cra&1 == 0 || v&0x10 != 0) {
			c.delayA = uint64(v >> 4 & 1)
		}
		c.cra = v &^ 0x10
	case 0x0F:
		if v&0x10 != 0 {
			c.tb = c.latchB
			c.loaded()
		}
		if v&1 != 0 && (c.crb&1 == 0 || v&0x10 != 0) {
			c.delayB = uint64(v >> 4 & 1)
		}
		c.crb = v &^ 0x10
	}
}
