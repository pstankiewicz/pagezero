package sid

import "testing"

// The serial data register of a CIA gives back what was written to it (in the
// input mode of the shift register). Found with HVSC 85 ("Artillery
// (credits)"): the tune's digi player ends its interrupt routine with
// JMP $DD0C after it wrote $40 there, so that the CPU executes an RTI out of
// the chip; a register that read 0 made it a BRK, which entered the tune's
// IRQ routine at every sample and left the music standing still.
func TestCIASerialRegisterReadsBack(t *testing.T) {
	var c cia
	c.reset()
	if got := c.read(0x0C); got != 0 {
		t.Errorf("SDR after reset: %02X, want 0", got)
	}
	for _, v := range []byte{0x40, 0xA5, 0x00} {
		c.write(0x0C, v)
		if got := c.read(0x0C); got != v {
			t.Errorf("SDR wrote %02X, read %02X", v, got)
		}
	}
}

// The same with invented code: init pushes a return frame for RTI and jumps
// into the chip's register; the RTI there must land at the pushed address.
func TestJumpIntoSerialRegisterIsAnRTI(t *testing.T) {
	const base, after = 0x1000, 0x1020
	code := cat(
		lda(0x40), sta(0xDD0C), // $DD0C now reads as RTI
		lda(after>>8), pha(), lda(after&0xFF), pha(), // return address
		lda(0x00), pha(), // status
		jmp(0xDD0C),
	)
	for len(code) < after-base {
		code = append(code, 0xEA)
	}
	code = cat(code, lda(0x77), sta(0x0300), rts())
	e, _ := newTestEngine(t, sidFile{load: base, init: base, data: code}, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 2)
	if got := e.m.ram[0x0300]; got != 0x77 {
		t.Errorf("marker %02X: the RTI out of $DD0C did not return to the pushed address", got)
	}
}
