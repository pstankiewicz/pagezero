package sid

import "testing"

// TestVICEBranchStallIRQ measures, in the engine and in x64sc, the cycle at
// which the CPU takes an interrupt that comes while it runs taken branches
// that stay in their page (BNE to itself, 3 cycles) through a badline. The
// branch polls for interrupts before its third cycle (m6502 BranchPoll), so
// an interrupt that comes in the cycles of a stall that holds the third
// cycle is taken one branch earlier than a poll after the stall would take
// it.
//
// Init waits for raster line $3A (the next line, $3B, is a badline with the
// screen on as the PSID driver leaves it, YSCROLL 3), starts timer A of CIA 1
// as a one-shot of L cycles with its interrupt on, waits 0, 2 or 4 cycles
// (the three phases of the 3-cycle loop) and calls the loop. L runs over the
// cycles before, in and after the stall. The driver's handler calls play,
// which stores the raster line in the SID (the write's cycle is compared),
// acknowledges CIA 1 and turns the loop's branch into one to the next
// instruction, so the loop returns.
func TestVICEBranchStallIRQ(t *testing.T) {
	const (
		loop    = 0x1003 // BNE loop; RTS
		operand = loop + 1
		lo, hi  = 30, 110
	)
	code := cat(jmp(0x1006), []byte{0xD0, 0xFE}, rts())
	code = cat(code,
		sei(),
		lda(0x00), sta(0xD01A), // the driver's raster interrupt off
		lda(0x01), sta(0xD019),
		lda(0x7F), sta(0xDC0D), lda(0x81), sta(0xDC0D), // only timer A of CIA 1
		lda(0x00), sta(0xDC0E),
		// A whole frame first: the badlines of the frame in which the
		// driver set DEN may be missing.
		[]byte{0xAD, 0x12, 0xD0, 0xC9, 0x80, 0xD0, 0xF9}, // LDA $D012 CMP #$80 BNE
	)
	delays := [][]byte{nil, {0xEA}, {0xEA, 0xEA}}
	for l := lo; l <= hi; l++ {
		for _, d := range delays {
			code = cat(code,
				sei(),
				lda(0xFE), sta(operand),
				ldaAbs(0xDC0D),
				[]byte{0xAD, 0x12, 0xD0, 0xC9, 0x3A, 0xD0, 0xF9}, // LDA $D012 CMP #$3A BNE
				lda(byte(l)), sta(0xDC04), lda(0x00), sta(0xDC05),
				lda(0x19), sta(0xDC0E), // one-shot, force load, start
				d,
				lda(0x01), // Z clear: the branch is taken
				cli(),
				jsr(loop),
			)
		}
	}
	// The last write marks the end (see TestVICERasterCompareWrite).
	code = cat(code, sei(), lda(0xA5), sta(0xD418))
	code = cat(code, jmp(0x1000+uint16(len(code))))
	play := cat(
		ldaAbs(0xD012), sta(0xD400),
		ldaAbs(0xDC0D),
		lda(0x00), sta(operand),
		rts(),
	)
	psidProbe(t, code, play, (hi-lo+1)*len(delays)+12)
}
