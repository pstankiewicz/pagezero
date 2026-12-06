package sid

import "testing"

// A PSID tune with a play address whose init points the KERNAL's IRQ vector
// at $0314 to its own routine plays through that routine, and the driver does
// not call the play address, as with libsidplayfp's and VICE's drivers (they
// set $0314 before init and leave the interrupt to the KERNAL). Blood_n_Guts
// does this: its play address leads to a routine that ends with RTI, which
// jammed when the driver called it with JSR.
func TestPSIDInitOwnsTheIRQVector(t *testing.T) {
	const handler = 0x1040
	initCode := cat(lda(0), sta(0x1100), setVector(0x0314, handler), rts())
	play := cat(lda(0xEE), sta(0xD401), rts())
	data := make([]byte, 0x60)
	copy(data, initCode)
	copy(data[0x30:], play)
	copy(data[0x40:], cat(inc(0x1100), ldaAbs(0x1100), sta(0xD400), jmp(kernalIRQAck)))
	for _, speed := range []uint32{0, 1} {
		f := sidFile{load: 0x1000, init: 0x1000, play: 0x1030, speed: speed, data: data}
		e, chips := newTestEngine(t, f, Config{})
		if err := e.Start(1); err != nil {
			t.Fatal(err)
		}
		runFrames(t, e, 10)
		c := (*chips)[0]
		if n := len(c.writesTo(1)); n != 0 {
			t.Errorf("speed %d: the play address ran %d times", speed, n)
		}
		if n := len(c.writesTo(0)); n < 9 {
			t.Errorf("speed %d: the tune's own routine ran %d times in 10 frames", speed, n)
		}
	}
	// Without the tune's vector the play address runs once a frame.
	f := sidFile{load: 0x1000, init: 0x1000, play: 0x1030, data: cat(rts(), make([]byte, 0x2F), play)}
	e, chips := newTestEngine(t, f, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 10)
	if n := len((*chips)[0].writesTo(1)); n != 9 {
		t.Errorf("the play address ran %d times in 10 frames, want 9", n)
	}
}

// A PSID tune loaded under the KERNAL, with init and play there ($01 = $35
// for both), and its own bytes at the KERNAL's IRQ exit $EA81: the driver
// idles with $01 = $37 and leaves its handler itself, as psiddrv does
// (Commodorella_Eduskuntaan and 593 others jammed at $EA81 and around when
// the handler left through $EA81, which was the tune's RAM).
func TestPSIDUnderTheKERNAL(t *testing.T) {
	code := cat(rts(), lda(0x01), sta(0xD400), rts()) // init $E000, play $E001
	data := make([]byte, 0x0B00)
	for i := range data {
		data[i] = 0x02 // JAM
	}
	copy(data, code)
	for _, speed := range []uint32{0, 1} {
		f := sidFile{load: 0xE000, init: 0xE000, play: 0xE001, speed: speed, data: data}
		e, chips := newTestEngine(t, f, Config{})
		if err := e.Start(1); err != nil {
			t.Fatal(err)
		}
		runFrames(t, e, 10)
		if n := len((*chips)[0].writesTo(0)); n < 9 {
			t.Errorf("speed %d: play ran %d times in 10 frames", speed, n)
		}
	}
}
