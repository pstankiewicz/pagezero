package sid

import (
	"sort"
	"testing"

	"pagezero/internal/machine"
)

// The raster interrupt reaches the CPU two cycles after the compare, as the
// interrupt of a CIA does. Measured on x64sc (VICE 3.10, PAL): a program sets
// the raster compare to a line, loops in some way, and the handler's first
// instruction is caught with an execution checkpoint; the raster line and the
// cycle in the line of the stop (the monitor's LIN and CYC registers) were
// taken for 60 interrupts. For these loops the first cycles of the handler
// were (VICE counts the cycle of the line from 0, the model from 1):
//
//	40 NOPs and a JMP      9 10 11
//	JMP to itself          9 10 11
//	LDA #0, BEQ back       9 10 11
//	LDA zp, LDA zp, INC zp, JMP   9 10 11 12 13
//
// The same on lines 40, 100 and 200. The model without the two cycles gave
// the sets two lower (the one cycle of difference in counting is the same in
// a poll of $D012, whose flip to the next line the model puts at cycle 1 and
// VICE at its cycle 0). See docs/sid.md.
const vicIRQHandler = 0x0A00

func vicIRQProgram(line byte, kind int) []byte {
	var c []byte
	e := func(b ...byte) { c = append(c, b...) }
	e(0x78, 0xD8, 0xA2, 0xFF, 0x9A) // SEI CLD LDX #$FF TXS
	e(0xA9, 0x35, 0x85, 0x01)       // $01 = $35
	e(0xA9, 0x7F, 0x8D, 0x0D, 0xDC) // CIA 1 interrupts off
	e(0xA9, 0x0B, 0x8D, 0x11, 0xD0) // screen off: no badlines
	e(0xA9, line, 0x8D, 0x12, 0xD0) // raster compare
	e(0xA9, vicIRQHandler&0xFF, 0x8D, 0xFE, 0xFF)
	e(0xA9, vicIRQHandler>>8, 0x8D, 0xFF, 0xFF)
	e(0xA9, 0x01, 0x8D, 0x19, 0xD0, 0x8D, 0x1A, 0xD0)
	e(0x58) // CLI
	loop := 0x0900 + len(c)
	switch kind {
	case 0:
		for i := 0; i < 40; i++ {
			e(0xEA)
		}
		e(0x4C, byte(loop), byte(loop>>8))
	case 1:
		e(0x4C, byte(loop), byte(loop>>8))
	case 2:
		e(0xA9, 0x00, 0xF0, 0xFC) // LDA #0, BEQ back to it
	case 3:
		e(0xA5, 0x02, 0xA5, 0x02, 0xE6, 0x02, 0x4C, byte(loop), byte(loop>>8))
	}
	for len(c) < vicIRQHandler-0x0900 {
		e(0)
	}
	e(0xA9, 0x01, 0x8D, 0x19, 0xD0, 0x40) // LDA #1, STA $D019, RTI
	return c
}

func TestRasterIRQComesTwoCyclesAfterTheCompare(t *testing.T) {
	want := map[int][]int{
		0: {10, 11, 12},
		1: {10, 11, 12},
		2: {10, 11, 12},
		3: {10, 11, 12, 13, 14},
	}
	tm := machine.C64.PAL
	for _, line := range []byte{40, 100, 200} {
		for kind := 0; kind < 4; kind++ {
			m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, uint64(palClockHz), 50)
			copy(m.ram[0x0900:], vicIRQProgram(line, kind))
			m.cpu.PC = 0x0900
			m.cpu.Cycles = 12345
			seen := map[int]bool{}
			for hits, i := 0, 0; hits < 60 && i < 20_000_000; i++ {
				m.sync()
				if m.cpu.PC == vicIRQHandler {
					cy := m.cpu.Cycles
					if got := int(cy % m.frameCyc / m.cyclesLine); got != int(line) {
						t.Fatalf("line %d kind %d: handler entered in line %d", line, kind, got)
					}
					seen[int(cy%m.cyclesLine)+1] = true
					hits++
				}
				m.cpu.Step()
			}
			var got []int
			for c := range seen {
				got = append(got, c)
			}
			sort.Ints(got)
			if len(got) != len(want[kind]) {
				t.Errorf("line %d kind %d: first cycles %v, want %v", line, kind, got, want[kind])
				continue
			}
			for i := range got {
				if got[i] != want[kind][i] {
					t.Errorf("line %d kind %d: first cycles %v, want %v", line, kind, got, want[kind])
					break
				}
			}
		}
	}
}
