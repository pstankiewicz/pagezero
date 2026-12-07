package sid

import "testing"

// A raster-stabilising trick of real tunes, with invented data (found with
// HVSC 85, "Deep_Kiss": the tune jammed because the model never took this
// NMI): CIA 2 timer A is started as a one-shot with a latch of 4, its NMI is
// enabled in the next instruction, and BIT $DD0D follows. The flag shows one
// cycle after the underflow and the CPU polls in the second last cycle of an
// instruction, so with a latch of 4 the NMI comes after the instruction
// after the BIT (a real VICE does the same; row "L04 g0 bit" of
// TestVICECrossNMI), and with a latch of 5 the BIT reads the flag away before
// the line can go low and there is no NMI at all (row "L05 g0 bit").
func nmiTrickTune(latch byte) (sidFile, uint16) {
	const base = 0x1000
	handler := uint16(base + 0x80)
	code := cat(
		sei(),
		lda(0x35), staZP(0x01), // the vector in RAM
		lda(byte(handler)), sta(0xFFFA), lda(byte(handler>>8)), sta(0xFFFB),
		lda(0x7F), sta(0xDD0D), ldaAbs(0xDD0D),
		lda(latch), sta(0xDD04), lda(0), sta(0xDD05),
		lda(0x81), ldx(0x19),
		stx(0xDD0E), // start, one-shot, force load
		sta(0xDD0D), // enable the NMI of timer A
	)
	bit := uint16(base + len(code))
	code = cat(code,
		[]byte{0x2C, 0x0D, 0xDD}, // BIT $DD0D
		nop(), nop(), nop(), nop(), nop(), nop(), nop(), nop(),
		lda(0xAA), sta(0x0302), // reached when no NMI came
		rts(),
	)
	for len(code) < 0x80 {
		code = append(code, 0xEA)
	}
	// The NMI routine drops the frame of the NMI (P, PCL, PCH) as the tune
	// does, after it has noted the return address.
	code = cat(code,
		[]byte{0xBA},       // TSX
		[]byte{0xBD, 2, 1}, // LDA $0102,X: PCL
		sta(0x0300),
		[]byte{0xBD, 3, 1}, // LDA $0103,X: PCH
		sta(0x0301),
		pla(), pla(), pla(),
		lda(0x55), sta(0x0302),
		rts(),
	)
	return sidFile{load: base, init: base, data: code}, bit
}

func TestNMITrickLatch4TakesTheNMIAfterTheNextInstruction(t *testing.T) {
	f, bit := nmiTrickTune(4)
	e, _ := newTestEngine(t, f, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 3)
	if got := e.m.ram[0x0302]; got != 0x55 {
		t.Fatalf("the NMI routine did not run (marker %02x)", got)
	}
	ret := uint16(e.m.ram[0x0300]) | uint16(e.m.ram[0x0301])<<8
	if ret != bit+4 {
		t.Errorf("the NMI came after $%04X, want after the instruction at $%04X (BIT is 3 bytes, then a NOP)", ret, bit+3)
	}
}

func TestNMITrickLatch5IsReadAwayByTheBIT(t *testing.T) {
	f, _ := nmiTrickTune(5)
	e, _ := newTestEngine(t, f, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 3)
	if got := e.m.ram[0x0302]; got != 0xAA {
		t.Errorf("marker %02x: an NMI came (or the code did not run), but the BIT read the flag before it could cause one", got)
	}
}

// The IRQ of CIA 1 follows the same cycle rule as the NMI of CIA 2, with
// rows taken from VICE (x64sc, PAL and NTSC agree; TestVICECrossIRQ compares
// all 585 variants with a real one): the CPU sees the line two cycles after it
// went active, a read that takes it away in the last cycle of the
// instruction is too late, and a mask cleared one cycle after the line went
// active still lets the IRQ come, one instruction later.
func TestIRQTimingRowsOfVICE(t *testing.T) {
	rows := []struct {
		v    probeVariant
		want string
	}{
		{probeVariant{2, 0, "bit", false}, "n=1 ret=+3 cycles=32"},
		{probeVariant{4, 0, "bit", false}, "n=0"},
		{probeVariant{4, 0, "rd", false}, "n=0"},
		{probeVariant{4, 0, "nop2", false}, "n=1 ret=+3 cycles=34"},
		{probeVariant{6, 0, "bit", false}, "n=1 ret=+5 cycles=36"},
		{probeVariant{6, 0, "dis", false}, "n=1 ret=+6 cycles=36"},
		{probeVariant{8, 0, "dis", false}, "n=0"},
		{probeVariant{8, 0, "nop+dis", false}, "n=1 ret=+7 cycles=38"},
		{probeVariant{8, 1, "dis", false}, "n=1 ret=+6 cycles=38"},
	}
	vs := make([]probeVariant, len(rows))
	for i, r := range rows {
		vs[i] = r.v
	}
	prg, flights := probeProgram(vs, true)
	for _, pal := range []bool{true, false} {
		got := modelProbe(t, prg, len(vs), pal)
		for i, r := range rows {
			if g := probeText(got[6*i:6*i+6], flights[i]); g != r.want {
				t.Errorf("pal=%v latch %d gap %d %s: %s, VICE has %s", pal, r.v.latch, r.v.gap, r.v.flight, g, r.want)
			}
		}
	}
}
