package sid

import (
	"testing"

	"pagezero/internal/machine"
)

// recBus sits between the CPU and the machine and records the cycle of every
// bus access (after the machine has held the CPU, if it did).
type recBus struct {
	m      *c64
	reads  []uint64
	writes []uint64
}

func (b *recBus) Read(a uint16) byte {
	v := b.m.Read(a)
	b.reads = append(b.reads, b.m.cpu.Cycles)
	return v
}

func (b *recBus) Write(a uint16, v byte) {
	b.m.Write(a, v)
	b.writes = append(b.writes, b.m.cpu.Cycles)
}

func vicMachine(pal bool) (*c64, *recBus, machine.Timing) {
	t, clock, mains := machine.C64.PAL, uint64(palClockHz), uint64(50)
	if !pal {
		t, clock, mains = machine.C64.NTSC, ntscClockHz, 60
	}
	m := newC64(t.CyclesPerFrame(), t.CyclesPerLine, clock, mains)
	b := &recBus{m: m}
	m.cpu.Bus = b
	return m, b, t
}

// runTo runs code (loaded at $1000) with the CPU starting at cycle start,
// until the cycle counter passes stop.
func runTo(m *c64, b *recBus, code []byte, start, stop uint64) {
	copy(m.ram[0x1000:], code)
	m.cpu.PC = 0x1000
	m.cpu.Cycles = start
	for m.cpu.Cycles < stop {
		m.sync()
		m.cpu.Step()
	}
}

// nopSled is a long run of NOPs: one read per cycle.
func nopSled(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = 0xEA
	}
	return b
}

// readsIn returns the cycle counts of the reads in [from, to).
func readsIn(b *recBus, from, to uint64) map[uint64]bool {
	out := map[uint64]bool{}
	for _, c := range b.reads {
		if c >= from && c < to {
			out[c] = true
		}
	}
	return out
}

// lineStartOf is the cycle count before the first cycle of a raster line of
// the first frame: cycle c (1-based) of the line is access number ls+c.
func lineStartOf(t machine.Timing, line int) uint64 { return uint64(line * t.CyclesPerLine) }

// lineReads returns which cycles (1 to the line length) of a line have a CPU
// read.
func lineReads(b *recBus, t machine.Timing, line int) map[int]bool {
	ls := lineStartOf(t, line)
	out := map[int]bool{}
	for c := range readsIn(b, ls+1, ls+uint64(t.CyclesPerLine)+1) {
		out[int(c-ls)] = true
	}
	return out
}

// heldCycles lists the cycles of a line without a CPU read.
func heldCycles(b *recBus, t machine.Timing, line int) []int {
	r := lineReads(b, t, line)
	var h []int
	for c := 1; c <= t.CyclesPerLine; c++ {
		if !r[c] {
			h = append(h, c)
		}
	}
	return h
}

func TestBadlineStealsCycles12To54(t *testing.T) {
	for _, pal := range []bool{true, false} {
		m, b, tm := vicMachine(pal)
		m.vic[0x11] = 0x1B // DEN, YSCROLL 3: badlines at $33, $3B ...
		cl := tm.CyclesPerLine
		runTo(m, b, nopSled(0x800), lineStartOf(tm, 0x33)-20, lineStartOf(tm, 0x35))
		h := heldCycles(b, tm, 0x33)
		// Cycles 12 to 54 are the VIC's: 43 cycles, no read in them and a
		// read in every other cycle.
		if len(h) != 43 || h[0] != 12 || h[42] != 54 {
			t.Errorf("pal=%v: cycles without a read in the badline: %v", pal, h)
		}
		if len(lineReads(b, tm, 0x33)) != cl-43 {
			t.Errorf("pal=%v: %d reads in a badline, want %d", pal, len(lineReads(b, tm, 0x33)), cl-43)
		}
		if h := heldCycles(b, tm, 0x34); len(h) != 0 {
			t.Errorf("pal=%v: the next line is held at %v", pal, h)
		}
	}
}

// The CPU may write while BA is low for the first three cycles and stops at
// its first read.
func TestBadlineLetsWritesThroughAndHoldsReads(t *testing.T) {
	m, b, tm := vicMachine(true)
	m.vic[0x11] = 0x1B
	bad := lineStartOf(tm, 0x33)
	// STA $0400 is 4 cycles with the write last. An instruction that starts
	// after cycle 8 reads in cycles 9, 10 and 11 and writes in cycle 12, the
	// first cycle BA is low.
	code := []byte{}
	for i := 0; i < 400; i++ {
		code = append(code, 0x8D, 0x00, 0x04)
	}
	runTo(m, b, code, bad+8, bad+80)
	var wr []uint64
	for _, c := range b.writes {
		if c > bad && c <= bad+63 {
			wr = append(wr, c-bad)
		}
	}
	if len(wr) < 2 || wr[0] != 12 {
		t.Fatalf("writes in the badline at cycles %v, want the first at 12 (not held)", wr)
	}
	// The next instruction's opcode read is held to cycle 55.
	r := lineReads(b, tm, 0x33)
	for c := 13; c < 55; c++ {
		if r[c] {
			t.Errorf("read in cycle %d, inside the held span", c)
		}
	}
	if !r[55] {
		t.Error("no read in cycle 55")
	}
	for _, c := range wr[1:] {
		if c < 55 {
			t.Errorf("write in cycle %d inside the held span", c)
		}
	}
}

func TestBadlineConditions(t *testing.T) {
	m, b, tm := vicMachine(true)
	m.vic[0x11] = 0x1B
	runTo(m, b, nopSled(0x4000), lineStartOf(tm, 0x2B), lineStartOf(tm, 0xFF))
	for line := 0x2C; line <= 0xFB; line++ {
		want := line >= 0x30 && line <= 0xF7 && line&7 == 3
		if got := len(heldCycles(b, tm, line)) != 0; got != want {
			t.Errorf("line $%02X: held %v, want %v", line, got, want)
		}
	}
}

// DEN must be set in line $30; setting it later in the frame does nothing
// until the next frame.
func TestBadlineNeedsDENInLine30(t *testing.T) {
	m, b, tm := vicMachine(true)
	m.vic[0x11] = 0x0B // DEN clear, YSCROLL 3
	runTo(m, b, nopSled(0x4000), lineStartOf(tm, 0x2E), lineStartOf(tm, 0x40)+3)
	m.Write(0xD011, 0x1B) // DEN on in line $40
	runTo(m, b, nopSled(0x4000), m.cpu.Cycles, lineStartOf(tm, 0xF0))
	for _, line := range []int{0x43, 0x4B, 0xE3} {
		if h := heldCycles(b, tm, line); len(h) != 0 {
			t.Errorf("badline in line $%02X of a frame whose line $30 had DEN clear", line)
		}
	}
	// The next frame: DEN is set during line $30, so the badlines come.
	next := uint64(tm.CyclesPerFrame())
	runTo(m, b, nopSled(0x4000), m.cpu.Cycles, next+lineStartOf(tm, 0x50))
	for _, line := range []int{0x33, 0x43} {
		ls := next + lineStartOf(tm, line)
		if n := len(readsIn(b, ls+1, ls+uint64(tm.CyclesPerLine)+1)); n != tm.CyclesPerLine-43 {
			t.Errorf("line $%02X of the next frame has %d reads, want %d", line, n, tm.CyclesPerLine-43)
		}
	}
}

// Raising YSCROLL into the line's number inside the line makes it a badline
// from the next cycle on.
func TestBadlineFromAYScrollWriteInsideTheLine(t *testing.T) {
	m, b, tm := vicMachine(true)
	m.vic[0x11] = 0x18 // DEN, YSCROLL 0: line $35 is not a badline
	line := lineStartOf(tm, 0x35)
	runTo(m, b, nopSled(0x1000), line-10, line+20)
	m.Write(0xD011, 0x1D) // YSCROLL 5
	at := int(m.cpu.Cycles - line)
	runTo(m, b, nopSled(0x1000), m.cpu.Cycles, line+90)
	r := lineReads(b, tm, 0x35)
	for c := at + 1; c < 55; c++ {
		if r[c] {
			t.Fatalf("read in cycle %d after the write in cycle %d", c, at)
		}
	}
	if !r[55] || !r[at-1] {
		t.Errorf("reads at 55 and %d: %v %v", at-1, r[55], r[at-1])
	}
}

// A sprite takes 2 cycles of its own and BA goes low 3 cycles before. Sprite
// n is read in cycles 58+2n and 59+2n (PAL) or 59+2n and 60+2n (NTSC, as
// x64sc: TestVICEColorRAM), the last five (NTSC: four) in the next line.
func TestSpriteDMAStalls(t *testing.T) {
	for _, pal := range []bool{true, false} {
		m, b, tm := vicMachine(pal)
		first := 58
		if !pal {
			first = 59
		}
		m.vic[0x11] = 0x00 // no badlines
		m.vic[0x15] = 0x01 // sprite 0
		m.vic[0x01] = 100  // its Y: DMA from line 100
		runTo(m, b, nopSled(0x4000), lineStartOf(tm, 98), lineStartOf(tm, 130))
		h := heldCycles(b, tm, 100)
		if len(h) != 5 || h[0] != first-3 || h[4] != first+1 {
			t.Errorf("pal=%v: held cycles in line 100: %v, want %d..%d", pal, h, first-3, first+1)
		}
		// 21 lines of DMA: 100 to 120.
		lines := 0
		for l := 98; l < 130; l++ {
			if len(heldCycles(b, tm, l)) != 0 {
				lines++
				if l < 100 || l > 120 {
					t.Errorf("pal=%v: DMA in line %d", pal, l)
				}
			}
		}
		if lines != 21 {
			t.Errorf("pal=%v: %d lines with sprite DMA, want 21", pal, lines)
		}
	}
}

func TestSpriteDMAOfAllSpritesAndYExpansion(t *testing.T) {
	m, b, tm := vicMachine(true)
	m.vic[0x15] = 0xFF
	for n := 0; n < 8; n++ {
		m.vic[1+2*n] = 100
	}
	runTo(m, b, nopSled(0x4000), lineStartOf(tm, 98), lineStartOf(tm, 106))
	// Eight sprites: BA low from cycle 55, and the data of sprite 7 ends in
	// cycle 73, which is cycle 10 of the next line: 19 cycles in all.
	if h := heldCycles(b, tm, 100); len(h) != 9 || h[0] != 55 || h[8] != 63 {
		t.Errorf("held cycles in line 100: %v, want 55..63", h)
	}
	// Line 101: cycles 1 to 10 for sprites 3 to 7 of line 100 and 55 to 63 of
	// its own.
	if h := heldCycles(b, tm, 101); len(h) != 10+9 || h[0] != 1 || h[9] != 10 || h[10] != 55 {
		t.Errorf("held cycles in line 101: %v, want 1..10 and 55..63", h)
	}

	// Y expansion: every line twice, 42 lines.
	m, b, tm = vicMachine(true)
	m.vic[0x15], m.vic[0x17], m.vic[0x01] = 0x01, 0x01, 100
	runTo(m, b, nopSled(0x4000), lineStartOf(tm, 98), lineStartOf(tm, 160))
	lines := 0
	for l := 98; l < 160; l++ {
		if len(heldCycles(b, tm, l)) != 0 {
			lines++
		}
	}
	if lines != 42 {
		t.Errorf("%d lines with DMA for an expanded sprite, want 42", lines)
	}
}

// A badline with sprites stalls the CPU through cycle 54 and on: the spans
// join.
func TestBadlineAndSpriteSpansJoin(t *testing.T) {
	m, b, tm := vicMachine(true)
	m.vic[0x11] = 0x1B
	m.vic[0x15], m.vic[0x01] = 0x01, 0x33 // sprite 0 in badline $33
	runTo(m, b, nopSled(0x1000), lineStartOf(tm, 0x32), lineStartOf(tm, 0x35))
	h := heldCycles(b, tm, 0x33)
	if len(h) != 59-12+1 || h[0] != 12 || h[len(h)-1] != 59 {
		t.Errorf("held cycles %v, want 12..59 in one piece", h)
	}
}

// Skipping the idle loop must give the same cycles as running it: the loop
// stops before a stall and runs through it.
func TestIdleSkipAgreesWithRunningTheLoopThroughStalls(t *testing.T) {
	// The CIA 1 latch moves the interrupts against the badlines, so that
	// some of them come right at the start of a held span (a skip that ended
	// on the first held cycle took Barbie_Girl's interrupt a cycle early).
	for latch := uint16(0x4025); latch < 0x4025+24; latch++ {
		handler := uint16(0x1040)
		init := cat(
			sei(),
			setVector(0x0314, handler),
			lda(0x1B), sta(0xD011), // screen on: badlines
			lda(0x07), sta(0xD015), // three sprites
			lda(50), sta(0xD001), lda(60), sta(0xD003), lda(70), sta(0xD005),
			lda(0x00), sta(0xD017),
			lda(byte(latch)), sta(0xDC04), lda(byte(latch>>8)), sta(0xDC05),
			cli(), rts(),
		)
		for len(init) < 0x40 {
			init = append(init, 0xEA)
		}
		h := cat(inc(0x1100), ldaAbs(0x1100), sta(0xD400), jmp(kernalIRQAck))
		f := sidFile{magic: "RSID", load: 0x1000, init: 0x1000, data: cat(init, h)}

		run := func(skip bool) []fakeWrite {
			e, chips := newTestEngine(t, f, Config{})
			e.Start(1)
			if !skip {
				e.idle = 0xFFFF // never matches: every instruction is run
			}
			runFrames(t, e, 12)
			return (*chips)[0].writesTo(0)
		}
		a, b := run(true), run(false)
		if len(a) != len(b) || len(a) < 10 {
			t.Fatalf("latch %04X: %d and %d interrupts", latch, len(a), len(b))
		}
		for i := range a {
			if a[i].Cycle != b[i].Cycle {
				t.Fatalf("latch %04X: interrupt %d at cycle %d with the skip, %d without", latch, i, a[i].Cycle, b[i].Cycle)
			}
		}
	}
}

// The interrupt that comes in a badline is held: the KERNAL entry stub is
// stopped at its first read after cycle 11 and goes on in cycle 55, so the
// handler's write comes later than with the screen off by the cycles that
// were left of the held span.
func TestInterruptInABadlineWaitsForTheStall(t *testing.T) {
	handler := uint16(0x1030)
	first := func(d011 byte) []uint64 {
		init := cat(
			sei(),
			setVector(0x0314, handler),
			lda(0x7F), sta(0xDC0D),
			lda(0x33), sta(0xD012), // raster line $33: a badline with D011 $1B
			lda(d011), sta(0xD011),
			lda(0x01), sta(0xD01A),
			cli(), rts(),
		)
		for len(init) < 0x30 {
			init = append(init, 0xEA)
		}
		h := cat(sta(0xD400), lda(0x01), sta(0xD019), jmp(kernalIRQExit))
		f := sidFile{magic: "RSID", load: 0x1000, init: 0x1000, data: cat(init, h)}
		e, chips := newTestEngine(t, f, Config{})
		e.Start(1)
		runFrames(t, e, 4)
		var out []uint64
		for _, w := range (*chips)[0].writesTo(0) {
			out = append(out, w.Cycle%palFrame)
		}
		return out
	}
	on, off := first(0x1B), first(0x0B)
	if len(on) < 3 || len(on) != len(off) {
		t.Fatalf("%d and %d interrupts", len(on), len(off))
	}
	ls := lineStartOf(machine.C64.PAL, 0x33)
	for i := range on {
		if off[i] < ls || off[i] > ls+60 {
			t.Fatalf("control: the handler wrote %d cycles into line $33", int64(off[i])-int64(ls))
		}
		// With the screen off the write is before cycle 55 or soon after; with
		// it on the entry stub is held in cycles 12 to 54, so the write comes
		// at least 20 cycles later.
		if d := on[i] - off[i]; on[i] < ls+55 || d < 20 || d > 45 {
			t.Errorf("interrupt %d: the write is at cycle %d of the line with a badline and %d without", i, on[i]-ls, off[i]-ls)
		}
	}
}
