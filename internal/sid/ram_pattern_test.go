package sid

import "testing"

// RAM starts with the x64sc power-on pattern: runs of four $FF and four $00
// bytes, the first run of $FF ending at $0001, inverted in the blocks of 16 KB
// at $0000 and $8000 (checked against a dump of the whole RAM of VICE).
func TestPowerOnRAMPattern(t *testing.T) {
	e, _ := newTestEngine(t, counterTune(), Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		addr uint16
		want byte
	}{
		{0x4000, 0xFF}, {0x4001, 0xFF}, {0x4002, 0x00}, {0x4005, 0x00},
		{0x4006, 0xFF}, {0x4009, 0xFF}, {0x400A, 0x00}, {0x6000, 0xFF},
		{0x0800, 0x00}, {0x0802, 0xFF}, {0x8000, 0x00}, {0x8002, 0xFF},
		{0xA000, 0x00}, {0xC000, 0xFF}, {0xC002, 0x00}, {0xC006, 0xFF},
	} {
		if got := e.m.ram[c.addr]; got != c.want {
			t.Errorf("RAM[$%04X] = $%02X, want $%02X", c.addr, got, c.want)
		}
	}
}

// A second Start puts the pattern back, whatever the tune wrote.
func TestPowerOnRAMAfterRestart(t *testing.T) {
	e, _ := newTestEngine(t, counterTune(), Config{})
	for i := 0; i < 2; i++ {
		if err := e.Start(1); err != nil {
			t.Fatal(err)
		}
		if got := e.m.ram[0x8002]; got != 0xFF {
			t.Errorf("start %d: RAM[$8002] = $%02X, want $FF", i, got)
		}
		e.m.ram[0x8002] = 0x55
	}
}
