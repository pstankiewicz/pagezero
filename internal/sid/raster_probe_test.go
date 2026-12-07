package sid

import (
	"testing"

	"pagezero/internal/machine"
)

// cycleGen writes straight-line 6502 code at $1000 and counts its cycles, so
// that a store can be put at an exact cycle. The code runs with the
// interrupts off and the VIC at rest (no badlines, no sprites): nothing
// stalls the CPU.
type cycleGen struct {
	code []byte
	now  uint64 // the cycles done when the next instruction starts
}

func (g *cycleGen) pc() uint16 { return 0x1000 + uint16(len(g.code)) }

func (g *cycleGen) emit(cycles int, b ...byte) {
	g.code = append(g.code, b...)
	g.now += uint64(cycles)
}

// delay spends n cycles (n != 1).
func (g *cycleGen) delay(n int) {
	if n == 1 || n < 0 {
		panic("cycleGen: no delay of that length")
	}
	for n >= 40 {
		// LDX #a; DEX; BNE back: 2 + 5a - 1 cycles (6a with the branch
		// crossing a page).
		cross := 0
		if (g.pc()+2)&0xFF00 != (g.pc()+5)&0xFF00 {
			cross = 1
		}
		per := 5 + cross
		a := min(255, (n-1-2-cross)/per)
		if r := n - (2 + a*per - 1 - cross); r == 1 {
			a--
		}
		g.emit(2+a*per-1-cross, 0xA2, byte(a), 0xCA, 0xD0, 0xFD)
		n -= 2 + a*per - 1 - cross
	}
	if n%2 == 1 {
		g.emit(3, 0xA5, 0x02) // LDA $02
		n -= 3
	}
	for ; n > 0; n -= 2 {
		g.emit(2, 0xEA)
	}
}

// storeAt stores v at addr (STA abs) with the write in cycle w.
func (g *cycleGen) storeAt(addr uint16, v byte, w uint64) {
	start := w - 4 - 2 // LDA #v, then STA's four cycles
	if start < g.now || start == g.now+1 {
		panic("cycleGen: the store comes too early")
	}
	g.delay(int(start - g.now))
	g.emit(2, 0xA9, v)
	g.emit(4, 0x8D, byte(addr), byte(addr>>8))
}

// store stores v at addr now.
func (g *cycleGen) store(addr uint16, v byte) {
	g.emit(2, 0xA9, v)
	g.emit(4, 0x8D, byte(addr), byte(addr>>8))
}

// copyReg reads addr and stores it in the SID register reg.
func (g *cycleGen) copyReg(addr uint16, reg byte) {
	g.emit(4, 0xAD, byte(addr), byte(addr>>8))
	g.emit(4, 0x8D, reg, 0xD4)
}

// initStart is the cycle at which a probe tune's init routine starts: the
// engine is asked with a tune whose init stores at once.
func initStart(t *testing.T, ntsc bool, roms *ROMs) uint64 {
	t.Helper()
	var g cycleGen
	g.store(0xD400, 0)
	g.emit(3, 0x4C, 0x06, 0x10) // JMP *
	_, w, err := engineTraceErr(t, psidProbeImage(g.code, rts(), ntsc), 1, 1, roms)
	if err != nil || len(w) == 0 {
		t.Fatalf("no write: %v", err)
	}
	return w[0].cycle - 6
}

// TestVICERasterCompareWriteCycles puts writes of the raster compare at
// every cycle around a line start, with the interrupts off, and reads the
// raster flag right after: a write that makes the compare match the line
// the raster is in sets it (x64sc compares in every cycle), one that ends a
// match in time keeps the line start from setting it. Cases: $FE to 5 around
// the start of line 5 and of line 6 (the end of line 5), 6 to $FE around the
// start of line 6, $105 to 5 through $D011 around the start of line 6, $FE to
// 0 around the start of line 0 and of line 1, and 0 to $FE around the start
// of line 0.
func TestVICERasterCompareWriteCycles(t *testing.T) {
	type sweep struct {
		reg        uint16
		before, v  byte
		d011       byte // $D011 before (bit 7: bit 8 of the compare)
		line       int  // the line around whose start the write goes
		lineBefore int  // the line in which the old compare is set
	}
	sweeps := []sweep{
		{reg: 0xD012, before: 0xFE, v: 5, line: 5, lineBefore: 2},
		{reg: 0xD012, before: 0xFE, v: 5, line: 6, lineBefore: 2},
		{reg: 0xD012, before: 6, v: 0xFE, line: 6, lineBefore: 2},
		{reg: 0xD011, before: 5, d011: 0x80, v: 0x00, line: 6, lineBefore: 2},
		{reg: 0xD012, before: 0xFE, v: 0, line: 0, lineBefore: -4},
		{reg: 0xD012, before: 0xFE, v: 0, line: 1, lineBefore: -4},
		{reg: 0xD012, before: 0, v: 0xFE, line: 0, lineBefore: -4},
	}
	const span = 6 // writes from 6 cycles before the line start to 6 after
	build := func(t *testing.T, ntsc bool, roms *ROMs) ([]byte, []byte) {
		tm := machine.C64.PAL
		if ntsc {
			tm = machine.C64.NTSC
		}
		frame, perLine := uint64(tm.CyclesPerFrame()), uint64(tm.CyclesPerLine)
		g := cycleGen{now: initStart(t, ntsc, roms)}
		g.emit(2, 0x78) // SEI (the driver's is on already)
		reg := byte(0)
		f := uint64(1) // the frame of the next sweep step
		for _, s := range sweeps {
			for off := -span; off <= span; off++ {
				ls := f*frame + uint64(s.line)*perLine // line start: cycle ls+1 is its first
				// The old compare, set a few lines before (no match there),
				// then the flag acknowledged.
				setAt := int64(f*frame) + int64(s.lineBefore)*int64(perLine) + 10
				g.storeAt(0xD011, s.d011, uint64(setAt))
				g.store(0xD012, s.before)
				g.store(0xD019, 0x01)
				w := uint64(int64(ls) + 1 + int64(off)) // the cycle of the write
				g.storeAt(s.reg, s.v, w)
				g.copyReg(0xD019, reg%0x19)
				reg++
				// Back to no match and no flag before the next step.
				g.store(0xD011, 0)
				g.store(0xD012, 0xFE)
				f++
			}
		}
		g.store(0xD418, 0xA5) // the end
		g.emit(3, 0x4C, byte(g.pc()), byte(g.pc()>>8))
		return g.code, rts()
	}
	psidProbeBuild(t, build, len(sweeps)*(2*span+1)+4, nil)
}
