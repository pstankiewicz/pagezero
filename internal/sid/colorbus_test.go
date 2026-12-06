package sid

import (
	"testing"

	"pagezero/internal/machine"
)

// The high nibble of a colour RAM read is the VIC's first-phase fetch of the
// cycle (x64sc; TestVICEColorRAM compares 3584 reads with VICE). Here: the
// screen is off, so the VIC is idle except for its sprite pointers and the
// refresh.
func TestColorRAMHighNibbleIsTheVICFetch(t *testing.T) {
	for _, pal := range []bool{true, false} {
		tm := machine.C64.PAL
		first := uint64(58)
		if !pal {
			tm, first = machine.C64.NTSC, 59
		}
		m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, palClockHz, 50)
		m.vic[0x11], m.vic[0x18] = 0x0B, 0x14    // screen off, video matrix $0400
		m.cia[1].ddra, m.cia[1].pra = 0x03, 0x03 // VIC bank 0
		m.colorRAM[0] = 0x05
		for n := uint16(0); n < 8; n++ {
			m.ram[0x07F8+n] = byte(n) << 4 // the sprite pointers
		}
		for r := 0; r < 0xFF; r++ {
			m.ram[0x3F00+r] = byte(r) << 4 // the refresh shows the counter's low nibble
		}
		m.ram[0x3FFF] = 0xA0 // the idle fetch
		lineLen := uint64(tm.CyclesPerLine)
		line := uint64(100)
		read := func(c uint64) byte {
			m.cpu.Cycles = line*lineLen + c // cycle c (1-based) of the line
			return m.readIO(0xD800)
		}
		if got := read(57); got != 0xA5 {
			t.Errorf("pal=%v idle cycle 57: %02X, want A5", pal, got)
		}
		for n := uint64(0); n < 8; n++ {
			c := (first+2*n-1)%lineLen + 1
			if got, want := read(c), byte(n)<<4|5; got != want {
				t.Errorf("pal=%v sprite %d pointer, cycle %d: %02X, want %02X", pal, n, c, got, want)
			}
			// No DMA: the data fetch after it is idle.
			if got := read(c%lineLen + 1); got != 0xA5 {
				t.Errorf("pal=%v sprite %d data, cycle %d: %02X, want A5", pal, n, c%lineLen+1, got)
			}
		}
		for c := uint64(11); c <= 15; c++ {
			ref := byte(0xFF - 5*line - (c - 11))
			if got, want := read(c), ref<<4|5; got != want {
				t.Errorf("pal=%v refresh cycle %d: %02X, want %02X", pal, c, got, want)
			}
		}
		if got := read(30); got != 0xA5 {
			t.Errorf("pal=%v g-access with the screen off: %02X, want A5", pal, got)
		}
	}
}
