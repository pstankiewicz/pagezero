package sid

// VIC-II bus timing: badlines and sprite DMA.
//
// The VIC borrows the bus from the CPU. When it needs the bus in the second
// clock phase it pulls BA low three cycles ahead; the CPU runs on for those
// three cycles only as long as it writes, and is held (RDY low) at its first
// read until the VIC lets go. This file models that, from the description of
// the chip by Christian Bauer ("The MOS 6567/6569 video controller (VIC-II)
// and its application in the Commodore 64", sections 3.5, 3.6.3 and 3.8.1):
//
//   - A badline is a raster line from $30 to $F7 whose low three bits equal
//     YSCROLL (the low bits of $D011), provided DEN was set during line $30.
//     In it the VIC fetches the video matrix in cycles 15 to 54 and holds BA
//     low from cycle 12: a CPU read in cycles 12 to 54 waits and happens in
//     cycle 55. A line therefore leaves the CPU 20 of its 63 (PAL) cycles.
//   - A sprite with DMA on takes two cycles for its data (and a pointer fetch
//     that costs nothing), with BA low three cycles before. Sprite n's data
//     is fetched in cycles 58+2n and 59+2n on a PAL line, 59+2n and 60+2n on
//     an NTSC line (x64sc, the CPU timing and the sprite pointers that
//     TestVICEColorRAM sees; it was 60+2n); sprites 3 to 7 (NTSC: 4 to 7)
//     fall in the first ten cycles of the next line. Whether a sprite has DMA is decided in cycles 55 and 56 by the
//     enable bit and the Y coordinate, and DMA ends when its data counter
//     reaches 63 (21 lines, 42 with Y expansion).
//
// Cycle numbers below are 1-based as in the description; the CPU cycle
// counter of the model starts a raster line at cycle 1.
//
// Not modelled: the VIC's display state and its effect on what is on the
// screen (nothing is drawn), the "DMA delay" tricks (a badline made by a
// YSCROLL write inside the line holds the CPU from the next cycle, which is
// right for the common cases), the exact raster IRQ cycle of line 0 and the
// per-chip differences of the 6567R56A (64 cycles per line).

// Events of a raster line, as 1-based cycle numbers. A cycle is a bus access
// of the CPU and the cycle counter says which: access number ls+c is cycle c
// of the line that starts at ls (a multiple of the line length), so a line
// holds the cycle counts ls+1 to ls+cyclesLine.
const (
	vicEvBadline = 12 // BA goes low on a badline
	vicEvMCBase  = 16 // sprite MCBASE update, DMA off at 63
	vicEvDMA1    = 55 // sprite DMA check
	vicEvDMA2    = 56 // second check, Y expansion flip-flop
	vicEvMCLoad  = 58 // MC loaded, three s-accesses counted
	vicBadEnd    = 55 // the cycle the CPU goes on after a badline
)

var vicEvents = [...]uint64{vicEvBadline, vicEvMCBase, vicEvDMA1, vicEvDMA2, vicEvMCLoad}

// baWin is a span of cycles [from, to) in which the VIC holds the bus.
type baWin struct{ from, to uint64 }

const never = ^uint64(0)

// vicState is the VIC-II timing state.
type vicState struct {
	line      int    // raster line the state is for
	lineStart uint64 // cycle count before the first cycle of the line
	lineEnd   uint64 // cycle count of the first cycle of the next line
	evt       int    // index of the next event of the line
	next      uint64 // cycle of the next event (lineEnd after the last)
	// watch is the earliest cycle at which anything needs a look: the
	// next event or the start of a held span.
	watch uint64

	denLatch bool // DEN was set in line $30 of this frame
	badSet   bool // this line has a badline span already

	dma        [8]bool // sprite DMA on
	mcBase, mc [8]byte
	flip       [8]bool // advance line flip-flop (Y expansion)
	spriteSet  [8]bool // spans of this line's DMA were added

	win []baWin
}

func (v *vicState) reset() {
	win := v.win[:0]
	*v = vicState{win: win}
}

// addWin records a held span, joining it to the ones it touches.
func (v *vicState) addWin(from, to uint64) {
	if to <= from {
		return
	}
	for i := range v.win {
		w := &v.win[i]
		if from <= w.to && to >= w.from {
			if from < w.from {
				w.from = from
			}
			if to > w.to {
				w.to = to
			}
			// The merged span may now touch others: merge them down.
			merged := *w
			v.win = append(v.win[:i], v.win[i+1:]...)
			v.addWin(merged.from, merged.to)
			return
		}
	}
	v.win = append(v.win, baWin{from, to})
}

// update forgets the spans that are over at cycle now and recomputes the
// watch cycle.
func (v *vicState) update(now uint64) {
	w := v.next
	keep := v.win[:0]
	for _, s := range v.win {
		if s.to <= now {
			continue
		}
		keep = append(keep, s)
		if s.from < w {
			w = s.from
		}
	}
	v.win = keep
	v.watch = w
}

// stallEnd returns the cycle at which a CPU read at cyc can happen: cyc
// itself, or the end of the span that holds it.
func (v *vicState) stallEnd(cyc uint64) uint64 {
	for _, w := range v.win {
		if cyc >= w.from && cyc < w.to {
			return w.to // spans are kept merged
		}
	}
	return cyc
}

// vicNewLine moves the state to the line that contains cyc.
func (m *c64) vicNewLine(cyc uint64) {
	v := &m.vs
	lines := m.frameCyc / m.cyclesLine
	abs := uint64(0)
	if cyc > 0 {
		abs = (cyc - 1) / m.cyclesLine
	}
	line := int(abs % lines)
	prev := v.line
	frameChanged := abs/lines != v.lineStart/m.cyclesLine/lines || cyc < v.lineStart
	v.lineStart = abs * m.cyclesLine
	v.lineEnd = v.lineStart + m.cyclesLine + 1
	v.line = line
	v.evt = 0
	v.next = v.lineStart + vicEvents[0]
	v.badSet = false
	v.spriteSet = [8]bool{}
	// DEN is looked at during line $30; a jump over the line (no CPU
	// accesses in between) sees the register as it is now.
	if frameChanged || line < prev {
		v.denLatch = false
		prev = -1
	}
	if prev < 0x30 && line >= 0x30 {
		v.denLatch = m.vic[0x11]&0x10 != 0
	}
	// Forget spans that are over.
	keep := v.win[:0]
	for _, w := range v.win {
		if w.to > cyc {
			keep = append(keep, w)
		}
	}
	v.win = keep
}

// spriteY returns the Y coordinate register of sprite n.
func (m *c64) spriteY(n int) byte { return m.vic[1+2*n] }

// vicTick runs the line events up to and including cycle cyc.
func (m *c64) vicTick(cyc uint64) {
	v := &m.vs
	for cyc >= v.next {
		if v.next >= v.lineEnd || v.lineEnd == 0 {
			m.vicNewLine(cyc)
			continue
		}
		off := v.next - v.lineStart
		v.evt++
		if v.evt < len(vicEvents) {
			v.next = v.lineStart + vicEvents[v.evt]
		} else {
			v.next = v.lineEnd
		}
		switch off {
		case vicEvBadline:
			if m.badlineCondition() {
				v.addWin(v.lineStart+vicEvBadline, v.lineStart+vicBadEnd)
				v.badSet = true
			}
		case vicEvMCBase:
			for n := 0; n < 8; n++ {
				if m.vic[0x17]>>n&1 == 0 {
					v.flip[n] = true
				}
				if v.flip[n] {
					v.mcBase[n] = v.mc[n]
					if v.mcBase[n] == 63 {
						v.dma[n] = false
					}
				}
			}
		case vicEvDMA1:
			for n := 0; n < 8; n++ {
				if m.vic[0x17]>>n&1 == 0 {
					v.flip[n] = true
				}
			}
			m.vicSpriteCheck()
		case vicEvDMA2:
			m.vicSpriteCheck()
			for n := 0; n < 8; n++ {
				if m.vic[0x17]>>n&1 != 0 && v.dma[n] {
					v.flip[n] = !v.flip[n]
				}
			}
		case vicEvMCLoad:
			for n := 0; n < 8; n++ {
				v.mc[n] = v.mcBase[n]
				if v.dma[n] {
					v.mc[n] += 3 // the three s-accesses
				}
			}
		}
	}
	v.update(cyc)
}

// vicSpriteCheck turns on the DMA of the sprites that are enabled and at this
// line, and adds the spans of the sprites that have DMA.
func (m *c64) vicSpriteCheck() {
	v := &m.vs
	for n := 0; n < 8; n++ {
		if m.vic[0x15]>>n&1 != 0 && m.spriteY(n) == byte(v.line) && !v.dma[n] {
			v.dma[n] = true
			v.mcBase[n] = 0
			v.flip[n] = true
		}
		if v.dma[n] && !v.spriteSet[n] {
			v.spriteSet[n] = true
			// The s-accesses of sprite n are in cycles p and p+1 (counted
			// from the start of this line); BA is low three cycles before.
			p := m.spriteCycle(n)
			v.addWin(v.lineStart+p-3, v.lineStart+p+2)
		}
	}
}

// spriteCycle is the 1-based cycle of the pointer fetch of sprite n, counted
// on from the start of the line the sprite was found in (sprites 3 to 7 fall
// into the next line).
func (m *c64) spriteCycle(n int) uint64 {
	first := uint64(58)
	if m.cyclesLine > 63 {
		first = 59
	}
	return first + 2*uint64(n)
}

// badlineCondition tells whether the current line is a badline for the
// YSCROLL now.
func (m *c64) badlineCondition() bool {
	v := &m.vs
	return v.line >= 0x30 && v.line <= 0xF7 && v.line&7 == int(m.vic[0x11]&7) && v.denLatch
}

// vicD011Written is called after a write to $D011 at the current cycle.
func (m *c64) vicD011Written() {
	v := &m.vs
	now := m.cpu.Cycles
	if v.line == 0x30 && m.vic[0x11]&0x10 != 0 {
		v.denLatch = true
	}
	// A YSCROLL change inside the line can make it a badline from now on.
	if !v.badSet && now >= v.lineStart+vicEvBadline && now < v.lineStart+vicBadEnd-1 && m.badlineCondition() {
		v.addWin(now+1, v.lineStart+vicBadEnd)
		v.badSet = true
		v.update(now)
	}
}

// vicNextStall returns the first cycle at or after now at which the VIC might
// hold the bus, as far as it can be known without running the CPU, or never.
// The idle loop uses it to stop skipping before a stall.
func (m *c64) vicNextStall(now uint64) uint64 {
	m.vicTick(now)
	v := &m.vs
	best := never
	for _, w := range v.win {
		if w.to > now {
			if w.from <= now {
				return now
			}
			if w.from < best {
				best = w.from
			}
		}
	}
	// Next badline. The DEN latch of the frame is taken in line $30 from
	// the register as it is now (nothing runs while the loop is skipped).
	regDEN := m.vic[0x11]&0x10 != 0
	lines := int(m.frameCyc / m.cyclesLine)
	ys := int(m.vic[0x11] & 7)
	cur := v.line
	if v.denLatch || (cur < 0x30 && regDEN) {
		first := cur
		if now >= v.lineStart+vicEvBadline {
			first = cur + 1
		}
		for l := first; l < lines && l <= 0xF7; l++ {
			if l >= 0x30 && l&7 == ys {
				at := v.lineStart + uint64(l-cur)*m.cyclesLine + vicEvBadline
				if at < best {
					best = at
				}
				break
			}
		}
	}
	if regDEN && 0x30+ys <= 0xF7 {
		// The first badline of the next frame.
		at := v.lineStart + uint64(lines-cur+0x30+ys)*m.cyclesLine + vicEvBadline
		if at < best {
			best = at
		}
	}
	// Sprites: any enabled sprite or DMA in progress can hold the bus from
	// cycle 55 on, in every line.
	anyDMA := m.vic[0x15] != 0
	for n := 0; n < 8 && !anyDMA; n++ {
		anyDMA = v.dma[n]
	}
	if anyDMA {
		at := v.lineStart + vicEvDMA1
		if now > at {
			at += m.cyclesLine
		}
		if at < best {
			best = at
		}
	}
	return best
}
