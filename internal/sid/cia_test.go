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

// A start without a force load takes one cycle less than one with it, and the
// two timers start independently (measured in VICE, TestVICECIAReads).
func TestCIAStartDelays(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x04, 3)
	c.write(0x05, 0)
	c.write(0x0E, 0x01)
	if n, ok := c.nextA(); !ok || n != 4 {
		t.Errorf("a start without a force load: underflow in %d cycles, want 4", n)
	}
	c.write(0x0E, 0x00)
	c.write(0x0E, 0x11)
	if n, ok := c.nextA(); !ok || n != 5 {
		t.Errorf("a start with a force load: underflow in %d cycles, want 5", n)
	}

	// Starting timer B does not stall the running timer A.
	c = newTODCIA(palClockHz, 50)
	c.write(0x04, 100)
	c.write(0x05, 0)
	c.write(0x0E, 0x01)
	c.advance(5)
	before := c.ta
	c.write(0x06, 50)
	c.write(0x07, 0)
	c.write(0x0F, 0x11)
	c.advance(1)
	if c.ta != before-1 {
		t.Errorf("timer A moved from %d to %d in a cycle while B started, want %d", before, c.ta, before-1)
	}
	if c.tb != 50 {
		t.Errorf("timer B counted in the cycle it takes to start: %d", c.tb)
	}
	c.advance(1)
	if c.tb != 49 {
		t.Errorf("timer B after its start cycle: %d, want 49", c.tb)
	}
}

// A read of a counter gives the value of two cycles ago, and a counter that
// is at 0 reads as the latch (VICE: the sequence 3, 2, 1, 3, 3, 2, 1, 3 of a
// timer with the latch 3).
func TestCIAReadLagsTwoCycles(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x04, 3)
	c.write(0x05, 0)
	c.write(0x0E, 0x01) // starts to count at once
	var got []byte
	for i := 0; i < 10; i++ {
		c.advance(1)
		got = append(got, c.read(0x04))
	}
	want := []byte{3, 3, 2, 1, 3, 3, 2, 1, 3, 3}
	if string(got) != string(want) {
		t.Errorf("reads of a timer with the latch 3: %v, want %v", got, want)
	}
}

// Bit 7 of the ICR stays set when the mask is cleared after the interrupt
// happened, until the register is read (VICE: the NMI routine of Power_at_Sea
// writes $7F to $DD0D and reads $81 back).
func TestCIAICRBit7SurvivesMaskClear(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x04, 3)
	c.write(0x05, 0)
	c.write(0x0D, 0x81)
	c.write(0x0E, 0x11)
	c.advance(10)
	c.write(0x0D, 0x7F)
	if v := c.read(0x0D); v != 0x81 {
		t.Errorf("ICR after the mask was cleared: $%02X, want $81", v)
	}
	if v := c.read(0x0D); v != 0 {
		t.Errorf("second read of the ICR: $%02X, want 0", v)
	}
	// A flag that was never enabled does not set bit 7.
	c.advance(10000)
	if v := c.read(0x0D); v != 0x01 {
		t.Errorf("ICR with the flag set and the mask clear: $%02X, want $01", v)
	}
}

// An IRQ that has been active for a while stays active when the mask is cleared,
// until the ICR is read (VICE; Eternal leaves the KERNAL timer interrupt pending
// behind SEI, clears the mask and takes the interrupt at its CLI).
func TestCIAIRQStaysAfterMaskClear(t *testing.T) {
	c := newTODCIA(palClockHz, 50)
	c.write(0x04, 3)
	c.write(0x05, 0)
	c.write(0x0D, 0x81)
	c.write(0x0E, 0x11)
	c.advance(100)
	if !c.irq(0) {
		t.Fatal("the interrupt is not active")
	}
	c.write(0x0D, 0x7F)
	if !c.irq(0) {
		t.Error("the interrupt went away with the mask")
	}
	c.advance(1000)
	if !c.irq(0) {
		t.Error("the interrupt went away later")
	}
	c.read(0x0D)
	if c.irq(0) {
		t.Error("the interrupt stays after the ICR was read")
	}
}
