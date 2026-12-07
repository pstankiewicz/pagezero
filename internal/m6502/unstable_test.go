package m6502

import "testing"

// The magic constants of ANE ($8B) and LXA ($AB) as x64sc (VICE 3.10) has
// them; internal/sid/unstable_probe_test.go compares many more cases.
func TestUnstableMagicConstants(t *testing.T) {
	cases := []struct {
		name         string
		code         byte
		a, x, imm    byte
		wantA, wantX byte
	}{
		{"ANE", 0x8B, 0x00, 0xFF, 0xFF, 0xEF, 0xFF},
		{"ANE with X", 0x8B, 0x00, 0x55, 0xFF, 0x45, 0x55},
		{"LXA", 0xAB, 0x00, 0x00, 0xFF, 0xEE, 0xEE},
		{"LXA with A", 0xAB, 0x11, 0x00, 0xFF, 0xFF, 0xFF},
	}
	for _, c := range cases {
		cpu, _ := newTest(c.code, c.imm)
		cpu.A, cpu.X = c.a, c.x
		cpu.Step()
		if cpu.A != c.wantA || cpu.X != c.wantX {
			t.Errorf("%s: A=%02X X=%02X, want A=%02X X=%02X", c.name, cpu.A, cpu.X, c.wantA, c.wantX)
		}
	}
}
