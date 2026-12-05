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

	// delay is the number of cycles after a timer is started before it
	// counts: the chip takes one cycle to start (checked against VICE).
	delay uint64
}

const (
	ciaTA  = 1 << iota // ICR bit: timer A
	ciaTB              // ICR bit: timer B
	ciaALM             // ICR bit: time-of-day alarm
)

// reset puts the chip in its power-on state; the time-of-day clock rate,
// which belongs to the machine, stays.
func (c *cia) reset() {
	num, den := c.tod.num, c.tod.den
	*c = cia{ta: 0xFFFF, tb: 0xFFFF, latchA: 0xFFFF, latchB: 0xFFFF}
	c.tod.reset(num, den)
}

// irq reports the state of the IRQ line of the chip.
func (c *cia) irq() bool { return c.data&c.mask&0x1F != 0 }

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
	c.advanceTimers(n)
	c.cyc += n
	c.todAdvance()
}

func (c *cia) advanceTimers(n uint64) {
	if c.delay > 0 {
		d := c.delay
		if d > n {
			d = n
		}
		c.delay -= d
		n -= d
	}
	for n > 0 {
		step := n
		aRun, bRun := c.aRunning(), c.bRunning()
		bCycles := bRun && c.bMode() == 0
		if aRun && uint64(c.ta)+1 < step {
			step = uint64(c.ta) + 1
		}
		if bCycles && uint64(c.tb)+1 < step {
			step = uint64(c.tb) + 1
		}
		n -= step
		aUnder := false
		if aRun {
			if uint64(c.ta)+1 == step {
				aUnder = true
				c.ta = c.latchA
				c.data |= ciaTA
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
				c.underflowB()
			} else {
				c.tb -= uint16(step)
			}
		} else if bRun && aUnder { // counts underflows of timer A
			if c.tb == 0 {
				c.underflowB()
			} else {
				c.tb--
			}
		}
	}
}

func (c *cia) underflowB() {
	c.tb = c.latchB
	c.data |= ciaTB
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
	return uint64(c.ta) + 1 + c.delay, true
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
			consider(uint64(c.tb) + 1 + c.delay)
		case 2:
			// B counts A underflows: tb+1 of them. A period is latchA+1.
			if n, run := c.nextA(); run {
				consider(n + uint64(c.tb)*(uint64(c.latchA)+1))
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
		return byte(c.ta)
	case 0x05:
		return byte(c.ta >> 8)
	case 0x06:
		return byte(c.tb)
	case 0x07:
		return byte(c.tb >> 8)
	case 0x08, 0x09, 0x0A, 0x0B:
		return c.todRead(reg & 3)
	case 0x0D:
		v := c.data & 0x1F
		if v&c.mask != 0 {
			v |= 0x80
		}
		c.data = 0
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
		}
	case 0x06:
		c.latchB = c.latchB&0xFF00 | uint16(v)
	case 0x07:
		c.latchB = c.latchB&0x00FF | uint16(v)<<8
		if c.crb&0x01 == 0 {
			c.tb = c.latchB
		}
	case 0x08, 0x09, 0x0A, 0x0B:
		c.todWrite(reg&3, v)
	case 0x0D:
		if v&0x80 != 0 {
			c.mask |= v & 0x1F
		} else {
			c.mask &^= v & 0x1F
		}
	case 0x0E:
		if v&0x10 != 0 {
			c.ta = c.latchA
		}
		if v&1 != 0 && (c.cra&1 == 0 || v&0x10 != 0) {
			c.delay = 1
		}
		c.cra = v &^ 0x10
	case 0x0F:
		if v&0x10 != 0 {
			c.tb = c.latchB
		}
		if v&1 != 0 && (c.crb&1 == 0 || v&0x10 != 0) {
			c.delay = 1
		}
		c.crb = v &^ 0x10
	}
}
