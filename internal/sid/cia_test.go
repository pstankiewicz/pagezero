package sid

import "testing"

// A timer takes one cycle to start, as VICE shows (see vice_cross_test.go).
func TestCIATimerStartsOneCycleLate(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x04, 3)
	c.write(0x05, 0)
	c.write(0x0D, 0x81)
	c.write(0x0E, 0x11) // start, force load
	if c.ta != 3 {
		t.Fatalf("counter %d after the force load", c.ta)
	}
	c.advance(1)
	if c.ta != 3 {
		t.Errorf("the counter moved in the start cycle: %d", c.ta)
	}
	if n, ok := c.nextIRQ(); !ok || n != 4 {
		t.Errorf("nextIRQ = %d, %v, want 4 (the counter is 3: four cycles to the underflow)", n, ok)
	}
	c.advance(3)
	if c.irq(0) {
		t.Error("underflow one cycle early")
	}
	c.advance(1) // the underflow
	if c.irq(0) {
		t.Error("the flag is visible in the cycle of the underflow; VICE shows it one cycle later")
	}
	c.advance(1)
	if c.irq(0) || c.data&ciaTA == 0 {
		t.Errorf("one cycle after the underflow the flag is set (%v) but the CPU does not see the line yet (%v)", c.data&ciaTA != 0, c.irq(0))
	}
	c.advance(1)
	if c.irq(0) {
		t.Error("the CPU sees the line two cycles after the underflow; it needs three")
	}
	c.advance(1)
	if !c.irq(0) {
		t.Error("the CPU does not see the line two cycles after it went active (three cycles after the underflow)")
	}
	// A running timer that is written again does not lose a cycle.
	c.read(0x0D)
	c.write(0x0E, 0x11) // start again from the latch, in the middle of a run
	c.advance(2)
	c.write(0x0E, 0x01)
	before := c.ta
	c.advance(1)
	if c.ta != before-1 {
		t.Errorf("a rewrite of the running timer delayed it: %d to %d", before, c.ta)
	}
}
