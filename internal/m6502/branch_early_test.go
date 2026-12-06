package m6502

import "testing"

// BranchEarly is set by a taken branch that stays in its page, and by nothing
// else.
func TestBranchEarly(t *testing.T) {
	cases := []struct {
		name string
		code []byte
		pc   uint16
		p    Flags
		want bool
	}{
		{"taken in page", []byte{0xD0, 0x00}, 0x0200, flagU, true},
		{"not taken", []byte{0xD0, 0x00}, 0x0200, flagU | FlagZ, false},
		{"taken across a page", []byte{0xD0, 0x10}, 0x02F0, flagU, false},
		{"not a branch", []byte{0xEA}, 0x0200, flagU, false},
	}
	for _, c := range cases {
		cpu, b := newTest()
		copy(b.mem[c.pc:], c.code)
		cpu.PC, cpu.P = c.pc, c.p
		cpu.BranchEarly = true
		cpu.Step()
		if cpu.BranchEarly != c.want {
			t.Errorf("%s: BranchEarly = %v, want %v", c.name, cpu.BranchEarly, c.want)
		}
	}
}
