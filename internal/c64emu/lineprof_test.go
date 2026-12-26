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

// The cycles of a lookup are the search loop's: an interrupt handler that
// runs inside the search (pc outside the loop) adds nothing, and a search
// that ends at ptrgetNew for a read (return address $AF2A) makes no entry.
func TestVarTickIgnoresInterruptsAndReads(t *testing.T) {
	m := newSynth(t, Config{})
	p := &LineProfile{Vars: map[uint16]*VarStat{}}
	m.ram[0x45], m.ram[0x46] = 'A', 0
	m.varTick(p, ptrgetSearch, 10)
	m.varTick(p, ptrgetCompare, 10)
	m.varTick(p, 0xEA31, 500) // KERNAL IRQ
	m.varTick(p, 0x0900, 500) // a raster IRQ in RAM
	m.varTick(p, ptrgetFound, 5)
	v := p.Vars[uint16('A')<<8]
	if v == nil || v.Cycles != 20 || v.Lookups != 1 {
		t.Fatalf("A %+v", v)
	}
	// a read that finds nothing: PLA has run, A = $2A, $AF above it
	m.ram[0x46] = 'X'
	m.cpu.A, m.cpu.SP = 0x2A, 0xF0
	m.ram[0x1F1] = 0xAF
	m.varTick(p, ptrgetSearch, 10)
	m.varTick(p, ptrgetNew, 3)
	if x := p.Vars[uint16('A')<<8|'X']; x == nil || x.Created || x.Lookups != 1 {
		t.Errorf("read: %+v", x)
	}
	// the same search from a LET makes the entry
	m.cpu.A = 0x10
	m.varTick(p, ptrgetSearch, 10)
	m.varTick(p, ptrgetNew, 3)
	if x := p.Vars[uint16('A')<<8|'X']; !x.Created {
		t.Errorf("assignment: %+v", x)
	}
}
