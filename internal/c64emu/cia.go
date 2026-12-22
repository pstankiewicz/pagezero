package c64emu

// cia is a MOS 6526 ticked once per processor cycle: the two 16-bit timers
// (continuous and one-shot, timer B counting cycles or the underflows of
// timer A, the PB6/PB7 outputs), the interrupt control register with its
// mask and the output line, the time-of-day clock and a minimal serial shift
// register. The ports are plain registers here; the machine adds what is
// wired to them (keyboard, joysticks, VIC bank).
//
// Timing follows the usual rules and models the one-cycle delays only where
// they are cheap: a timer started with N counts N+1 cycles from underflow to
// underflow, a start (or a forced load with start) takes one cycle before the
// counting begins, and the interrupt line goes active one cycle after the
// flag is set. Not modelled: the CNT pin (it reads high, so timer B in mode
// 11 counts like mode 10 and mode 01 never counts), the serial input and the
// 6526A differences.
type cia struct {
	ta, tb         uint16
	latchA, latchB uint16
	cra, crb       byte
	delayA, delayB uint8

	// icr holds the interrupt flags (bits 0-4), mask the enabled ones.
	icr, mask byte
	// line is the interrupt output: icr&mask as it was one cycle ago.
	line bool

	pra, prb, ddra, ddrb byte

	// PB6 and PB7 outputs of the timers: the toggle flip-flops and the
	// one-cycle pulses.
	pb6, pb7           bool
	pulseA, pulseB     bool
	sdr                byte
	sdrShift           uint8 // timer A underflows left until the byte is out
	underA, underAPrev bool

	tod tod
}

// ICR bits.
const (
	icrTA  = 1 << 0
	icrTB  = 1 << 1
	icrALM = 1 << 2
	icrSP  = 1 << 3
)

func (c *cia) reset() {
	*c = cia{ta: 0xFFFF, tb: 0xFFFF, latchA: 0xFFFF, latchB: 0xFFFF}
	c.tod.reset()
}

// tick advances the chip by one cycle.
func (c *cia) tick() {
	c.line = c.icr&c.mask&0x1F != 0
	c.pulseA, c.pulseB = false, false
	underA := false
	if c.cra&0x21 == 0x01 { // started, counting phi2
		if c.delayA > 0 {
			c.delayA--
		} else if c.ta == 0 {
			underA = true
			c.underflowA()
		} else {
			c.ta--
		}
	}
	if c.crb&0x01 != 0 {
		switch c.crb >> 5 & 3 {
		case 0: // phi2
			if c.delayB > 0 {
				c.delayB--
			} else if c.tb == 0 {
				c.underflowB()
			} else {
				c.tb--
			}
		case 2, 3: // underflows of timer A (CNT reads high)
			if c.delayB > 0 {
				c.delayB--
			} else if c.underAPrev {
				if c.tb == 0 {
					c.underflowB()
				} else {
					c.tb--
				}
			}
		}
	}
	// Timer B sees A's underflow a cycle later.
	c.underAPrev = underA
}

func (c *cia) underflowA() {
	c.ta = c.latchA
	c.icr |= icrTA
	c.pb6 = !c.pb6
	c.pulseA = true
	if c.cra&0x08 != 0 {
		c.cra &^= 0x01
	}
	if c.sdrShift > 0 && c.cra&0x40 != 0 {
		c.sdrShift--
		if c.sdrShift == 0 {
			c.icr |= icrSP
		}
	}
}

func (c *cia) underflowB() {
	c.tb = c.latchB
	c.icr |= icrTB
	c.pb7 = !c.pb7
	c.pulseB = true
	if c.crb&0x08 != 0 {
		c.crb &^= 0x01
	}
}

// todPulse is one pulse of the 50 Hz TOD input.
func (c *cia) todPulse() {
	if c.tod.pulse(c.cra&0x80 != 0) {
		c.icr |= icrALM
	}
}

// irq reports whether the interrupt output is active.
func (c *cia) irq() bool { return c.line }

// portA and portB return the output registers as the pins drive them
// (input bits are pulled up).
func (c *cia) portA() byte { return c.pra | ^c.ddra }

func (c *cia) portB() byte {
	v := c.prb | ^c.ddrb
	if c.cra&0x02 != 0 {
		v &^= 0x40
		if (c.cra&0x04 != 0 && c.pb6) || (c.cra&0x04 == 0 && c.pulseA) {
			v |= 0x40
		}
	}
	if c.crb&0x02 != 0 {
		v &^= 0x80
		if (c.crb&0x04 != 0 && c.pb7) || (c.crb&0x04 == 0 && c.pulseB) {
			v |= 0x80
		}
	}
	return v
}

// read returns a register; reading the ICR or the TOD has side effects.
// Ports are handled by the machine.
func (c *cia) read(r byte) byte {
	switch r & 0x0F {
	case 0x00:
		return c.portA()
	case 0x01:
		return c.portB()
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
		return c.tod.read(r & 3)
	case 0x0C:
		return c.sdr
	case 0x0D:
		v := c.icr & 0x1F
		if v&c.mask != 0 {
			v |= 0x80
		}
		c.icr = 0
		c.line = false
		return v
	case 0x0E:
		return c.cra &^ 0x10
	case 0x0F:
		return c.crb &^ 0x10
	}
	return 0
}

// peek reads a register without side effects.
func (c *cia) peek(r byte) byte {
	switch r & 0x0F {
	case 0x08, 0x09, 0x0A, 0x0B:
		return c.tod.peek(r & 3)
	case 0x0D:
		v := c.icr & 0x1F
		if v&c.mask != 0 {
			v |= 0x80
		}
		return v
	}
	return c.read(r)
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
		if c.cra&0x01 == 0 {
			c.ta = c.latchA
			if c.cra&0x08 != 0 { // one-shot: a write of the high byte starts it
				c.cra |= 0x01
				c.delayA = 1
			}
		}
	case 0x06:
		c.latchB = c.latchB&0xFF00 | uint16(v)
	case 0x07:
		c.latchB = c.latchB&0x00FF | uint16(v)<<8
		if c.crb&0x01 == 0 {
			c.tb = c.latchB
			if c.crb&0x08 != 0 {
				c.crb |= 0x01
				c.delayB = 1
			}
		}
	case 0x08, 0x09, 0x0A, 0x0B:
		c.tod.write(r&3, v, c.crb&0x80 != 0)
	case 0x0C:
		c.sdr = v
		if c.cra&0x40 != 0 {
			// Output mode: eight bits, one per two underflows of timer A.
			c.sdrShift = 16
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
			c.delayA = 1
			c.pb6 = true // the toggle output goes high at a start
		}
		c.cra = v &^ 0x10
	case 0x0F:
		if v&0x10 != 0 {
			c.tb = c.latchB
		}
		if v&1 != 0 && c.crb&1 == 0 {
			c.delayB = 1
			c.pb7 = true
		}
		c.crb = v &^ 0x10
	}
}

// tod is the time-of-day clock: BCD tenths, seconds, minutes and hours with
// the PM bit, counting pulses of the mains input (5 or 6 per tenth, after bit
// 7 of control register A). Reading the hours latches the four registers
// until the tenths are read; writing the hours stops the clock until the
// tenths are written; with bit 7 of control register B set the writes go to
// the alarm. At power on the clock reads 01:00:00.0 and is stopped.
type tod struct {
	clock, alarm, latch [4]byte // tenths, seconds, minutes, hours
	latched, stopped    bool
	pulses              uint8
}

func (t *tod) reset() {
	*t = tod{stopped: true}
	t.clock[3] = 0x01
}

// pulse counts one input pulse and reports whether the alarm matched.
func (t *tod) pulse(fifty bool) bool {
	if t.stopped {
		return false
	}
	t.pulses++
	per := uint8(6)
	if fifty {
		per = 5
	}
	if t.pulses < per {
		return false
	}
	t.pulses = 0
	t.tenth()
	return t.clock == t.alarm
}

// bcdInc adds one to a BCD byte and wraps to 0 at limit.
func bcdInc(v, limit byte) (byte, bool) {
	lo, hi := v&0x0F+1, v>>4
	if lo > 9 {
		lo = 0
		hi++
	}
	n := hi<<4 | lo
	if n >= limit {
		return 0, true
	}
	return n, false
}

func (t *tod) tenth() {
	t.clock[0]++
	if t.clock[0] <= 9 {
		return
	}
	t.clock[0] = 0
	var carry bool
	if t.clock[1], carry = bcdInc(t.clock[1], 0x60); !carry {
		return
	}
	if t.clock[2], carry = bcdInc(t.clock[2], 0x60); !carry {
		return
	}
	h := t.clock[3]
	pm := h & 0x80
	switch h & 0x1F {
	case 0x11:
		t.clock[3] = 0x12 | pm ^ 0x80
	case 0x12:
		t.clock[3] = 0x01 | pm
	case 0x09:
		t.clock[3] = 0x10 | pm
	default:
		t.clock[3] = (h&0x1F + 1) | pm
	}
}

func todMask(r byte, v byte) byte {
	switch r {
	case 0:
		return v & 0x0F
	case 1, 2:
		return v & 0x7F
	}
	return v & 0x9F
}

func (t *tod) peek(r byte) byte {
	if t.latched {
		return todMask(r, t.latch[r])
	}
	return todMask(r, t.clock[r])
}

func (t *tod) read(r byte) byte {
	if r == 3 && !t.latched {
		t.latch, t.latched = t.clock, true
	}
	v := t.peek(r)
	if r == 0 {
		t.latched = false
	}
	return v
}

func (t *tod) write(r, v byte, alarm bool) {
	v = todMask(r, v)
	if alarm {
		t.alarm[r] = v
		return
	}
	switch r {
	case 3:
		if v&0x1F == 0x12 {
			v ^= 0x80 // writing 12 flips AM/PM
		}
		t.stopped = true
	case 0:
		t.stopped = false
		t.pulses = 0
	}
	t.clock[r] = v
}
