package display

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/gfx"
)

// Where the FLI data goes. Frame 0 lives in VIC bank 1 ($4000-$7FFF): the
// 8 screens at $4000-$5FFF, the bitmap at $6000. Frame 1 of an IFLI picture
// lives in bank 3 ($C000-$FFFF, the RAM under I/O and the KERNAL, which the
// VIC-II sees): it is loaded at $8000-$BFFF and copied up at start, because
// a LOAD cannot write under the I/O area. Banks 0 and 2 cannot hold a whole
// FLI frame: the VIC-II sees the character ROM at $1000 and $9000 there.
const (
	fliColourAt = 0x3C00 // colour RAM, copied to $D800 at start
	fliBank0    = 0x4000
	fliStage1   = 0x8000 // frame 1 as loaded
	fliBank1    = 0xC000 // frame 1 as shown
)

// The raster timing (PAL, 63 cycles a line). Cycles are numbered 1-63 as in
// "The MOS 6567/6569 video controller" by C. Bauer: on a bad line the VIC-II
// reads the screen in cycles 15-54 and the CPU is stopped from its first
// read in cycle 12 (BA low) until cycle 55.
const (
	fliFirstLine = 51 // raster line of picture line 0: a natural bad line ($D011 = $3B)
	fliIRQLine   = 47 // the raster interrupt that starts the picture

	// fliIRQEntry is the earliest cycle of line 47 in which the first
	// instruction of the interrupt starts; depending on the instruction of
	// the idle loop the interrupt comes in, it starts up to two cycles later.
	// Measured with x64sc (TestRealFLITiming: VICE's CYC register counts
	// from 0, so it shows 9-11).
	fliIRQEntry = 10
	// fliSyncCycle is the cycle of line 51 in which the "inc" that absorbs
	// the jitter starts when the interrupt was entered at fliIRQEntry. The
	// "inc zp" reads in its first 3 cycles and writes in the last 2; when it
	// starts in cycle 7, 8 or 9 its reads are done before cycle 12 and the
	// next opcode fetch comes in cycle 12-14, so the bad line stops the CPU
	// on it and lets it go in cycle 55 whatever the jitter was.
	fliSyncCycle = 7
)

// FLI returns the displayer of an FLI, AFLI or IFLI picture as a .prg.
func FLI(m *gfx.FLI) ([]byte, error) {
	p, _, err := fliProgram(m, 0)
	return p, err
}

// fliProgram builds the displayer; adjust moves the start of the jitter
// absorbing "inc" by that many cycles (for the timing test only). It returns
// the .prg and the labels of the code.
func fliProgram(m *gfx.FLI, adjust int) ([]byte, map[string]int, error) {
	if m == nil {
		return nil, nil, errors.New("display: no picture")
	}
	mem := newMemory()
	scr, bmp, col := m.Bytes(gfx.PartScreen), m.Bytes(gfx.PartData), m.Bytes(gfx.PartColour)
	for f := 0; f < m.Frames(); f++ {
		base := fliBank0
		if f == 1 {
			base = fliStage1
		}
		s := append([]byte(nil), scr[f*8000:(f+1)*8000]...)
		if !m.Mode().Multi() {
			// Line 0 is a natural bad line, so the VIC-II reads the bug cells
			// there: $FF gives them the bug colour as on every other line.
			for c := 0; c < gfx.FLIBugCols; c++ {
				s[c] = 0xFF
			}
		}
		for i := 0; i < gfx.FLIScreens; i++ {
			if err := mem.put(base+i*0x400, s[i*1000:(i+1)*1000]); err != nil {
				return nil, nil, err
			}
		}
		b := append([]byte(nil), bmp[f*8000:(f+1)*8000]...)
		clearBugCells(b)
		if err := mem.put(base+0x2000, b); err != nil {
			return nil, nil, err
		}
	}
	if col != nil {
		if err := mem.put(fliColourAt, col); err != nil {
			return nil, nil, err
		}
	}
	labels, err := mem.assemble(fliSource(m, adjust))
	if err != nil {
		return nil, nil, err
	}
	if labels["codeend"] > fliColourAt {
		return nil, nil, fmt.Errorf("display: the displayer code ends at $%04X, over the picture data", labels["codeend"])
	}
	return mem.prg(), labels, nil
}

// clearBugCells zeroes the bitmap bytes of the first three cells of every
// cell row of a bitmap of 8000 bytes: they are never shown as drawn.
func clearBugCells(b []byte) {
	for row := 0; row < 25; row++ {
		for c := 0; c < gfx.FLIBugCols; c++ {
			for l := 0; l < 8; l++ {
				b[(row*40+c)*8+l] = 0
			}
		}
	}
}

func hex(v int) string { return fmt.Sprintf("$%02x", v&0xFF) }

// fliSource generates the displayer source. Every cycle count below is
// part of the timing: change one and the picture breaks.
func fliSource(m *gfx.FLI, adjust int) string {
	var sb strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&sb, format+"\n", a...) }
	multi := m.Mode().Multi()
	inter := m.Frames() == 2
	lineBg := m.HasLineBackgrounds()
	d016 := 0x08
	if multi {
		d016 = 0x18
	}
	w("frame = $02")
	w("dummy = $03")
	w("count = $04")
	w("banks = $05 ; 2 bytes: $DD00 bits of the frames (zero page: no page crossing)")
	w("scroll = $07 ; 2 bytes: $D016 of the frames")
	sb.WriteString(basicStub)
	w("        sei")
	w("        lda #$7f")
	w("        sta $dc0d")
	w("        sta $dd0d")
	w("        lda $dc0d")
	w("        lda $dd0d")
	w("        lda #0")
	w("        sta $d01a")
	w("        sta $d015")
	w("        sta frame")
	if inter {
		w("        lda #%d", bankBits(fliBank0))
		w("        sta banks")
		w("        lda #%d", bankBits(fliBank1))
		w("        sta banks+1")
		w("        lda #%s", hex(d016))
		w("        sta scroll")
		w("        lda #%s", hex(d016|1))
		w("        sta scroll+1")
		// Frame 1 to bank 3, with all of the memory as RAM.
		w("        lda #$30")
		w("        sta $01")
		w("        lda #$40")
		w("        sta count")
		w("        ldx #0")
		w("copy1   lda $%04x,x", fliStage1)
		w("        sta $%04x,x", fliBank1)
		w("        inx")
		w("        bne copy1")
		w("        inc copy1+2")
		w("        inc copy1+5")
		w("        dec count")
		w("        bne copy1")
	}
	w("        lda #$35")
	w("        sta $01")
	if multi {
		w("        ldx #0")
		w("copyc   lda $%04x,x", fliColourAt)
		w("        sta $d800,x")
		w("        lda $%04x,x", fliColourAt+0x100)
		w("        sta $d900,x")
		w("        lda $%04x,x", fliColourAt+0x200)
		w("        sta $da00,x")
		w("        lda $%04x,x", fliColourAt+0x300)
		w("        sta $db00,x")
		w("        inx")
		w("        bne copyc")
	}
	w("        lda #%d", m.Border())
	w("        sta $d020")
	w("        lda #%d", m.LineBackground(0))
	w("        sta $d021")
	w("        lda #%s", hex(d016))
	w("        sta $d016")
	w("        lda #$3b")
	w("        sta $d011")
	w("        lda #$08")
	w("        sta $d018")
	w("        lda $dd00")
	w("        and #$fc")
	w("        ora #%d", bankBits(fliBank0))
	w("        sta $dd00")
	w("        lda #<irq")
	w("        sta $fffe")
	w("        lda #>irq")
	w("        sta $ffff")
	w("        lda #<nmi")
	w("        sta $fffa")
	w("        lda #>nmi")
	w("        sta $fffb")
	w("        lda #%d", fliIRQLine)
	w("        sta $d012")
	w("        lda #$ff")
	w("        sta $d019")
	w("        lda #1")
	w("        sta $d01a")
	w("        cli")
	// The idle loop is 5 cycles long, which does not divide the 19656
	// cycles of a frame: the interrupt comes in every phase of it in turn,
	// so a displayer that only works in some phases flickers at once.
	w("idle    nop")
	w("        jmp idle")
	w("nmi     rti")
	w("")
	// The interrupt: entered in cycle fliIRQEntry (+0..2) of line 47.
	cyc := 0 // cycles since the entry
	w("irq")
	if inter {
		w("        lda frame") // 3
		w("        eor #1")    // 2
		w("        sta frame") // 3
		w("        tax")       // 2
		w("        lda $dd00") // 4
		w("        and #$fc")  // 2
		w("        ora banks,x")
		w("        sta $dd00")
		w("        lda scroll,x")
		w("        sta $d016")
		cyc += 3 + 2 + 3 + 2 + 4 + 2 + 4 + 4 + 4 + 4
	}
	w("        lda #%d", m.LineBackground(0)) // 2
	w("        sta $d021")                    // 4
	cyc += 6
	// Wait for line 51, then the "inc" that the bad line ends.
	target := (fliFirstLine-fliIRQLine)*63 + fliSyncCycle - fliIRQEntry + adjust
	emitDelay(&sb, target-cyc)
	w("        inc dummy")
	// Lines 1-196. Each starts in cycle 55 of the line before, when the bad
	// line lets the CPU go, and takes 23 cycles: $D018 for the screen of the
	// line (written in cycle 60), the line's background (cycle 3) and
	// $D011 written in cycle 14 of the line, so that it becomes a bad line
	// there: the VIC-II reads the screen with the FLI bug in cycles 15-17
	// and stops the CPU again until cycle 55. The bad line comes after the
	// first half of cycle 14, so the row counter is not reset and the bitmap
	// line advances as usual.
	w("line1")
	for k := 1; k <= gfx.FLILastBadLine; k++ {
		y := fliFirstLine + k
		w("ln%d    lda #%s", k, hex((k&7)<<4|8))
		w("        sta $d018")
		if lineBg {
			w("        lda #%d", m.LineBackground(k))
			w("        sta $d021")
			w("        lda #%s", hex(0x38|y&7))
			w("        nop")
			w("        bit $ea")
		} else {
			w("        lda #%s", hex(0x38|y&7))
			w("        bit $ea")
			w("        bit $ea")
			w("        bit $ea")
			w("        nop")
		}
		w("        sta $d011")
	}
	// Cycle 55 of raster line 247, the last one the VIC-II can make a bad
	// line: lines 197-199 keep its colours. Only their backgrounds change,
	// each in cycle 3 of its line.
	if lineBg {
		delay := 6
		for k := gfx.FLILastBadLine + 1; k < 200; k++ {
			emitDelay(&sb, delay)
			w("        lda #%d", m.LineBackground(k))
			w("        sta $d021")
			delay = 57
		}
	}
	w("done    lda #$3b")
	w("        sta $d011")
	w("        lda #$08")
	w("        sta $d018")
	w("        lda #1")
	w("        sta $d019")
	w("        rti")
	w("codeend")
	return sb.String()
}

// emitDelay writes straight code (no branch, whose time could depend on a
// page crossing) that takes exactly n cycles, n = 0 or n >= 2. It changes
// only the flags.
func emitDelay(sb *strings.Builder, n int) {
	if n < 0 || n == 1 {
		panic(fmt.Sprintf("display: delay of %d cycles", n))
	}
	for ; n > 4 || n == 3; n -= 3 {
		sb.WriteString("        bit $ea\n")
	}
	for ; n > 0; n -= 2 {
		sb.WriteString("        nop\n")
	}
}
