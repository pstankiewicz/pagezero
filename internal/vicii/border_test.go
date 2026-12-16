package vicii

import (
	"fmt"
	"strings"
	"testing"
)

// borderStarted is set by the border program when it is running.
const borderStarted = 0xC3FE

// padCycles returns code that takes n cycles (n = 0 or n >= 2).
func padCycles(n int) string {
	switch {
	case n == 0:
		return ""
	case n == 1 || n < 0:
		panic(fmt.Sprintf("a pad of %d cycles", n))
	}
	s := ""
	if n%2 == 1 {
		s = "        bit $ea\n"
		n -= 3
	}
	for ; n > 0; n -= 2 {
		s += "        nop\n"
	}
	return s
}

// borderWrite is one store to $D016 in a line, at a cycle of the line.
type borderWrite struct {
	At  int  // the cycle of the write (the fourth cycle of the store)
	CS0 bool // the value stored has CSEL=0 (else CSEL=1)
}

// borderLine returns the code of one raster line: the stores at their cycles
// (X holds the value with CSEL=0, Y the one with CSEL=1), padded to the
// length of the line. The code starts in cycle 1.
func borderLine(cycles int, w ...borderWrite) string {
	var b strings.Builder
	cur := 1
	for _, e := range w {
		b.WriteString(padCycles(e.At - 3 - cur))
		if e.CS0 {
			b.WriteString("        stx $d016\n")
		} else {
			b.WriteString("        sty $d016\n")
		}
		cur = e.At + 1
	}
	b.WriteString(padCycles(cycles + 1 - cur))
	return b.String()
}

// borderProgram is the probe in its endless mode with lines of $D016 writes:
// screen off (no bad lines) until line 51's compare is over, then on, the
// border red and the background white so that an opened border shows white.
func borderProgram(t testing.TB, v Variant, lines [][]borderWrite) string {
	L := TimingFor(v).Cycles
	// Where the body of the probe begins (the stable code of line 51).
	empty := probeModel(t, v, probeSourcePre(49, stableDelay(v), stablePre(v), noBadline, ""), 12)
	if empty.At[0][0] != 51 {
		t.Fatalf("the body begins in line %d, not 51", empty.At[0][0])
	}
	startX := empty.At[0][1]
	setup := `STARTED = $c3fe
        lda #$08
        sta $d011
        lda #$c8
        sta $d016
        lda #2
        sta $d020
        lda #1
        sta $d021
        lda #0
        sta $3fff
        sta $d015
        lda #1
        sta STARTED
`
	// The body: DEN on, then wait for the start of the next line.
	body := "        lda #$18\n        sta $d011\n        ldx #$c0\n        ldy #$c8\n"
	body += padCycles(L - (startX + 10) + 1) // LDA #, STA abs, LDX # and LDY # take 10 cycles
	for _, ln := range lines {
		body += borderLine(L, ln...)
	}
	body += "        lda #$08\n        sta $d011\n        lda #$c8\n        sta $d016\n"
	src := probeSourcePre(49, stableDelay(v), stablePre(v), setup, body)
	// Endless: the trial counter never moves.
	src = strings.Replace(src, "        inc trial\n", "", 1)
	return src
}

// The writes of the border test: lines 52 to 58 of PAL.
func borderTestLines() [][]borderWrite {
	r := func(w int) []borderWrite { return []borderWrite{{w, true}, {w + 4, false}} }
	l := func(w int) []borderWrite { return []borderWrite{{6, true}, {w, false}} }
	return [][]borderWrite{r(54), r(55), r(56), r(57), l(16), l(17), l(18)}
}

// borderShape is how the border looks in one raster line: the width in pixels
// of the left and the right border (32 for 40 columns, 39 and 41 for 38
// columns, 0 for an open border, -1 for a border over the whole line).
type borderShape struct{ Left, Right int }

// modelShape reads the shape of a line from the border flip-flop of the model.
func modelShape(m *Machine, line int) borderShape {
	L := m.rec.Timing.Cycles
	sh := borderShape{Left: -1, Right: 0}
	if !at(m, line, 1).VIC.Has(FlagMainBorder) {
		sh.Left = 0
	} else {
		for x := 2; x <= 30; x++ {
			if !at(m, line, x).VIC.Has(FlagMainBorder) {
				switch x {
				case 17:
					sh.Left = 32
				case 18:
					sh.Left = 39
				default:
					sh.Left = 1000 + x
				}
				break
			}
		}
	}
	if sh.Left == -1 {
		sh.Right = -1 // the border covers the whole line
		return sh
	}
	for x := 40; x <= L; x++ {
		if at(m, line, x).VIC.Has(FlagMainBorder) && !at(m, line, x-1).VIC.Has(FlagMainBorder) {
			switch x {
			case 56:
				sh.Right = 41
			case 57:
				sh.Right = 32
			default:
				sh.Right = 1000 + x
			}
			break
		}
	}
	return sh
}

// imageShape reads the shape of a row of a VICE screen grab: the border
// colour is the first pixel of the visible row, the background the one in the
// middle.
func imageShape(row []byte, border, bg byte) borderShape {
	first, last := -1, -1
	xs, xe := -1, -1
	for x, p := range row {
		if p == border || p == bg {
			if xs < 0 {
				xs = x
			}
			xe = x
		}
		if p == bg {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	if first < 0 {
		return borderShape{-1, -1}
	}
	return borderShape{Left: first - xs, Right: xe - last}
}
