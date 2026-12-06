package sid

import (
	"fmt"
	"strings"
	"testing"
)

// Some tunes use the counters of a CIA as code: the NMI vector points at
// $DC04, or the tune does JMP ($DD06), so the opcode and the operand are the
// bytes of the timers at the cycle of the read. A read of a timer register
// must then be right to the cycle, for the timer that counts cycles and for
// the one that counts the underflows of the other, started with and without a
// force load, one-shot or not. The probe runs the starts on the model and on
// VICE (x64sc) with the reads at different distances from the start and
// compares what the reads give (2016 bytes per chip, ICR included).
//
//	PAGEZERO_VICE_TESTS=1 go test -run TestVICECIAReads ./internal/sid
func ciaReadProgram(chip uint16) *unstBuilder {
	b := &unstBuilder{res: unstResults}
	b.emit(0x78, 0xD8, 0xA2, 0xFF, 0x9A) // SEI CLD LDX #$FF TXS
	b.emit(0xA9, 0x35, 0x85, 0x01)       // I/O visible
	b.emit(0xA9, 0x0B)                   // LDA #$0B
	b.abs(0x8D, 0xD011)                  // screen off: no badlines
	// Wait two frames so that no badline is in the middle of the probe.
	b.emit(0xA0, 40, 0xA2, 0x00, 0xCA, 0xD0, 0xFD, 0x88, 0xD0, 0xF8)
	reg := func(r uint16) uint16 { return chip + r }
	for _, cra := range []byte{0x11, 0x01, 0x19} {
		for _, crb := range []byte{0x11, 0x51, 0x59, 0x41} {
			for _, la := range []uint16{2, 3, 50} {
				for _, lb := range []uint16{2, 40} {
					for _, delay := range []int{0, 2, 7, 20} {
						// Stop both, clear the flags, load the latches.
						b.emit(0xA9, 0x00)
						b.abs(0x8D, reg(0x0E))
						b.abs(0x8D, reg(0x0F))
						b.emit(0xA9, 0x7F)
						b.abs(0x8D, reg(0x0D))
						b.abs(0xAD, reg(0x0D))
						b.emit(0xA9, byte(la))
						b.abs(0x8D, reg(0x04))
						b.emit(0xA9, byte(la>>8))
						b.abs(0x8D, reg(0x05))
						b.emit(0xA9, byte(lb))
						b.abs(0x8D, reg(0x06))
						b.emit(0xA9, byte(lb>>8))
						b.abs(0x8D, reg(0x07))
						// Start: B first, then A.
						b.emit(0xA9, crb)
						b.abs(0x8D, reg(0x0F))
						b.emit(0xA9, cra)
						b.abs(0x8D, reg(0x0E))
						for i := 0; i < delay; i++ {
							b.emit(0xEA)
						}
						// Reads, one after the other: TA, TB, the flags.
						for _, r := range []uint16{0x04, 0x05, 0x06, 0x07, 0x04, 0x06, 0x0D} {
							b.abs(0xAD, reg(r))
							b.abs(0x8D, b.res)
							b.res++
						}
						b.desc = append(b.desc, fmt.Sprintf("cra=%02X crb=%02X la=%d lb=%d delay=%d", cra, crb, la, lb, delay))
					}
				}
			}
		}
	}
	b.emit(0xA9, 0x55)
	b.abs(0x8D, unstDone)
	b.abs(0x4C, unstCode+uint16(len(b.code)))
	return b
}

func TestVICECIAReads(t *testing.T) {
	exe := viceExe(t)
	for _, chip := range []uint16{0xDC00, 0xDD00} {
		b := ciaReadProgram(chip)
		if len(b.code) > 0x7000 {
			t.Fatalf("the program is %d bytes", len(b.code))
		}
		model := unstModel(t, b)
		vc := unstVICE(t, exe, b)
		var diffs []string
		n := 0
		for a := unstResults; a < int(b.res); a++ {
			if model[a] != vc[a] {
				n++
				if len(diffs) < 4000 {
					row := (a - unstResults) / 7
					diffs = append(diffs, fmt.Sprintf("%s: read %d: model %02X VICE %02X", b.desc[row], (a-unstResults)%7, model[a], vc[a]))
				}
			}
		}
		if n > 0 {
			t.Errorf("chip $%04X: %d of %d bytes differ\n%s", chip, n, int(b.res)-unstResults, strings.Join(diffs, "\n"))
		}
	}
}
