package vicii

import (
	"context"
	"testing"
)

// Tests against facts that do not need a real VICE: the numbers of Bauer's
// article and of the documented behaviour of the chip. The comparison with
// VICE itself is in vice_test.go.

func TestTimingFacts(t *testing.T) {
	p, n := TimingFor(PAL), TimingFor(NTSC)
	if p.Cycles != 63 || p.Lines != 312 || p.CyclesPerFrame() != 19656 {
		t.Errorf("PAL %+v", p)
	}
	if n.Cycles != 65 || n.Lines != 263 || n.CyclesPerFrame() != 17095 {
		t.Errorf("NTSC %+v", n)
	}
}

func TestTickWalksTheFrame(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		c := NewChip(v)
		tm := c.Timing()
		for f := 0; f < 2; f++ {
			for l := 0; l < tm.Lines; l++ {
				for x := 1; x <= tm.Cycles; x++ {
					cy := c.Tick()
					if int(cy.Line) != l || int(cy.X) != x || c.Frame() != f {
						t.Fatalf("%v: tick at frame %d line %d x %d is %d:%d:%d", v, f, l, x, c.Frame(), cy.Line, cy.X)
					}
				}
			}
		}
	}
}

const nopLoopSrc = `* = $c000
start sei
loop  nop
      jmp loop
`

// stalledIn returns the cycles of a line in which the CPU was held.
func stalledIn(m *Machine, line int) (first, last, n int) {
	for x := 1; x <= m.rec.Timing.Cycles; x++ {
		if at(m, line, x).CPU == CPUStalled {
			if n == 0 {
				first = x
			}
			last = x
			n++
		}
	}
	return
}

// A bad line holds the CPU from cycle 12 (BA low three cycles before the
// first c-access in 15) to cycle 54: 40 c-accesses and 3 cycles of lead, 43 in
// all; the CPU has 20 of the 63 cycles (Bauer 3.5, 3.6.3).
func TestBadlineStun(t *testing.T) {
	m, _ := run(t, PAL, nopLoopSrc, 2, 1)
	if m.WriteInAEC != 0 {
		t.Errorf("%d writes came while AEC was low", m.WriteInAEC)
	}
	bad := 0
	for l := 0; l < 312; l++ {
		first, last, n := stalledIn(m, l)
		isBad := l >= 0x30 && l <= 0xF7 && l&7 == 3 // YSCROLL is 3 after boot
		switch {
		case isBad:
			bad++
			if first != 12 || last != 54 || n != 43 {
				t.Errorf("line %d: stalled %d..%d (%d cycles), want 12..54 (43)", l, first, last, n)
			}
			ran := 0
			for x := 1; x <= 63; x++ {
				if s := at(m, l, x).CPU; s == CPURead || s == CPUWrite {
					ran++
				}
			}
			if ran != 20 {
				t.Errorf("line %d: the CPU ran %d cycles, want 20", l, ran)
			}
		case n != 0:
			t.Errorf("line %d: %d stalled cycles in a line without a bad line", l, n)
		}
	}
	if bad != 25 {
		t.Errorf("%d bad lines, want 25", bad)
	}
}

func TestBadlineNeedsDEN(t *testing.T) {
	m, _ := run(t, PAL, `* = $c000
start sei
      lda #$0b
      sta $d011
loop  nop
      jmp loop
`, 2, 1)
	for l := 0; l < 312; l++ {
		if _, _, n := stalledIn(m, l); n != 0 {
			t.Fatalf("line %d is stalled with DEN off", l)
		}
	}
}

// The cycles a CPU that only reads loses to sprite DMA: BA is low three cycles
// before the first of the two s-accesses of each sprite, so one sprite holds
// the CPU for 5 cycles and every further neighbour for 2 more; with all eight
// the CPU gets 63-19 = 44 cycles of a line (Bauer 2.4.3, 3.8.1).
func TestSpriteDMAStolenCycles(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		L := TimingFor(v).Cycles
		for k := 1; k <= 8; k++ {
			mask := byte(1<<k - 1)
			src := "* = $c000\nstart sei\n lda #$18\n sta $d011\n lda #$" + hex2(mask) + "\n sta $d015\n"
			for n := 0; n < 8; n++ {
				src += " lda #100\n sta $d0" + hex2(byte(1+2*n)) + "\n"
			}
			src += "loop nop\n jmp loop\n"
			m, _ := run(t, v, src, 2, 1)
			// A line in the middle of the display of all the sprites.
			total := 0
			for x := 1; x <= L; x++ {
				if at(m, 110, x).CPU == CPUStalled {
					total++
				}
			}
			if want := 3 + 2*k; total != want {
				t.Errorf("%v: %d sprites stall %d cycles of a line, want %d", v, k, total, want)
			}
		}
	}
}

func hex2(b byte) string { return string("0123456789abcdef"[b>>4]) + string("0123456789abcdef"[b&15]) }

// Sprite DMA starts at the line of the Y coordinate and lasts 21 lines.
func TestSpriteDMALines(t *testing.T) {
	m, _ := run(t, PAL, `* = $c000
start sei
      lda #$18
      sta $d011
      lda #100
      sta $d001
      lda #1
      sta $d015
loop  nop
      jmp loop
`, 2, 1)
	var dma []int
	for l := 0; l < 312; l++ {
		if at(m, l, 58).VIC.DMA&1 != 0 {
			dma = append(dma, l)
		}
	}
	if len(dma) != 21 || dma[0] != 100 || dma[20] != 120 {
		t.Errorf("sprite 0 has DMA on lines %v, want 100..120", dma)
	}
}

// The raster flag is set in cycle 1 of its line, in line 0 in cycle 2
// (Bauer 3.6.3, 3.12).
func TestRasterFlagCycle(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		for _, line := range []int{0, 1, 100, 200} {
			c := NewChip(v)
			c.Write(RegRaster, byte(line))
			c.Write(RegCtrl1, 0x1B)
			tm := c.Timing()
			found := 0
			for i := 0; i < tm.CyclesPerFrame()*2; i++ {
				cy := c.Tick()
				if cy.Has(FlagRasterIRQ) {
					found++
					want := 1
					if line == 0 {
						want = 2
					}
					if int(cy.Line) != line || int(cy.X) != want {
						t.Errorf("%v: flag for line %d set at %d:%d, want %d:%d", v, line, cy.Line, cy.X, line, want)
					}
				}
			}
			if found != 2 {
				t.Errorf("%v line %d: %d interrupts in two frames", v, line, found)
			}
		}
	}
}

// A raster interrupt taken from a loop of 3-cycle JMPs enters its handler in
// cycle 10 to 12: the line is active from cycle 1, the 6510 polls it in the
// second last cycle of an instruction, the interrupted instruction ends in
// cycle 2 to 4 and the entry takes 7 cycles.
func TestRasterIRQLatency(t *testing.T) {
	src := `* = $0801
 !byte $0b, $08, $0a, $00, $9e, $32, $30, $36, $31, $00, $00, $00
start sei
 lda #$35
 sta $01
 lda #$7f
 sta $dc0d
 lda #<irq
 sta $fffe
 lda #>irq
 sta $ffff
 lda #100
 sta $d012
 lda #1
 sta $d01a
 lda #$ff
 sta $d019
 cli
loop jmp loop
irq lda #$ff
 sta $d019
 rti
`
	m, lab := run(t, PAL, src, 2, 1)
	first := -1
	for i := range m.rec.Instrs {
		in := &m.rec.Instrs[i]
		if in.PC == uint16(lab["irq"]) {
			c := m.rec.Cycles[in.Start-m.rec.FirstCycle]
			if c.VIC.Line == 100 {
				first = int(c.VIC.X)
			}
		}
	}
	if first < 10 || first > 12 {
		t.Errorf("the handler starts in cycle %d of line 100, want 10 to 12", first)
	}
}

// The double interrupt (stable raster) makes the code that follows start at the
// same cycle of its line whatever the main loop was doing; one delay more
// loses the stability. The probe takes the first interrupt in cycles 3, 4 and 5.
func TestStableRaster(t *testing.T) {
	for _, v := range []Variant{PAL, NTSC} {
		pos := func(delay int) map[[2]int]bool {
			m, lab := run(t, v, probeSourcePre(49, delay, stablePre(v), noBadline, repeat(sample, 4)), 0, 12)
			set := map[[2]int]bool{}
			for i := range m.rec.Instrs {
				in := &m.rec.Instrs[i]
				if in.PC == uint16(lab["stable"]) {
					c := m.rec.Cycles[in.Start-m.rec.FirstCycle]
					set[[2]int{int(c.VIC.Line), int(c.VIC.X)}] = true
				}
			}
			return set
		}
		if got := pos(stableDelay(v)); len(got) != 1 {
			t.Errorf("%v: the stable code starts at %v, want one cycle", v, got)
		}
		if got := pos(stableDelay(v) + 1); len(got) < 2 {
			t.Errorf("%v: a wrong delay should leave jitter, got %v", v, got)
		}
	}
}

// Opening and keeping the side borders (Bauer 3.14.1). The shapes are the
// ones real VICE shows (vice_test.go, TestVICEBorder).
func TestSideBorders(t *testing.T) {
	r := func(w int) []borderWrite { return []borderWrite{{w, true}, {w + 4, false}} }
	l := func(w int) []borderWrite { return []borderWrite{{6, true}, {w, false}} }
	lines := [][]borderWrite{r(54), r(55), r(56), r(57), l(16), l(17), l(18)}
	want := []borderShape{{32, 41}, {32, 41}, {32, 0}, {0, 32}, {32, 32}, {-1, -1}, {39, 32}}
	for _, v := range []Variant{PAL, NTSC} {
		m, _ := run(t, v, borderProgram(t, v, lines), 5, 1)
		for i, w := range want {
			if got := modelShape(m, 52+i); got != w {
				t.Errorf("%v line %d: shape %+v, want %+v", v, 52+i, got, w)
			}
		}
	}
}

// Clearing RSEL after the comparison for 24 rows (line 247) and before the one
// for 25 rows (line 251) keeps the vertical border flip-flop clear, so the
// bottom border does not close and stays open in line 255 (Bauer 3.14.1).
func TestBottomBorderOpens(t *testing.T) {
	src := func(open bool) string {
		s := `* = $c000
start sei
again lda #$1b
      sta $d011
`
		if open {
			s += `w1    lda $d012
      cmp #249
      bne w1
      lda #$13
      sta $d011
`
		}
		return s + `w2    lda $d012
      cmp #253
      bne w2
      jmp again
`
	}
	for _, open := range []bool{false, true} {
		m, _ := run(t, PAL, src(open), 2, 1)
		if got := at(m, 255, 40).VIC.Has(FlagVBorder); got == open {
			t.Errorf("trick %v: the vertical border flip-flop in line 255 is %v", open, got)
		}
		if at(m, 240, 40).VIC.Has(FlagVBorder) {
			t.Errorf("trick %v: line 240 is in the border", open)
		}
	}
}

// A YSCROLL write in the middle of a line that makes it a bad line starts the
// stall in the next cycle, with no lead and with the c-accesses still ending
// in cycle 54 (the "DMA delay", Bauer 3.14.6).
func TestDMADelayStartsNextCycle(t *testing.T) {
	m, _ := run(t, PAL, `* = $c000
start sei
again lda #$18
      sta $d011
w     lda $d012
      cmp #51
      bne w
      ldx #3
d     dex
      bne d
      lda #$1b
      sta $d011
      lda #$18
      sta $d011
      jmp again
`, 2, 1)
	wx := 0
	for _, w := range m.rec.Writes {
		if w.Reg == 0x11 && w.Value == 0x1B && w.Line == 51 {
			wx = int(w.X)
			break
		}
	}
	first, last, n := stalledIn(m, 51)
	if wx < 16 || first != wx+1 || last != 54 || n != 54-wx {
		t.Errorf("write in cycle %d, stalled %d..%d (%d cycles): want %d..54", wx, first, last, n, wx+1)
	}
}

func TestSystemIRQ(t *testing.T) {
	prg, _ := assemble(t, `* = $c000
start cli
loop  nop
      jmp loop
`)
	m := NewMachine(Options{Variant: PAL, RecordFrom: 0, RecordFrames: 4})
	if _, err := m.LoadPRG(prg, 0xC000); err != nil {
		t.Fatal(err)
	}
	if err := m.RunFrames(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := 0
	var at0 []uint64
	for _, in := range m.rec.Instrs {
		if in.Interrupt {
			n++
			at0 = append(at0, in.Start)
		}
	}
	if n < 4 || n > 5 {
		t.Fatalf("%d system interrupts in four frames (78624 cycles), want 4", n)
	}
	// The timer period is latch+1; the start of the handler moves by the
	// length of the instruction that was cut short.
	for i := 1; i < len(at0); i++ {
		if d := int(at0[i] - at0[i-1]); d < 0x4025+1-3 || d > 0x4025+1+3 {
			t.Errorf("interrupts %d cycles apart, want %d +-3", d, 0x4025+1)
		}
	}
}

func TestLoadPRGSys(t *testing.T) {
	prg := []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0, 0xea}
	m := NewMachine(Options{})
	pc, err := m.LoadPRG(prg, 0)
	if err != nil || pc != 2061 || m.CPU.PC != 2061 {
		t.Errorf("start %d, %v", pc, err)
	}
	if _, err := m.LoadPRG([]byte{1}, 0); err == nil {
		t.Error("a program of one byte loaded")
	}
}
