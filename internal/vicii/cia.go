package vicii

// cia is the part of CIA 1 that the system interrupt of a booted C64 needs:
// the two 16-bit timers counting processor cycles and the interrupt control
// register. The ports read as "nothing pressed", the time-of-day clock and the
// serial register are not modelled, and timer B cannot count timer A's
// underflows. The timing is the simple rule (a timer started with N counts
// N+1 cycles from underflow to underflow; the flag shows in the cycle after
// the underflow and the line to the CPU one cycle later); it was checked only
// against the period of the system interrupt, see docs/vicxray.md.
type cia struct {
	ta, tb         uint16
	latchA, latchB uint16
	cra, crb       byte
	mask, icr      byte
	// lineICR is icr as it was one tick ago: the CPU line follows the flag
	// by a cycle.
	lineICR byte
	// startA and startB count the cycles before a started timer begins to
	// count.
	startA, startB int
	pra, prb       byte
	ddra, ddrb     byte
}

func newCIA() *cia {
	return &cia{ta: 0xFFFF, tb: 0xFFFF, latchA: 0xFFFF, latchB: 0xFFFF, pra: 0xFF, prb: 0xFF}
}

// tick advances the chip by one cycle.
func (c *cia) tick() {
	c.lineICR = c.icr
	c.timerA()
	c.timerB()
}

func (c *cia) timerA() {
	if c.cra&1 == 0 {
		return
	}
	if c.startA > 0 {
		c.startA--
		return
	}
	if c.ta == 0 {
		c.icr |= 1
		c.ta = c.latchA
		if c.cra&8 != 0 { // one shot
			c.cra &^= 1
		}
		return
	}
	c.ta--
}

func (c *cia) timerB() {
	if c.crb&1 == 0 || c.crb&0x60 != 0 { // only cycle counting is modelled
		return
	}
	if c.startB > 0 {
		c.startB--
		return
	}
	if c.tb == 0 {
		c.icr |= 2
		c.tb = c.latchB
		if c.crb&8 != 0 {
			c.crb &^= 1
		}
		return
	}
	c.tb--
}

// irq reports whether the line to the CPU is active.
func (c *cia) irq() bool { return c.lineICR&c.mask&0x1F != 0 }

func (c *cia) read(r byte) byte {
	switch r & 0x0F {
	case 0x00:
		return c.pra | ^c.ddra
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
	case 0x0D:
		v := c.icr & 0x1F
		if v&c.mask != 0 {
			v |= 0x80
		}
		c.icr, c.lineICR = 0, 0
		return v
	case 0x0E:
		return c.cra &^ 0x10
	case 0x0F:
		return c.crb &^ 0x10
	}
	return 0
}

func (c *cia) write(r, v byte) {
	switch r & 0x0F {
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
		if c.cra&1 == 0 {
			c.ta = c.latchA
		}
	case 0x06:
		c.latchB = c.latchB&0xFF00 | uint16(v)
	case 0x07:
		c.latchB = c.latchB&0x00FF | uint16(v)<<8
		if c.crb&1 == 0 {
			c.tb = c.latchB
		}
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
		if v&1 != 0 && c.cra&1 == 0 {
			c.startA = 1
		}
		c.cra = v &^ 0x10
	case 0x0F:
		if v&0x10 != 0 {
			c.tb = c.latchB
		}
		if v&1 != 0 && c.crb&1 == 0 {
			c.startB = 1
		}
		c.crb = v &^ 0x10
	}
}
