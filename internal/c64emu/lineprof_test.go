package c64emu

import "testing"

// With a BASIC ROM that is not the known one, every cycle goes to the line
// in CURLIN ($FFxx is direct mode) and no starts are counted.
func TestLineProfileUnknownROM(t *testing.T) {
	m := newSynth(t, Config{})
	p := m.StartLineProfile()
	if p.CountsStarts || m.LineProfile() != p {
		t.Fatal("synthetic BASIC counted as the known ROM")
	}
	m.ram[0x39], m.ram[0x3A] = 20, 0
	runCode(m, 1000, 0x4C, 0x00, 0x10) // JMP $1000
	m.ram[0x3A] = 0xFF
	m.RunCycles(500)
	if p.Cycles[20] < 1000 || p.Direct < 500 || p.Cycles[20]+p.Direct != p.Elapsed || p.Starts[20] != 0 {
		t.Errorf("line 20 %d, direct %d, elapsed %d, starts %d", p.Cycles[20], p.Direct, p.Elapsed, p.Starts[20])
	}
	if m.StopLineProfile() != p || m.LineProfile() != nil {
		t.Error("stop did not end the profile")
	}
	before := p.Elapsed
	m.RunCycles(500)
	if p.Elapsed != before {
		t.Error("a stopped profile still counts")
	}
}
