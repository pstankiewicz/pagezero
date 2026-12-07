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

// stallBus holds the CPU for n cycles at its read in cycle at, as the VIC
// does with BA.
type stallBus struct {
	testBus
	at, n uint64
}

func (b *stallBus) Read(a uint16) byte {
	if b.cpu.Cycles == b.at {
		b.cpu.Cycles += b.n
	}
	return b.mem[a]
}

// The poll of a taken branch that stays in its page comes before its third
// cycle, so before a stall in that cycle: BranchPoll is the cycle before it.
func TestBranchPollBeforeStall(t *testing.T) {
	for _, n := range []uint64{0, 9} {
		b := &stallBus{at: 3, n: n}
		c := New(b)
		b.cpu = c
		copy(b.mem[0x0200:], []byte{0xD0, 0x00}) // BNE *+2, taken
		c.PC, c.P = 0x0200, flagU
		c.Step()
		if !c.BranchEarly || c.BranchPoll != 2 || c.Cycles != 3+n {
			t.Errorf("stall %d: BranchEarly %v, poll at %d, end %d; want true, 2, %d", n, c.BranchEarly, c.BranchPoll, c.Cycles, 3+n)
		}
	}
}
