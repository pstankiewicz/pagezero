package sid

import (
	"testing"

	"pagezero/internal/machine"
)

// The processor port reads as x64sc's (port.go): $37 after the boot, bit 5
// reads 0 as an input, bits 6 and 7 keep a charge for portFallOff cycles.
func TestProcessorPortRead(t *testing.T) {
	tm := machine.C64.PAL
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, palClockHz, 50)
	m.reset()
	if v := m.Read(1); v != 0x37 {
		t.Fatalf("$01 after the boot reads $%02X, want $37", v)
	}
	m.Write(0, 0x0F) // bit 5 an input
	if v := m.Read(1); v&0x20 != 0 {
		t.Errorf("bit 5 as an input reads 1 ($%02X)", v)
	}
	m.Write(0, 0xEF) // bits 6 and 7 outputs
	m.Write(1, 0xB7) // bit 7 charged, bit 6 not
	if v := m.Read(1); v&0xC0 != 0x80 {
		t.Errorf("outputs: $%02X", v)
	}
	m.Write(0, 0x2F) // both inputs: the charge stays
	if v := m.Read(1); v&0xC0 != 0x80 {
		t.Errorf("inputs right after the switch: $%02X", v)
	}
	m.cpu.Cycles += portFallOff + 1
	if v := m.Read(1); v&0xC0 != 0 {
		t.Errorf("after the fall-off: $%02X", v)
	}
	m.Write(1, 0xF7) // a write while an input charges nothing
	if v := m.Read(1); v&0xC0 != 0 {
		t.Errorf("a write to an input bit charged it: $%02X", v)
	}
}
