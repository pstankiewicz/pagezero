package basic_test

import (
	"testing"

	"pagezero/internal/lang/basic"
)

// TestRealVICEMachineMemory reads the BASIC pointers of a freshly booted
// machine after NEW and checks the start and the end of the text area that
// the dialects use: TXTTAB is the load address, and the top of memory is
// MemoryEnd. On the Plus/4 FRETOP and MEMSIZ ($33 and $37) are $FD00. On the
// C128 the variables live in bank 1 ($0400) and the pointers at $35, $39 and
// $3B (string top, memory size, text limit) are $FF00.
func TestRealVICEMachineMemory(t *testing.T) {
	word := func(z []byte, base, at int) int { return int(z[at-base]) | int(z[at-base+1])<<8 }
	t.Run("plus4", func(t *testing.T) {
		v := startVICE(t, machinePlus4)
		v.typeKeys([]byte("NEW\r"))
		z := v.read(0x2b, 0x40)
		if got := word(z, 0x2b, 0x2b); got != int(basic.BASIC35.LoadAddress()) {
			t.Errorf("TXTTAB %04x", got)
		}
		for _, at := range []int{0x33, 0x37} {
			if got := word(z, 0x2b, at); got != basic.BASIC35.MemoryEnd() {
				t.Errorf("pointer $%02x: %04x, want %04x", at, got, basic.BASIC35.MemoryEnd())
			}
		}
	})
	t.Run("c128", func(t *testing.T) {
		v := startVICE(t, machineC128)
		v.typeKeys([]byte("NEW\r"))
		z := v.read(0x2b, 0x40)
		if got := word(z, 0x2b, 0x2d); got != int(basic.BASIC7.LoadAddress()) {
			t.Errorf("TXTTAB %04x", got)
		}
		for _, at := range []int{0x35, 0x39, 0x3b} {
			if got := word(z, 0x2b, at); got != basic.BASIC7.MemoryEnd() {
				t.Errorf("pointer $%02x: %04x, want %04x", at, got, basic.BASIC7.MemoryEnd())
			}
		}
	})
}
