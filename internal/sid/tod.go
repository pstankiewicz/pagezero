package sid

// The time-of-day clock of a MOS 6526.
//
// Four BCD registers (tenths, seconds, minutes, hours with an AM/PM bit)
// count pulses on the chip's TOD pin, which the C64 feeds from the mains
// frequency: 50 Hz on a PAL machine, 60 Hz on an NTSC one. Bit 7 of control
// register A says how many pulses make a tenth of a second, 5 (50 Hz) or 6
// (60 Hz); a mismatch with the machine makes the clock run fast or slow, as
// on the real thing.
//
// The pin is a free-running source: pulse k arrives at cycle
// ceil(k * clock / mains), computed with integers, so the clock is exact over
// any span and the same on every platform.
//
// Behaviour of the chip that is modelled: reading the hours latches all four
// registers until the tenths are read; writing the hours stops the clock until
// the tenths are written; bit 7 of control register B sends writes to the
// alarm registers instead; the alarm flag (ICR bit 2) is set when the clock
// equals the alarm after a count; writing 12 to the hours of the clock flips
// the AM/PM bit (a known quirk of the chip). At power on the clock reads
// 01:00:00.0 and is stopped, as libsidplayfp has it.

type tod struct {
	clock, alarm, latch [4]byte // tenths, seconds, minutes, hours
	latched             bool
	stopped             bool
	pulses              uint8  // pin pulses since the last tenth
	k                   uint64 // pin pulses so far
	num, den            uint64 // cycles per second, pulses per second
	next                uint64 // cycle of pulse k+1
}

func (t *tod) reset(num, den uint64) {
	*t = tod{num: num, den: den, stopped: true}
	t.clock[3] = 0x01
	if den != 0 {
		t.next = ceilDiv(num, den)
	}
}

func ceilDiv(a, b uint64) uint64 { return (a + b - 1) / b }

// pulseCycle is the cycle at which pin pulse k arrives.
func (t *tod) pulseCycle(k uint64) uint64 { return ceilDiv(k*t.num, t.den) }

// todAdvance delivers the pin pulses up to the current cycle.
func (c *cia) todAdvance() {
	t := &c.tod
	if t.den == 0 {
		return
	}
	for t.next <= c.cyc {
		t.k++
		t.next = t.pulseCycle(t.k + 1)
		if t.stopped {
			continue
		}
		t.pulses++
		per := uint8(6)
		if c.cra&0x80 != 0 {
			per = 5
		}
		if t.pulses >= per {
			t.pulses = 0
			c.todTenth()
		}
	}
}

// todNextPulse returns the cycles until the next pin pulse, if the clock is
// counting.
func (c *cia) todNextPulse() (uint64, bool) {
	t := &c.tod
	if t.den == 0 || t.stopped {
		return 0, false
	}
	if t.next <= c.cyc {
		return 1, true
	}
	return t.next - c.cyc, true
}

func bcdInc(v, limit byte) (byte, bool) {
	lo := v&0x0F + 1
	hi := v >> 4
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

// todTenth adds a tenth of a second.
func (c *cia) todTenth() {
	t := &c.tod
	t.clock[0]++
	if t.clock[0] > 9 {
		t.clock[0] = 0
		var carry bool
		t.clock[1], carry = bcdInc(t.clock[1], 0x60)
		if carry {
			t.clock[2], carry = bcdInc(t.clock[2], 0x60)
			if carry {
				c.todHour()
			}
		}
	}
	if t.clock == t.alarm {
		c.data |= ciaALM
		c.raise(c.t)
	}
}

// todHour adds an hour: 12 AM/PM, then 1, up to 12 where the PM bit flips
// when 11 turns to 12.
func (c *cia) todHour() {
	h := &c.tod.clock[3]
	pm := *h & 0x80
	switch *h & 0x1F {
	case 0x11:
		*h = 0x12 | pm ^ 0x80
	case 0x12:
		*h = 0x01 | pm
	case 0x09:
		*h = 0x10 | pm
	default:
		*h = (*h&0x1F + 1) | pm
	}
}

func (c *cia) todRead(r byte) byte {
	t := &c.tod
	if r == 3 && !t.latched {
		t.latch = t.clock
		t.latched = true
	}
	v := t.clock[r]
	if t.latched {
		v = t.latch[r]
	}
	if r == 0 {
		t.latched = false
	}
	switch r {
	case 0:
		return v & 0x0F
	case 1, 2:
		return v & 0x7F
	}
	return v & 0x9F
}

func (c *cia) todWrite(r, v byte) {
	t := &c.tod
	switch r {
	case 0:
		v &= 0x0F
	case 1, 2:
		v &= 0x7F
	default:
		v &= 0x9F
	}
	if c.crb&0x80 != 0 {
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
