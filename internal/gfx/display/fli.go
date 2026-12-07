package display

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/gfx"
)

// Where the FLI data goes. Frame 0 lives in VIC bank 1, frame 1 of an
// interlaced picture in bank 2.
const (
	fliColourAt = 0x3C00 // colour RAM, copied to $D800 at start
	fliBank0    = 0x4000
	fliBank1    = 0x8000
)

// The first and last raster lines of the picture (25 rows, RSEL set).
const (
	fliFirstLine = 51
	fliIRQLine   = 40 // the first of the two interrupts that make the raster stable
)

// fliTiming holds the cycle counts the stable raster and the first line
// depend on. They were found with the emulator (see the opt-in test) and are
// not meant to change.
type fliTiming struct {
	// SyncLoop is the count of the delay loop in the second interrupt, and
	// SyncNops the nops after it, so that the "cmp $D012" test sits on the
	// line change.
	SyncLoop, SyncNops int
	// Lead is the delay, in cycles, from the end of the sync to cycle 55 of
	// line 51 (the first free cycle after the bad line of line 51).
	Lead int
	// Spare is added to the per-line code, for experiments only.
	Spare int
}

var pal = fliTiming{SyncLoop: 9, SyncNops: 0, Lead: 618}

// FLI returns the displayer of an FLI, AFLI, IFLI or NUFLI picture as a
// .prg.
func FLI(m *gfx.FLI) ([]byte, error) { return fliWith(m, pal) }

func fliWith(m *gfx.FLI, t fliTiming) ([]byte, error) {
	mem := newMemory()
	n := m.Frames()
	scr, bmp, col := m.Bytes(gfx.PartScreen), m.Bytes(gfx.PartData), m.Bytes(gfx.PartColour)
	for f := 0; f < n; f++ {
		base := fliBank0
		if f == 1 {
			base = fliBank1
		}
		for s := 0; s < gfx.FLIScreens; s++ {
			if err := mem.put(base+s*0x400, scr[(f*gfx.FLIScreens+s)*1000:(f*gfx.FLIScreens+s+1)*1000]); err != nil {
				return nil, err
			}
		}
		b := append([]byte(nil), bmp[f*8000:(f+1)*8000]...)
		// The first three cells of a line are the FLI bug: the bytes there
		// are shown as the editor shows them only when they are zero.
		clearBugCells(b, m.Mode().Multi())
		if err := mem.put(base+0x2000, b); err != nil {
			return nil, err
		}
	}
	if col != nil {
		if err := mem.put(fliColourAt, col); err != nil {
			return nil, err
		}
	}
	src, err := fliSource(m, t)
	if err != nil {
		return nil, err
	}
	if _, err := mem.assemble(src); err != nil {
		return nil, err
	}
	return mem.prg(), nil
}

// clearBugCells zeroes the bitmap bytes of the first three cells of every
// cell row of a bitmap of 8000 bytes.
func clearBugCells(b []byte, multi bool) {
	_ = multi
	for row := 0; row < 25; row++ {
		for c := 0; c < gfx.FLIBugCols; c++ {
			for l := 0; l < 8; l++ {
				b[(row*40+c)*8+l] = 0
			}
		}
	}
}

func hex(v int) string { return fmt.Sprintf("$%02x", v&0xFF) }

// fliSource generates the displayer source.
func fliSource(m *gfx.FLI, t fliTiming) (string, error) {
	if m == nil {
		return "", errors.New("display: no picture")
	}
	var sb strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&sb, format+"\n", a...) }
	multi := m.Mode().Multi()
	inter := m.Frames() == 2
	nufli := m.Mode() == gfx.NUFLI
	sb.WriteString("frame = $02\n")
	sb.WriteString(basicStub)
	w("        sei")
	w("        lda #$35")
	w("        sta $01")
	w("        lda #$7f")
	w("        sta $dc0d")
	w("        sta $dd0d")
	w("        lda $dc0d")
	w("        lda $dd0d")
	w("        lda #0")
	w("        sta $d01a")
	w("        sta frame")
	w("        lda #$ff")
	w("        sta $d019")
	w("        lda #%d", m.Border())
	w("        sta $d020")
	w("        lda #%d", m.LineBackground(0, 0))
	w("        sta $d021")
	if multi {
		w("        ldx #0")
		w(".cp      lda $3c00,x")
		w("        sta $d800,x")
		w("        lda $3d00,x")
		w("        sta $d900,x")
		w("        lda $3e00,x")
		w("        sta $da00,x")
		w("        lda $3f00,x")
		w("        sta $db00,x")
		w("        inx")
		w("        bne .cp")
		w("        lda #$18")
	} else {
		w("        lda #$08")
	}
	w("        sta $d016")
	w("        lda #$3b")
	w("        sta $d011")
	w("        lda #$08")
	w("        sta $d018")
	w("        lda $dd00")
	w("        and #$fc")
	w("        ora #%d", bankBits(fliBank0))
	w("        sta $dd00")
	w("        lda #<irq1")
	w("        sta $fffe")
	w("        lda #>irq1")
	w("        sta $ffff")
	w("        lda #%d", fliIRQLine)
	w("        sta $d012")
	w("        lda #1")
	w("        sta $d01a")
	w("        cli")
	w("        jmp *")
	w("")
	// First interrupt: choose the frame, then the second interrupt one line
	// later.
	w("irq1")
	if inter {
		w("        lda frame")
		w("        eor #1")
		w("        sta frame")
		w("        tax")
		w("        lda $dd00")
		w("        and #$fc")
		w("        ora banks,x")
		w("        sta $dd00")
		w("        lda vlo,x")
		w("        sta $fffe")
		w("        lda vhi,x")
		w("        sta $ffff")
	} else {
		w("        lda #<irq2a")
		w("        sta $fffe")
		w("        lda #>irq2a")
		w("        sta $ffff")
	}
	w("        inc $d012")
	w("        lda #1")
	w("        sta $d019")
	w("        tsx")
	w("        cli")
	w("        !fill 24,$ea")
	if inter {
		w("banks   !byte %d,%d", bankBits(fliBank0), bankBits(fliBank1))
		if nufli {
			w("vlo     !byte <irq2a,<irq2b")
			w("vhi     !byte >irq2a,>irq2b")
		} else {
			w("vlo     !byte <irq2a,<irq2a")
			w("vhi     !byte >irq2a,>irq2a")
		}
	}
	w("")
	frames := 1
	if nufli {
		frames = 2
	}
	for f := 0; f < frames; f++ {
		fliFrame(&sb, m, t, f)
	}
	return sb.String(), nil
}

// fliFrame writes the second interrupt with the unrolled lines of a frame.
func fliFrame(sb *strings.Builder, m *gfx.FLI, t fliTiming, frame int) {
	w := func(format string, a ...any) { fmt.Fprintf(sb, format+"\n", a...) }
	nufli := m.Mode() == gfx.NUFLI
	name := "irq2a"
	if frame == 1 {
		name = "irq2b"
	}
	// bytes of the data sitting between the interrupt entry and irq2: the
	// tables are skipped by the interrupt, never executed.
	w("%s", name)
	w("        txs")
	w("        ldx #%d", t.SyncLoop)
	w(".l%d     dex", frame)
	w("        bne .l%d", frame)
	for i := 0; i < t.SyncNops; i++ {
		w("        nop")
	}
	w("        lda #%d", fliIRQLine+1)
	w("        cmp $d012")
	w("        beq .s%d", frame)
	w(".s%d", frame)
	// Lead: delay to cycle 55 of the line before the first FLI line.
	emitDelay(sb, t.Lead, fmt.Sprintf("lead%d", frame))
	// One iteration per line after the first: 23 cycles from the first free
	// cycle after a bad line to the $D011 write in cycle 14 of the next.
	for k := 1; k < 200; k++ {
		y := fliFirstLine + k
		w("        lda #%s", hex((k&7)<<4|8))
		w("        sta $d018")
		if nufli {
			w("        lda #%d", m.LineBackground(frame, k))
			w("        sta $d021")
		}
		w("        lda #%s", hex(0x38|y&7))
		if nufli {
			w("        nop")
			w("        bit $ea")
		} else {
			w("        bit $ea")
			w("        bit $ea")
			w("        bit $ea")
			w("        nop")
		}
		w("        sta $d011")
	}
	// The picture is done: normal display again.
	w("        lda #$3b")
	w("        sta $d011")
	w("        lda #$08")
	w("        sta $d018")
	w("        lda #<irq1")
	w("        sta $fffe")
	w("        lda #>irq1")
	w("        sta $ffff")
	w("        lda #%d", fliIRQLine)
	w("        sta $d012")
	w("        lda #1")
	w("        sta $d019")
	w("        rti")
	w("")
}

// emitDelay writes code that takes exactly n cycles (n >= 0, no register or
// flag but A, X and the flags may change... only the flags change).
func emitDelay(sb *strings.Builder, n int, label string) {
	w := func(format string, a ...any) { fmt.Fprintf(sb, format+"\n", a...) }
	if n <= 0 {
		return
	}
	// A loop of dex/bne takes 5 cycles a round except the last (4), and
	// ldx #n takes 2: 2 + 5c - 1. It destroys X, which nothing needs here.
	for n >= 40 {
		c := min((n-1)/5, 256)
		if c < 8 {
			break
		}
		w("        ldx #%d", c&0xFF)
		w(".%s    dex", label)
		w("        bne .%s", label)
		n -= 2 + 5*c - 1
		label += "x"
	}
	for n > 4 {
		w("        bit $ea")
		n -= 3
	}
	for n >= 2 && n != 3 {
		w("        nop")
		n -= 2
	}
	if n == 3 {
		w("        bit $ea")
		n = 0
	}
	if n == 1 {
		// cannot be made of 2 and 3 cycle parts: callers avoid it
		panic("display: odd delay")
	}
}
