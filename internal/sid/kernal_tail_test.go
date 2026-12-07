package sid

import "testing"

// Many RSID tunes (HVSC 85 has dozens, from one player) hook the IRQ vector at
// $0314 and leave their routine with JMP $EA7B, the tail of the KERNAL's own
// IRQ routine (keyboard scan, acknowledge CIA 1, pull the registers, RTI).
// Without a routine there the CPU ran into zeros, took a BRK each time and
// climbed the stack until it jammed.
func TestJumpToTheKernalIRQTail(t *testing.T) {
	const base, handler = 0x1000, 0x1020
	code := cat(
		sei(),
		lda(handler&0xFF), sta(0x0314), lda(handler>>8), sta(0x0315),
		cli(),
		rts(),
	)
	for len(code) < handler-base {
		code = append(code, 0xEA)
	}
	code = cat(code, inc(0x0300), jmp(0xEA7B))
	e, _ := newTestEngine(t, sidFile{magic: "RSID", load: base, init: base, data: code}, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 10)
	// The KERNAL's timer interrupt comes at about 60 Hz, 1.2 times per PAL frame.
	if n := e.m.ram[0x0300]; n < 10 || n > 13 {
		t.Errorf("the handler ran %d times in 10 frames, want about 12", n)
	}
}
