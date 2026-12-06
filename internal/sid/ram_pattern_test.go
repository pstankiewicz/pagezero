package sid

import "testing"

// RAM starts with the x64sc power-on pattern: runs of four $FF and four $00
// bytes, the first run of $FF ending at $0001 (checked against VICE on RAM
// that no code had touched: $4000, $6000, $C000).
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
		{0xC000, 0xFF}, {0xC002, 0x00}, {0xC006, 0xFF},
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
		if got := e.m.ram[0x8000]; got != 0xFF {
			t.Errorf("start %d: RAM[$8000] = $%02X, want $FF", i, got)
		}
		e.m.ram[0x8000] = 0x55
	}
}
