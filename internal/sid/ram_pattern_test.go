package sid

import "testing"

// With the real ROMs the RAM starts as in x64sc: runs of four bytes, $FF and
// $00 in turn, the first $FF run ending at an address that is 2 mod 4 (read
// from the untouched RAM of a running VICE). Tunes that read RAM they never
// wrote (the sample area of a digi player, a table the KERNAL leaves alone)
// play differently on zeros. Without the ROMs the RAM stays zero: the PSID
// players the format was made for do that.
func TestRAMPowerOnPattern(t *testing.T) {
	m := newC64(19656, 63, 985248, 50)
	for a, b := range m.ram[0x4000:0x8000] { // (the stub KERNAL writes its vectors low and high)
		if b != 0 {
			t.Fatalf("stub machine: ram[%04X] = %02X, want 0", a, b)
		}
	}
	m.hasROM = true
	m.reset()
	for _, c := range []struct {
		addr uint16
		want byte
	}{{0x4000, 0xFF}, {0x4001, 0xFF}, {0x4002, 0}, {0x4005, 0}, {0x4006, 0xFF}, {0x4009, 0xFF}, {0x400A, 0}, {0xC000, 0xFF}, {0xC002, 0}} {
		if got := m.ram[c.addr]; got != c.want {
			t.Errorf("ram[%04X] = %02X, want %02X", c.addr, got, c.want)
		}
	}
}
