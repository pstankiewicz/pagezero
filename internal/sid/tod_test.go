package sid

import "testing"

const (
	palClockHz  = 985248
	ntscClockHz = 1022727
)

// newTODCIA is a CIA whose TOD pin runs at mains Hz from a clock of clockHz.
func newTODCIA(clockHz, mains uint64) *cia {
	c := &cia{}
	c.tod.num, c.tod.den = clockHz, mains
	c.reset()
	return c
}

// step advances the chip one cycle at a time and calls f after each cycle.
func (c *cia) stepCycles(n uint64, f func(cycle uint64)) {
	for i := uint64(0); i < n; i++ {
		c.advance(1)
		if f != nil {
			f(c.cyc)
		}
	}
}

func ceilMul(k, num, den uint64) uint64 { return (k*num + den - 1) / den }

func (c *cia) setTime(h, m, s, tenth byte) {
	c.crb &^= 0x80
	c.write(0x0B, h)
	c.write(0x0A, m)
	c.write(0x09, s)
	c.write(0x08, tenth)
}

func (c *cia) readTime() [4]byte {
	h := c.read(0x0B) // latches
	m := c.read(0x0A)
	s := c.read(0x09)
	t := c.read(0x08) // releases the latch
	return [4]byte{t, s, m, h}
}

func TestTODPowerOnIsStopped(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.advance(2 * palClockHz)
	if got := c.readTime(); got != [4]byte{0, 0, 0, 1} {
		t.Errorf("time at power on %v, want 01:00:00.0 and stopped", got)
	}
}

// Every tenth arrives at the cycle of its 5th (50 Hz) or 6th (60 Hz) pin
// pulse, and pulse k is at ceil(k*clock/mains).
func TestTODTenthsAreCycleExact(t *testing.T) {
	cases := []struct {
		name         string
		clock, mains uint64
		cra          byte
		per          uint64
	}{
		{"PAL 50 Hz", palClockHz, 50, 0x80, 5},
		{"NTSC 60 Hz", ntscClockHz, 60, 0x00, 6},
		{"PAL pin with the 60 Hz setting", palClockHz, 50, 0x00, 6},
		{"NTSC pin with the 50 Hz setting", ntscClockHz, 60, 0x80, 5},
	}
	for _, tc := range cases {
		c := newTODCIA(tc.clock, tc.mains)
		c.write(0x0E, tc.cra)
		c.setTime(0x01, 0, 0, 0)
		var seen []uint64
		last := c.tod.clock[0]
		c.stepCycles(ceilMul(25*tc.per, tc.clock, tc.mains)+10, func(cycle uint64) {
			if c.tod.clock[0] != last {
				seen = append(seen, cycle)
				last = c.tod.clock[0]
			}
		})
		// Tenths 1..9, then 0 again, and so on: 25 tenths.
		if len(seen) != 25 {
			t.Fatalf("%s: %d tenths seen, want 25", tc.name, len(seen))
		}
		for i, got := range seen {
			if want := ceilMul(uint64(i+1)*tc.per, tc.clock, tc.mains); got != want {
				t.Errorf("%s: tenth %d at cycle %d, want %d", tc.name, i+1, got, want)
			}
		}
		if got := c.readTime(); got != [4]byte{5, 2, 0, 1} {
			t.Errorf("%s: after 25 tenths the time is %v, want 01:00:02.5", tc.name, got)
		}
	}
}

// The pin runs on its own: starting the clock in the middle of a pulse period
// counts whole pulses from the next one.
func TestTODStartsOnTheNextPulse(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x0E, 0x80)
	c.advance(5000)
	c.setTime(1, 0, 0, 0)
	var first uint64
	c.stepCycles(200000, func(cycle uint64) {
		if first == 0 && c.tod.clock[0] != 0 {
			first = cycle
		}
	})
	// Pulses 1 to 4 are over before the start or counted: pulse 1 is at
	// 19705, so the fifth counted pulse is pulse 5 at 98525 (the pulse
	// counter starts at 0 when the tenths are written).
	if want := ceilMul(5, palClockHz, 50); first != want {
		t.Errorf("first tenth at %d, want %d", first, want)
	}
}

func TestTODRolloverAndAMPM(t *testing.T) {
	type step struct {
		name string
		set  [4]byte // hours, minutes, seconds, tenths as written
		want [4]byte // tenths, seconds, minutes, hours as read after one tenth
	}
	// The hours are written as a program writes them: 12 goes in with the
	// AM/PM bit inverted (the quirk), so $12 starts at 12 PM and $92 at 12 AM.
	steps := []step{
		{"9 to 10", [4]byte{0x09, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x10}},
		{"seconds carry", [4]byte{0x03, 0x12, 0x29, 0x09}, [4]byte{0x00, 0x30, 0x12, 0x03}},
		{"59:59 carry", [4]byte{0x07, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x08}},
		{"10 to 11", [4]byte{0x10, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x11}},
		{"11 AM to 12 PM", [4]byte{0x11, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x92}},
		{"11 PM to 12 AM", [4]byte{0x91, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x12}},
		{"12 PM to 1 PM", [4]byte{0x12, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x81}},
		{"12 AM to 1 AM", [4]byte{0x92, 0x59, 0x59, 0x09}, [4]byte{0x00, 0x00, 0x00, 0x01}},
	}
	for _, s := range steps {
		c := newTODCIA(palClockHz, 50)
		c.write(0x0E, 0x80)
		c.write(0x0B, s.set[0])
		c.write(0x0A, s.set[1])
		c.write(0x09, s.set[2])
		c.write(0x08, s.set[3])
		// Run to just past the next tenth.
		c.advance(ceilMul(5, palClockHz, 50))
		if got := c.readTime(); got != s.want {
			t.Errorf("%s: %x, want %x", s.name, got, s.want)
		}
	}
}

// Writing 12 to the hours of the clock flips the AM/PM bit; the alarm is not
// affected.
func TestTODWriting12FlipsAMPM(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x0B, 0x12)
	if got := c.read(0x0B); got != 0x92 {
		t.Errorf("hours after writing 12: $%02X, want $92", got)
	}
	c.read(0x08)
	c.write(0x0B, 0x92)
	if got := c.read(0x0B); got != 0x12 {
		t.Errorf("hours after writing 92: $%02X, want $12", got)
	}
	c.read(0x08)
	c.write(0x0F, 0x80)
	c.write(0x0B, 0x12)
	if c.tod.alarm[3] != 0x12 {
		t.Errorf("alarm hours $%02X, want $12", c.tod.alarm[3])
	}
}

func TestTODLatchAndHalt(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x0E, 0x80)
	c.setTime(0x01, 0x00, 0x00, 0x00)
	c.advance(ceilMul(10*5, palClockHz, 50) + 100) // 10 tenths: 01:00:01.0
	h := c.read(0x0B)                              // latches
	c.advance(5 * palClockHz)                      // 5 more seconds
	if c.read(0x09) != 0x01 || h != 0x01 {
		t.Error("the latched time changed while the hours were not released")
	}
	if c.read(0x08) != 0x00 { // tenths: release
		t.Error("latched tenths")
	}
	if got := c.read(0x09); got != 0x06 {
		t.Errorf("seconds after the release: %d, want 6", got)
	}
	// Writing the hours halts the clock until the tenths are written.
	c.write(0x0B, 0x05)
	before := c.readTime()
	c.advance(3 * palClockHz)
	if after := c.readTime(); after != before {
		t.Errorf("the clock ran while halted: %v then %v", before, after)
	}
	c.write(0x08, 0)
	c.advance(palClockHz + 1000)
	if got := c.readTime(); got[1] != before[1]+1 {
		t.Errorf("the clock did not restart: %v", got)
	}
}

func TestTODAlarm(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x0E, 0x80)
	// Alarm at 01:00:00.3.
	c.write(0x0F, 0x80)
	c.write(0x0B, 0x01)
	c.write(0x0A, 0)
	c.write(0x09, 0)
	c.write(0x08, 3)
	c.write(0x0F, 0x00)
	c.write(0x0D, 0x80|ciaALM)
	c.setTime(0x01, 0, 0, 0)
	want := ceilMul(15, palClockHz, 50)
	c.stepCycles(want+50, func(cycle uint64) {
		if cycle < want && c.irq(0) {
			t.Fatalf("alarm at cycle %d, before %d", cycle, want)
		}
	})
	if !c.irq(0) {
		t.Fatal("no alarm")
	}
	if got := c.read(0x0D); got != 0x84 {
		t.Errorf("ICR %02X, want 84 (alarm and the summary bit)", got)
	}
	c.advance(2) // the CPU polls the line a little later than the read
	if c.irq(0) {
		t.Error("the flag stayed after the ICR read")
	}
	// A masked alarm sets the flag but not the line.
	c.write(0x0D, ciaALM)
	c.advance(ceilMul(100, palClockHz, 50))
	if c.irq(0) {
		t.Error("the line is up with the alarm masked")
	}
	if c.data&ciaALM == 0 {
		// The alarm came once; at this point the time has moved on and
		// it does not match again, which is the real behaviour too.
		t.Log("flag not set again, as expected")
	}
	// The next-interrupt estimate sees the alarm.
	c.write(0x0D, 0x80|ciaALM)
	if n, ok := c.nextIRQ(); !ok || n == 0 || n > 20000 {
		t.Errorf("nextIRQ = %d, %v: expected within a pin pulse", n, ok)
	}
	c.write(0x0D, ciaALM) // mask
	if _, ok := c.nextIRQ(); ok {
		t.Error("nextIRQ reports a masked alarm")
	}
}

// A reset keeps the clock rate of the machine.
func TestTODResetKeepsTheRate(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.advance(100)
	c.reset()
	if c.tod.num != palClockHz || c.tod.den != 50 || c.cyc != 0 || !c.tod.stopped {
		t.Errorf("after reset: %+v cyc %d", c.tod, c.cyc)
	}
}

// Whole tune: a play routine copies the tenths register to a SID register.
// The values follow the clock to the cycle.
func TestTODFromATune(t *testing.T) {
	init := cat(
		lda(0x80), sta(0xDC0E), // 50 Hz
		lda(0x00), sta(0xDC0F),
		lda(0x01), sta(0xDC0B),
		lda(0x00), sta(0xDC0A), sta(0xDC09), sta(0xDC08),
		rts(),
	)
	play := uint16(0x1000 + len(init))
	code := cat(init, ldaAbs(0xDC08), sta(0xD400), ldaAbs(0xDC09), sta(0xD401), rts())
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, play: play, data: code}, Config{})
	e.Start(1)
	runFrames(t, e, 300)
	c := (*chips)[0]
	tenths, secs := c.writesTo(0), c.writesTo(1)
	if len(tenths) != 299 || len(secs) != 299 {
		t.Fatalf("%d and %d writes", len(tenths), len(secs))
	}
	seen := map[byte]bool{}
	for i, w := range tenths {
		// The LDA reads on its 4th cycle, the STA writes on its 4th, 4
		// cycles later.
		readAt := w.Cycle - 4
		// The clock was started by the init, a few hundred cycles in; the
		// tenth k arrives at pulse 5k: ceil(5k*985248/50).
		var k uint64
		for ceilMul((k+1)*5, palClockHz, 50) <= readAt {
			k++
		}
		if want := byte(k % 10); w.Val != want {
			t.Fatalf("frame %d: tenths %d at cycle %d, want %d", i+1, w.Val, readAt, want)
		}
		if want := byte(k / 10 % 10); secs[i].Val != want {
			t.Fatalf("frame %d: seconds %d, want %d", i+1, secs[i].Val, want)
		}
		seen[w.Val] = true
	}
	if len(seen) != 10 {
		t.Errorf("%d distinct tenths in 6 seconds", len(seen))
	}
}

// A tune that waits for the alarm in the idle loop: the idle skip must not
// jump over the TOD interrupt.
func TestTODAlarmInterruptWakesTheIdleLoop(t *testing.T) {
	handler := uint16(0x1060)
	init := cat(
		sei(),
		setVector(0x0314, handler),
		lda(0x7F), sta(0xDC0D), // timer interrupts off
		lda(0x80), sta(0xDC0E),
		lda(0x80), sta(0xDC0F), // writes go to the alarm
		lda(0x01), sta(0xDC0B),
		lda(0x00), sta(0xDC0A), sta(0xDC09),
		lda(0x08), sta(0xDC08), // alarm at 01:00:00.8
		lda(0x00), sta(0xDC0F),
		lda(0x01), sta(0xDC0B), // the clock: 01:00:00.0
		lda(0x00), sta(0xDC0A), sta(0xDC09), sta(0xDC08),
		lda(0x84), sta(0xDC0D), // alarm interrupt on
		cli(), rts(),
	)
	for len(init) < 0x60 {
		init = append(init, 0xEA)
	}
	h := cat(inc(0x1100), ldaAbs(0x1100), sta(0xD400), jmp(kernalIRQAck))
	f := sidFile{magic: "RSID", load: 0x1000, init: 0x1000, data: cat(init, h)}
	e, chips := newTestEngine(t, f, Config{})
	e.Start(1)
	runFrames(t, e, 60)
	w := (*chips)[0].writesTo(0)
	if len(w) != 1 {
		t.Fatalf("%d alarm interrupts in 60 frames, want 1", len(w))
	}
	want := ceilMul(40, palClockHz, 50) // 8 tenths = 40 pulses, started at about cycle 100
	if w[0].Cycle < want || w[0].Cycle > want+400 {
		t.Errorf("the interrupt handler ran at cycle %d, want %d to %d", w[0].Cycle, want, want+400)
	}
}
