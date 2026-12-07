package sid

import "testing"

// The NMI entry of the fake KERNAL is the real one, SEI and JMP ($0318): it
// saves no registers, so a tune's own NMI routine that pushes what it uses and
// ends with PLA and RTI returns to where it was. (A stub that saved the three
// registers first made such a routine return to the wrong place; found with
// real tunes of HVSC that run digis from NMI.)
func TestNMIEntryIsTheRealOne(t *testing.T) {
	e, _ := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, data: cat(rts())}, Config{})
	m := e.m
	if got := m.ram[kernalNMIEntry : kernalNMIEntry+4]; got[0] != 0x78 || got[1] != 0x6C || got[2] != 0x18 || got[3] != 0x03 {
		t.Errorf("NMI entry is % x, want SEI JMP ($0318)", got)
	}
	if v := uint16(m.ram[0x0318]) | uint16(m.ram[0x0319])<<8; v != kernalNMIAck {
		t.Errorf("$0318 is $%04X, want $%04X", v, kernalNMIAck)
	}
}

// With no NMI routine of the tune, an NMI of CIA 2 is taken by the default
// routine, which saves the registers, acknowledges the chip and returns: the
// play routine goes on and the stack does not drift.
func TestDefaultNMIRoutineReturns(t *testing.T) {
	play := uint16(0x1030)
	init := cat(
		sei(),
		lda(122), sta(0xDD04), lda(0), sta(0xDD05),
		lda(0x81), sta(0xDD0D),
		lda(0x01), sta(0xDD0E),
		rts(),
	)
	for len(init) < 0x30 {
		init = append(init, 0xEA)
	}
	pl := cat(incZP(0x02), ldaZP(0x02), sta(0xD418), rts())
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, play: play, data: cat(init, pl)}, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 20)
	w := (*chips)[0].writesTo(0x18)
	if len(w) < 19 || len(w) > 20 {
		t.Fatalf("%d play calls in 20 frames, want 19 or 20", len(w))
	}
	if sp := e.m.cpu.SP; sp < 0xF0 {
		t.Errorf("the stack pointer drifted to $%02X", sp)
	}
}
