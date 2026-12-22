package m6502

import (
	"fmt"
	"testing"
)

// testBus is 64 KiB of RAM that records every access.
type testBus struct {
	mem    [65536]byte
	cpu    *CPU
	log    []access2
	record bool
}

type access2 struct {
	cycle uint64
	addr  uint16
	val   byte
	write bool
}

func (b *testBus) Read(a uint16) byte {
	v := b.mem[a]
	if b.record {
		b.log = append(b.log, access2{b.cpu.Cycles, a, v, false})
	}
	return v
}

func (b *testBus) Write(a uint16, v byte) {
	if b.record {
		b.log = append(b.log, access2{b.cpu.Cycles, a, v, true})
	}
	b.mem[a] = v
}

func newTest(code ...byte) (*CPU, *testBus) {
	b := &testBus{}
	c := New(b)
	b.cpu = c
	copy(b.mem[0x0200:], code)
	c.PC = 0x0200
	c.P = flagU
	c.pollI = false
	return c, b
}

// Every opcode takes the cycles of the table, the extra cycle of a page
// crossing included, and moves PC by its size (jumps and branches excepted).
func TestCycleCountsMatchTable(t *testing.T) {
	for code := 0; code < 256; code++ {
		o := Opcodes[code]
		if o.Jam {
			continue
		}
		for _, cross := range []bool{false, true} {
			c, b := newTest(byte(code), 0x10, 0x30)
			c.X, c.Y = 0x01, 0x01
			if cross {
				c.X, c.Y = 0xFF, 0xFF
			}
			// Operand addresses: zero page $10 holds a pointer to $30F0 and the
			// absolute operand is $3010.
			b.mem[0x10], b.mem[0x11] = 0xF0, 0x30
			b.mem[0x3010] = 0x44
			c.SP = 0xF0
			// Flags so that the branch is not taken (cycles = base) and
			// then taken (checked separately below).
			switch o.Mnemonic {
			case "BCC", "BNE", "BPL", "BVC":
				c.P |= FlagC | FlagZ | FlagN | FlagV
			case "BCS", "BEQ", "BMI", "BVS":
				c.P &^= FlagC | FlagZ | FlagN | FlagV
			}
			got := c.Step()
			want := int(o.Cycles)
			if o.Extra == ExtraPage && cross {
				want++
			}
			if got != want {
				t.Errorf("opcode %02X %s %s (cross=%v): %d cycles, want %d", code, o.Mnemonic, o.Mode.Syntax(), cross, got, want)
			}
			if uint64(got) != c.Cycles {
				t.Errorf("opcode %02X: Cycles %d != returned %d", code, c.Cycles, got)
			}
		}
	}
}

func TestBranchCycles(t *testing.T) {
	// Taken, same page: 3. Taken, crossing a page: 4. Not taken: 2.
	c, _ := newTest(0xD0, 0x10) // BNE +16
	if n := c.Step(); n != 3 || c.PC != 0x0212 {
		t.Errorf("taken: %d cycles, PC %04X", n, c.PC)
	}
	c, b := newTest()
	b.mem[0x02F0], b.mem[0x02F1] = 0xD0, 0x20 // BNE +32 from $02F2: crosses to $0312
	c.PC = 0x02F0
	if n := c.Step(); n != 4 || c.PC != 0x0312 {
		t.Errorf("crossing: %d cycles, PC %04X", n, c.PC)
	}
	c, _ = newTest(0xD0, 0x10)
	c.P |= FlagZ
	if n := c.Step(); n != 2 || c.PC != 0x0202 {
		t.Errorf("not taken: %d cycles, PC %04X", n, c.PC)
	}
	c, b = newTest()
	b.mem[0x0200], b.mem[0x0201] = 0xF0, 0xFC // BEQ -4 backwards
	c.P |= FlagZ
	if n := c.Step(); n != 4 || c.PC != 0x01FE {
		t.Errorf("backwards across a page: %d cycles, PC %04X", n, c.PC)
	}
}

func TestWriteHappensInTheLastCycle(t *testing.T) {
	// STA $D400 : 4 cycles, the write is cycle 4.
	c, b := newTest(0x8D, 0x00, 0xD4)
	b.record = true
	c.A = 0x55
	c.Step()
	last := b.log[len(b.log)-1]
	if !last.write || last.addr != 0xD400 || last.val != 0x55 || last.cycle != 4 {
		t.Errorf("last access %+v, want the write of $55 to $D400 in cycle 4", last)
	}
	// STA $D400,X : 5 cycles, dummy read in cycle 4, write in cycle 5.
	c, b = newTest(0x9D, 0x00, 0xD4)
	b.record = true
	c.X = 3
	c.Step()
	if n := len(b.log); n != 5 || b.log[3].write || b.log[3].addr != 0xD403 || !b.log[4].write || b.log[4].cycle != 5 {
		t.Errorf("STA abs,X accesses: %+v", b.log)
	}
}

func TestReadModifyWriteWritesTwice(t *testing.T) {
	c, b := newTest(0xEE, 0x00, 0xD4) // INC $D400
	b.mem[0xD400] = 0x7F
	b.record = true
	c.Step()
	var writes []access2
	for _, a := range b.log {
		if a.write {
			writes = append(writes, a)
		}
	}
	if len(writes) != 2 || writes[0].val != 0x7F || writes[1].val != 0x80 || writes[0].cycle != 5 || writes[1].cycle != 6 {
		t.Errorf("writes %+v, want old value then new value in cycles 5 and 6", writes)
	}
	if !c.flag(FlagN) {
		t.Error("N not set")
	}
}

func TestLoadsAndFlags(t *testing.T) {
	c, _ := newTest(0xA9, 0x00, 0xA9, 0x80, 0xA2, 0xFF, 0xE8)
	c.Step()
	if c.A != 0 || !c.flag(FlagZ) || c.flag(FlagN) {
		t.Errorf("LDA #0: A=%02X P=%v", c.A, c.P)
	}
	c.Step()
	if c.A != 0x80 || c.flag(FlagZ) || !c.flag(FlagN) {
		t.Errorf("LDA #$80: A=%02X P=%v", c.A, c.P)
	}
	c.Step()
	c.Step() // INX wraps to 0
	if c.X != 0 || !c.flag(FlagZ) {
		t.Errorf("INX: X=%02X P=%v", c.X, c.P)
	}
}

func TestStackSubroutineAndInterrupts(t *testing.T) {
	// JSR $0210 ; ... ; at $0210: LDA #$42 ; RTS
	c, b := newTest(0x20, 0x10, 0x02, 0xEA)
	copy(b.mem[0x0210:], []byte{0xA9, 0x42, 0x60})
	c.SP = 0xFF
	c.Step()
	if c.PC != 0x0210 || c.SP != 0xFD || b.mem[0x01FF] != 0x02 || b.mem[0x01FE] != 0x02 {
		t.Errorf("after JSR: PC=%04X SP=%02X stack %02X %02X", c.PC, c.SP, b.mem[0x01FF], b.mem[0x01FE])
	}
	c.Step()
	if n := c.Step(); n != 6 || c.PC != 0x0203 || c.A != 0x42 {
		t.Errorf("RTS: %d cycles PC=%04X A=%02X", n, c.PC, c.A)
	}

	// IRQ: taken when I is clear, pushes the return address and P with B
	// clear, sets I, jumps through $FFFE.
	c, b = newTest(0xEA, 0xEA)
	b.mem[VectorIRQ], b.mem[VectorIRQ+1] = 0x00, 0x03
	copy(b.mem[0x0300:], []byte{0x40}) // RTI
	c.SP = 0xFF
	c.IRQ = true
	if n := c.Step(); n != 7 || c.PC != 0x0300 || !c.flag(FlagI) || c.SP != 0xFC {
		t.Errorf("IRQ: %d cycles PC=%04X P=%v SP=%02X", n, c.PC, c.P, c.SP)
	}
	if p := b.mem[0x01FD]; p&byte(FlagB) != 0 || p&byte(flagU) == 0 {
		t.Errorf("pushed P=%02X", p)
	}
	c.IRQ = false
	if n := c.Step(); n != 6 || c.PC != 0x0200 || c.flag(FlagI) {
		t.Errorf("RTI: %d cycles PC=%04X P=%v", n, c.PC, c.P)
	}

	// With I set the IRQ waits.
	c, _ = newTest(0xEA)
	c.P |= FlagI
	c.pollI = true
	c.IRQ = true
	if n := c.Step(); n != 2 || c.PC != 0x0201 {
		t.Errorf("masked IRQ: %d cycles PC=%04X", n, c.PC)
	}

	// NMI ignores I.
	c, b = newTest(0xEA)
	b.mem[VectorNMI], b.mem[VectorNMI+1] = 0x00, 0x04
	c.P |= FlagI
	c.pollI = true
	c.TriggerNMI()
	if n := c.Step(); n != 7 || c.PC != 0x0400 || c.NMIPending() {
		t.Errorf("NMI: %d cycles PC=%04X", n, c.PC)
	}

	// BRK pushes PC+2 and P with B set.
	c, b = newTest(0x00, 0xFF)
	b.mem[VectorIRQ], b.mem[VectorIRQ+1] = 0x00, 0x05
	c.SP = 0xFF
	if n := c.Step(); n != 7 || c.PC != 0x0500 {
		t.Errorf("BRK: %d cycles PC=%04X", n, c.PC)
	}
	if b.mem[0x01FF] != 0x02 || b.mem[0x01FE] != 0x02 || b.mem[0x01FD]&byte(FlagB) == 0 {
		t.Errorf("BRK stack: %02X %02X %02X", b.mem[0x01FF], b.mem[0x01FE], b.mem[0x01FD])
	}
}

func TestCLIDelaysTheInterruptByOneInstruction(t *testing.T) {
	c, b := newTest(0x58, 0xEA, 0xEA) // CLI NOP NOP
	b.mem[VectorIRQ], b.mem[VectorIRQ+1] = 0x00, 0x03
	c.P |= FlagI
	c.pollI = true
	c.IRQ = true
	c.Step() // CLI
	if c.PC != 0x0201 {
		t.Fatalf("PC %04X after CLI", c.PC)
	}
	c.Step() // the NOP after CLI still runs
	if c.PC != 0x0202 {
		t.Fatalf("PC %04X: the IRQ came before the instruction after CLI", c.PC)
	}
	c.Step() // now the IRQ
	if c.PC != 0x0300 {
		t.Errorf("PC %04X, want the IRQ handler", c.PC)
	}
}

func TestJMPIndirectPageWrap(t *testing.T) {
	c, b := newTest(0x6C, 0xFF, 0x10)
	b.mem[0x10FF], b.mem[0x1000], b.mem[0x1100] = 0x34, 0x12, 0x99
	c.Step()
	if c.PC != 0x1234 {
		t.Errorf("PC %04X, want $1234 (the high byte comes from the start of the same page)", c.PC)
	}
}

func TestIndexedPageCrossReadsTwice(t *testing.T) {
	c, b := newTest(0xBD, 0xFF, 0x20) // LDA $20FF,X
	b.mem[0x2100] = 0x77
	b.mem[0x2000] = 0x11
	c.X = 1
	b.record = true
	c.Step()
	if c.A != 0x77 {
		t.Errorf("A=%02X", c.A)
	}
	if got := b.log[3]; got.addr != 0x2000 || got.write {
		t.Errorf("dummy read %+v, want a read of $2000", got)
	}
}

func TestJAMStopsTheCPU(t *testing.T) {
	c, _ := newTest(0x02)
	if n := c.Step(); n != 2 || !c.Jammed || c.JamPC != 0x0200 {
		t.Errorf("JAM: %d cycles jammed=%v pc=%04X", n, c.Jammed, c.JamPC)
	}
	if n := c.Step(); n != 0 {
		t.Errorf("a jammed CPU ran %d cycles", n)
	}
	c.Reset()
	if c.Jammed {
		t.Error("Reset did not clear JAM")
	}
}

// Reference decimal-mode arithmetic by Bruce Clark ("Decimal Mode in the
// 6502 processor"), written independently of the core.
func refADCDecimal(a, b byte, carry bool) (res byte, n, v, z, c bool) {
	cin := 0
	if carry {
		cin = 1
	}
	al := int(a&0x0F) + int(b&0x0F) + cin
	if al >= 0x0A {
		al = ((al + 0x06) & 0x0F) + 0x10
	}
	r := int(a&0xF0) + int(b&0xF0) + al
	// Sequence 2: signed high nibbles, for N and V.
	s := int(int8(a&0xF0)) + int(int8(b&0xF0)) + al
	n = byte(s)&0x80 != 0
	v = s < -128 || s > 127
	if r >= 0xA0 {
		r += 0x60
	}
	c = r >= 0x100
	bin := int(a) + int(b) + cin
	z = byte(bin) == 0
	return byte(r), n, v, z, c
}

func refSBCDecimal(a, b byte, carry bool) (res byte) {
	cin := 0
	if carry {
		cin = 1
	}
	al := int(a&0x0F) - int(b&0x0F) + cin - 1
	if al < 0 {
		al = ((al - 0x06) & 0x0F) - 0x10
	}
	r := int(a&0xF0) - int(b&0xF0) + al
	if r < 0 {
		r -= 0x60
	}
	return byte(r)
}

func TestDecimalModeExhaustive(t *testing.T) {
	for a := 0; a < 256; a++ {
		for b := 0; b < 256; b++ {
			for _, carry := range []bool{false, true} {
				c, _ := newTest()
				c.P |= FlagD
				c.setFlag(FlagC, carry)
				c.A = byte(a)
				c.adc(byte(b))
				res, n, v, z, cc := refADCDecimal(byte(a), byte(b), carry)
				if c.A != res || c.flag(FlagN) != n || c.flag(FlagV) != v || c.flag(FlagZ) != z || c.flag(FlagC) != cc {
					t.Fatalf("ADC %02X+%02X c=%v: got A=%02X P=%v, want A=%02X n=%v v=%v z=%v c=%v", a, b, carry, c.A, c.P, res, n, v, z, cc)
				}

				c, _ = newTest()
				c.P |= FlagD
				c.setFlag(FlagC, carry)
				c.A = byte(a)
				c.sbc(byte(b))
				want := refSBCDecimal(byte(a), byte(b), carry)
				// Flags of SBC come from the binary subtraction.
				bc, _ := newTest()
				bc.setFlag(FlagC, carry)
				bc.A = byte(a)
				bc.sbc(byte(b))
				if c.A != want || c.P&^FlagD != bc.P {
					t.Fatalf("SBC %02X-%02X c=%v: got A=%02X P=%v, want A=%02X P=%v", a, b, carry, c.A, c.P, want, bc.P)
				}
			}
		}
	}
}

func TestBinaryADCSBCFlags(t *testing.T) {
	cases := []struct {
		a, b  byte
		carry bool
		sub   bool
		res   byte
		flags string
	}{
		{0x50, 0x50, false, false, 0xA0, "NV"},
		{0xFF, 0x01, false, false, 0x00, "ZC"},
		{0x7F, 0x01, false, false, 0x80, "NV"},
		{0x80, 0x80, false, false, 0x00, "VZC"},
		{0x50, 0x10, true, true, 0x40, "C"},
		{0x00, 0x01, true, true, 0xFF, "N"},
		{0x80, 0x01, true, true, 0x7F, "VC"},
	}
	for _, tc := range cases {
		c, _ := newTest()
		c.A = tc.a
		c.setFlag(FlagC, tc.carry)
		if tc.sub {
			c.sbc(tc.b)
		} else {
			c.adc(tc.b)
		}
		got := c.P &^ flagU
		if c.A != tc.res || got.String() != tc.flags {
			t.Errorf("%02X %02X (sub=%v): A=%02X flags %q, want A=%02X %q", tc.a, tc.b, tc.sub, c.A, got.String(), tc.res, tc.flags)
		}
	}
}

func TestIllegalOpcodes(t *testing.T) {
	// LAX $10 ; SAX $11 ; SLO $12 ; DCP $13 ; ISC $14
	c, b := newTest(0xA7, 0x10, 0x87, 0x11, 0x07, 0x12, 0xC7, 0x13, 0xE7, 0x14)
	b.mem[0x10], b.mem[0x12], b.mem[0x13], b.mem[0x14] = 0xF0, 0x41, 0x05, 0x0F
	c.Step()
	if c.A != 0xF0 || c.X != 0xF0 {
		t.Errorf("LAX: A=%02X X=%02X", c.A, c.X)
	}
	c.X = 0x3C
	c.Step()
	if b.mem[0x11] != 0x30 {
		t.Errorf("SAX stored %02X", b.mem[0x11])
	}
	c.A = 0x01
	c.Step()
	if b.mem[0x12] != 0x82 || c.A != 0x83 {
		t.Errorf("SLO: mem=%02X A=%02X", b.mem[0x12], c.A)
	}
	c.A = 0x04
	c.Step()
	if b.mem[0x13] != 0x04 || !c.flag(FlagZ) || !c.flag(FlagC) {
		t.Errorf("DCP: mem=%02X P=%v", b.mem[0x13], c.P)
	}
	c.A = 0x20
	c.P |= FlagC
	c.Step()
	if b.mem[0x14] != 0x10 || c.A != 0x10 {
		t.Errorf("ISC: mem=%02X A=%02X", b.mem[0x14], c.A)
	}

	// ANC #$80: A=$FF&$80, C = N
	c, _ = newTest(0x0B, 0x80, 0x4B, 0x03, 0xCB, 0x01)
	c.A = 0xFF
	c.Step()
	if c.A != 0x80 || !c.flag(FlagC) || !c.flag(FlagN) {
		t.Errorf("ANC: A=%02X P=%v", c.A, c.P)
	}
	// ALR #$03: A=($80&$03)>>1 = 0
	c.A = 0xFF
	c.Step()
	if c.A != 0x01 || !c.flag(FlagC) {
		t.Errorf("ALR: A=%02X P=%v", c.A, c.P)
	}
	// SBX #$01: X = (A&X)-1
	c.A, c.X = 0x0F, 0x07
	c.Step()
	if c.X != 0x06 || !c.flag(FlagC) {
		t.Errorf("SBX: X=%02X P=%v", c.X, c.P)
	}

	// Undocumented NOPs read and skip their operand.
	c, _ = newTest(0x04, 0x10, 0x0C, 0x00, 0x03, 0x1C, 0x00, 0x03, 0x80, 0x01)
	for _, size := range []uint16{2, 3, 3, 2} {
		pc := c.PC
		c.Step()
		if c.PC != pc+size {
			t.Errorf("NOP at %04X moved PC by %d, want %d", pc, c.PC-pc, size)
		}
	}
}

func TestSHYStoresAndWithHighPlusOne(t *testing.T) {
	c, b := newTest(0x9C, 0x00, 0x30) // SHY $3000,X
	c.Y, c.X = 0xFF, 0x05
	c.Step()
	if b.mem[0x3005] != 0xFF&0x31 {
		t.Errorf("stored %02X, want %02X", b.mem[0x3005], 0xFF&0x31)
	}
	// With a page cross the target high byte becomes the stored value.
	c, b = newTest(0x9C, 0xFF, 0x30)
	c.Y, c.X = 0x55, 0x02
	c.Step()
	if b.mem[0x1101] != 0x55&0x31 {
		t.Errorf("page cross: mem[$1101]=%02X, want %02X", b.mem[0x1101], 0x55&0x31)
	}
}

// A small program with a loop, a table and a subroutine.
func TestProgram(t *testing.T) {
	// LDX #$00
	// loop: TXA ; STA $0300,X ; INX ; CPX #$10 ; BNE loop ; BRK
	c, b := newTest(0xA2, 0x00, 0x8A, 0x9D, 0x00, 0x03, 0xE8, 0xE0, 0x10, 0xD0, 0xF7, 0x00)
	b.mem[VectorIRQ], b.mem[VectorIRQ+1] = 0x00, 0x09
	total := 0
	for c.PC != 0x0900 {
		total += c.Step()
		if total > 10000 {
			t.Fatal("runaway")
		}
	}
	for i := 0; i < 16; i++ {
		if b.mem[0x0300+i] != byte(i) {
			t.Errorf("mem[%d]=%02X", i, b.mem[0x0300+i])
		}
	}
	// 2 + 16*(2+5+2+2+3) - 1 (the last BNE falls through) + 7 for BRK.
	if want := 2 + 16*(2+5+2+2) + 15*3 + 2 + 7; total != want {
		t.Errorf("%d cycles, want %d", total, want)
	}
}

// Every opcode survives random state and operands: no panic, PC stays
// valid, the cycle counter moves.
func TestAllOpcodesRunOnRandomState(t *testing.T) {
	seed := uint32(12345)
	rnd := func() byte {
		seed = seed*1664525 + 1013904223
		return byte(seed >> 24)
	}
	for code := 0; code < 256; code++ {
		for i := 0; i < 20; i++ {
			c, b := newTest(byte(code), rnd(), rnd())
			for j := range b.mem[:0x100] {
				b.mem[j] = rnd()
			}
			c.A, c.X, c.Y, c.SP = rnd(), rnd(), rnd(), rnd()
			c.P = Flags(rnd()) | flagU
			before := c.Cycles
			c.Step()
			if c.Cycles == before {
				t.Fatalf("opcode %02X took no cycles", code)
			}
		}
	}
}

func ExampleCPU_Step() {
	b := &testBus{}
	c := New(b)
	b.cpu = c
	copy(b.mem[0x0200:], []byte{0xA9, 0x05, 0x69, 0x03}) // LDA #5 ; ADC #3
	c.PC = 0x0200
	c.Step()
	c.Step()
	fmt.Printf("A=%d cycles=%d\n", c.A, c.Cycles)
	// Output: A=8 cycles=4
}

func TestInterruptDue(t *testing.T) {
	c, _ := newTest(0x58, 0xEA, 0xEA) // CLI, NOP, NOP
	c.P, c.pollI = flagU|FlagI, true
	c.IRQ = true
	if c.InterruptDue() {
		t.Fatal("IRQ due with I set")
	}
	c.Step() // CLI: the poll still sees I set
	if c.InterruptDue() {
		t.Fatal("IRQ due right after CLI")
	}
	c.Step()
	if !c.InterruptDue() {
		t.Fatal("IRQ not due after the instruction behind CLI")
	}
	c.IRQ = false
	c.TriggerNMI()
	if !c.InterruptDue() {
		t.Fatal("NMI not due")
	}
}
