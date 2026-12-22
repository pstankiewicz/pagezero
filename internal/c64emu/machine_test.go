package c64emu

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/vicerom"
	"pagezero/internal/vicii"
)

// Synthetic ROMs: no real ROM data is needed. The KERNAL loops at $E000,
// its IRQ routine at $E100 counts in $02 and acknowledges CIA 1, the NMI
// routine at $E200 counts in $03 and acknowledges CIA 2. BASIC is filled
// with $BA, the character ROM with $C5.
func synthROMs(t testing.TB) *ROMSet {
	t.Helper()
	k := bytes.Repeat([]byte{0xEA}, KernalSize)
	put := func(addr uint16, code ...byte) { copy(k[addr-0xE000:], code) }
	put(0xE000, 0x4C, 0x00, 0xE0)                   // JMP $E000
	put(0xE100, 0xE6, 0x02, 0xAD, 0x0D, 0xDC, 0x40) // INC $02, LDA $DC0D, RTI
	put(0xE200, 0xE6, 0x03, 0xAD, 0x0D, 0xDD, 0x40) // INC $03, LDA $DD0D, RTI
	put(0xFFFA, 0x00, 0xE2, 0x00, 0xE0, 0x00, 0xE1) // NMI, RESET, IRQ
	set, err := NewROMSet(k, bytes.Repeat([]byte{0xBA}, BasicSize), bytes.Repeat([]byte{0xC5}, ChargenSize))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func newSynth(t testing.TB, cfg Config) *Machine {
	t.Helper()
	cfg.ROMs = synthROMs(t)
	m, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// run puts code at $1000 and runs it from there.
func runCode(m *Machine, cycles int, code ...byte) {
	copy(m.ram[0x1000:], code)
	r := m.Registers()
	r.PC = 0x1000
	m.SetRegisters(r)
	m.RunCycles(cycles)
}

func TestNewNeedsROMs(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("no ROMs accepted")
	}
	if _, err := NewROMSet(make([]byte, 100), make([]byte, BasicSize), make([]byte, ChargenSize)); err == nil {
		t.Fatal("short KERNAL accepted")
	}
}

func TestResetVectorAndCycles(t *testing.T) {
	m := newSynth(t, Config{})
	if pc := m.Registers().PC; pc != 0xE000 {
		t.Fatalf("PC $%04X", pc)
	}
	c0 := m.Cycles()
	m.RunFrame()
	if m.Frame() != 1 {
		t.Fatalf("frame %d", m.Frame())
	}
	m.Reset()
	if m.Cycles() < c0 || m.Frame() != 0 {
		t.Fatal("reset moved the cycle counter back or kept the frame")
	}
}

func TestPLABanking(t *testing.T) {
	m := newSynth(t, Config{})
	m.ram[0xA000], m.ram[0xD000+0x800], m.ram[0xE000] = 0x11, 0x22, 0x33
	m.Poke(0, 0x07)
	for port := byte(0); port < 8; port++ {
		m.Poke(1, port)
		lo, hi, ch := port&1 != 0, port&2 != 0, port&4 != 0
		wantA := byte(0x11)
		if lo && hi {
			wantA = 0xBA
		}
		wantE := byte(0x33)
		if hi {
			wantE = 0x4C
		}
		// $D800 is colour RAM with I/O in: low nibble 0 here.
		var wantD byte
		switch {
		case !lo && !hi:
			wantD = 0x22
		case ch:
			wantD = m.Peek(0xD800) // colour RAM
		default:
			wantD = 0xC5
		}
		if got := m.Peek(0xA000); got != wantA {
			t.Errorf("$01=%d: $A000 = %02X, want %02X", port, got, wantA)
		}
		if got := m.Peek(0xE000); got != wantE {
			t.Errorf("$01=%d: $E000 = %02X, want %02X", port, got, wantE)
		}
		if got := m.Peek(0xD800); got != wantD {
			t.Errorf("$01=%d: $D800 = %02X, want %02X", port, got, wantD)
		}
		if ch && (lo || hi) && m.rmap[0xD] != mIO || !ch && (lo || hi) && m.rmap[0xD] != mChar {
			t.Errorf("$01=%d: $D000 map %d", port, m.rmap[0xD])
		}
	}
	// Writes under ROM go to RAM.
	m.Poke(1, 0x07)
	m.Poke(0xA000, 0x99)
	m.Poke(0xE000, 0x98)
	if m.ram[0xA000] != 0x99 || m.ram[0xE000] != 0x98 || m.Peek(0xA000) != 0xBA {
		t.Fatal("write under ROM")
	}
	// Input bits of the port read through the pull-ups.
	m.Poke(0, 0x00)
	if m.rmap[0xE] != mKernal || m.rmap[0xD] != mIO {
		t.Fatal("pull-ups do not select the default map")
	}
	if got := m.Peek(1); got != portInputs {
		t.Fatalf("$01 with all inputs = %02X", got)
	}
}

func TestColourRAMAndSIDMirrors(t *testing.T) {
	fa := &fakeAudio{}
	m := newSynth(t, Config{Audio: fa})
	m.Poke(0xD800, 0xF7)
	if m.color[0] != 7 || m.Peek(0xD800)&0x0F != 7 {
		t.Fatal("colour RAM")
	}
	m.Poke(0xD7F8, 0x42) // mirror of $D418
	if len(fa.writes) != 1 || fa.writes[0].reg != 0x18 || fa.writes[0].v != 0x42 {
		t.Fatalf("SID writes %+v", fa.writes)
	}
	fa.osc = 0x5A
	if m.Peek(0xD41B) != 0 || m.read(0xD41B) != 0x5A {
		t.Fatal("OSC3 read")
	}
	// VIC registers mirror every 64 bytes.
	m.Poke(0xD3E0, 0x05) // $D020
	if m.vreg[0x20] != 0x05 || m.Peek(0xD020)&0x0F != 5 {
		t.Fatal("VIC mirror")
	}
}

type audioWrite struct {
	cycle  uint64
	reg, v byte
}

type fakeAudio struct {
	writes []audioWrite
	osc    byte
	synced uint64
	resets int
}

func (f *fakeAudio) Write(c uint64, reg, v byte) { f.writes = append(f.writes, audioWrite{c, reg, v}) }
func (f *fakeAudio) Read(c uint64, reg byte) byte {
	if reg == 0x1B {
		return f.osc
	}
	return 0
}
func (f *fakeAudio) Sync(c uint64) { f.synced = c }
func (f *fakeAudio) Reset()        { f.resets++ }

func TestSIDWriteCycle(t *testing.T) {
	fa := &fakeAudio{}
	m := newSynth(t, Config{Audio: fa})
	m.RunFrame() // past the start, no badlines with the screen off
	// LDA #$0F (2), STA $D418 (4): the write is in the 6th cycle.
	start := m.Cycles()
	runCode(m, 6, 0xA9, 0x0F, 0x8D, 0x18, 0xD4)
	if len(fa.writes) != 1 || fa.writes[0].cycle != start+6 {
		t.Fatalf("writes %+v, start %d", fa.writes, start)
	}
	m.RunFrame()
	if fa.synced != m.base+2*CyclesPerFrame {
		t.Fatalf("sync at %d", fa.synced)
	}
}

func TestCIATimerAContinuousAndOneShot(t *testing.T) {
	var c cia
	c.reset()
	c.write(0x04, 9)
	c.write(0x05, 0) // stopped: loads the counter
	c.write(0x0E, 0x01)
	var under []int
	for i := 1; i <= 40; i++ {
		c.tick()
		if c.icr&icrTA != 0 {
			under = append(under, i)
			c.icr = 0
		}
	}
	// One cycle of start delay, then 10 cycles per period.
	if len(under) != 3 || under[1]-under[0] != 10 || under[0] != 11 {
		t.Fatalf("underflows at %v", under)
	}
	c.write(0x0E, 0x00)
	c.write(0x0E, 0x19) // one-shot, force load, start
	n := 0
	for i := 0; i < 40; i++ {
		c.tick()
		if c.icr&icrTA != 0 {
			n++
			c.icr = 0
		}
	}
	if n != 1 || c.cra&1 != 0 {
		t.Fatalf("one-shot: %d underflows, cra %02X", n, c.cra)
	}
}

func TestCIATimerBCountsA(t *testing.T) {
	var c cia
	c.reset()
	c.write(0x04, 1)
	c.write(0x05, 0)
	c.write(0x06, 2)
	c.write(0x07, 0)
	c.write(0x0F, 0x41) // count A underflows, start
	c.write(0x0E, 0x01)
	firstB := 0
	for i := 1; i <= 20 && firstB == 0; i++ {
		c.tick()
		if c.icr&icrTB != 0 {
			firstB = i
		}
	}
	// A underflows every 2 cycles from cycle 3; B needs 3 of them.
	if firstB == 0 || firstB > 10 {
		t.Fatalf("timer B underflow at %d", firstB)
	}
}

func TestCIAICRAndLine(t *testing.T) {
	var c cia
	c.reset()
	c.write(0x04, 0)
	c.write(0x05, 0)
	c.write(0x0D, 0x81) // enable timer A
	c.write(0x0E, 0x01)
	c.tick() // start delay
	c.tick() // underflow: flag set
	if c.icr&icrTA == 0 || c.irq() {
		t.Fatal("flag must come before the line")
	}
	c.tick()
	if !c.irq() {
		t.Fatal("line not active a cycle later")
	}
	if v := c.read(0x0D); v != 0x81 {
		t.Fatalf("ICR read %02X", v)
	}
	if c.irq() || c.icr != 0 {
		t.Fatal("read did not clear")
	}
	c.write(0x0D, 0x01) // disable
	c.tick()
	c.tick()
	if c.irq() {
		t.Fatal("masked flag raised the line")
	}
	if v := c.peek(0x0D); v != 0x01 {
		t.Fatalf("masked flag reads %02X", v)
	}
}

func TestCIATOD(t *testing.T) {
	var c cia
	c.reset()
	c.write(0x0E, 0x80) // 50 Hz
	c.write(0x0B, 0x01) // hours: stops
	c.write(0x0A, 0x59)
	c.write(0x09, 0x59)
	c.write(0x08, 0x09) // tenths: runs
	c.write(0x0F, 0x80) // alarm
	c.write(0x0B, 0x02)
	c.write(0x0A, 0x00)
	c.write(0x09, 0x00)
	c.write(0x08, 0x00)
	c.write(0x0F, 0x00)
	if h := c.read(0x0B); h != 0x01 {
		t.Fatalf("hours %02X", h)
	}
	// The registers are latched until the tenths are read.
	for i := 0; i < 5; i++ {
		c.todPulse()
	}
	if c.read(0x0A) != 0x59 || c.read(0x09) != 0x59 || c.read(0x08) != 0x09 {
		t.Fatal("latch")
	}
	if c.read(0x0B) != 0x02 || c.read(0x08) != 0x00 {
		t.Fatal("hour carry")
	}
	if c.icr&icrALM == 0 {
		t.Fatal("alarm")
	}
	// Writing 12 to the hours flips AM/PM.
	c.write(0x0B, 0x12)
	if c.read(0x0B) != 0x92 {
		t.Fatal("12 flips PM")
	}
	c.read(0x08)
}

func TestTODRunsAt50Hz(t *testing.T) {
	m := newSynth(t, Config{})
	m.Poke(0xDC0E, 0x80)
	m.Poke(0xDC0B, 0x00)
	m.Poke(0xDC08, 0x00)
	for i := 0; i < 50; i++ { // one second
		m.RunFrame()
	}
	m.Peek(0xDC08)
	sec, tenth := m.read(0xDC09), m.read(0xDC08)
	if sec != 0x00 || tenth < 8 {
		t.Fatalf("after 50 frames: %02X.%d", sec, tenth)
	}
}

func TestCIA1IRQReachesCPU(t *testing.T) {
	m := newSynth(t, Config{})
	// Timer A 1000 cycles, IRQ on, CLI, loop.
	runCode(m, 5000,
		0xA9, 0xE8, 0x8D, 0x04, 0xDC, // LDA #$E8 STA $DC04
		0xA9, 0x03, 0x8D, 0x05, 0xDC, // LDA #$03 STA $DC05
		0xA9, 0x81, 0x8D, 0x0D, 0xDC, // enable
		0xA9, 0x11, 0x8D, 0x0E, 0xDC, // force load, start
		0x58,             // CLI
		0x4C, 0x15, 0x10, // JMP *
	)
	if n := m.ram[2]; n < 3 || n > 6 {
		t.Fatalf("%d interrupts in 5000 cycles", n)
	}
}

func TestNMIFromCIA2AndRestore(t *testing.T) {
	m := newSynth(t, Config{})
	runCode(m, 100, 0x4C, 0x00, 0x10) // JMP *
	m.Restore()
	m.RunCycles(50)
	if m.ram[3] != 1 {
		t.Fatalf("RESTORE: %d NMIs", m.ram[3])
	}
	// CIA 2 timer A NMI.
	m.Poke(0xDD04, 50)
	m.Poke(0xDD05, 0)
	m.Poke(0xDD0D, 0x81)
	m.Poke(0xDD0E, 0x19) // one-shot
	m.RunCycles(200)
	if m.ram[3] != 2 {
		t.Fatalf("CIA 2: %d NMIs", m.ram[3])
	}
	// While CIA 2 holds the line (not acknowledged), RESTORE makes no edge:
	// with the KERNAL off, an NMI routine in RAM that does not read $DD0D.
	copy(m.ram[0x1100:], []byte{0xE6, 0x03, 0x40}) // INC $03, RTI
	m.ram[0xFFFA], m.ram[0xFFFB] = 0x00, 0x11
	m.Poke(0, 0x07)
	m.Poke(1, 0x35)
	m.cia2.icr |= icrTA
	m.RunCycles(100)
	if m.ram[3] != 3 || !m.cia2.irq() {
		t.Fatalf("held line: %d NMIs", m.ram[3])
	}
	n := m.ram[3]
	m.Restore()
	m.RunCycles(50)
	if m.ram[3] != n {
		t.Fatal("RESTORE went through a held NMI line")
	}
}

func TestKeyboardMatrixAndJoysticks(t *testing.T) {
	m := newSynth(t, Config{})
	m.Poke(0xDC02, 0xFF) // port A out
	m.Poke(0xDC03, 0x00) // port B in
	m.SetKey(1, 2, true) // A
	m.Poke(0xDC00, ^byte(1<<1))
	if v := m.Peek(0xDC01); v != ^byte(1<<2) {
		t.Fatalf("row 1: %02X", v)
	}
	m.Poke(0xDC00, ^byte(1<<2))
	if v := m.Peek(0xDC01); v != 0xFF {
		t.Fatalf("row 2: %02X", v)
	}
	m.SetKey(1, 2, false)
	m.Poke(0xDC00, 0x00)
	if v := m.Peek(0xDC01); v != 0xFF {
		t.Fatalf("released: %02X", v)
	}
	// Reverse scan: port B out, port A in.
	m.SetKey(6, 4, true)
	m.Poke(0xDC02, 0x00)
	m.Poke(0xDC03, 0xFF)
	m.Poke(0xDC01, ^byte(1<<4))
	if v := m.Peek(0xDC00); v != ^byte(1<<6) {
		t.Fatalf("reverse: %02X", v)
	}
	m.ReleaseKeys()
	m.SetJoystick(2, JoyFire|JoyUp)
	m.SetJoystick(1, JoyLeft)
	m.Poke(0xDC02, 0x00)
	m.Poke(0xDC03, 0x00)
	if v := m.Peek(0xDC00); v != 0xFF&^0x11 {
		t.Fatalf("joystick 2: %02X", v)
	}
	if v := m.Peek(0xDC01); v != 0xFF&^0x04 {
		t.Fatalf("joystick 1: %02X", v)
	}
	m.SetKey(8, 0, true) // ignored
}

func TestVICBankAndVideoBus(t *testing.T) {
	m := newSynth(t, Config{})
	bus := m.VideoBus()
	m.ram[0x1000], m.ram[0x5000], m.ram[0x9000], m.ram[0xD000] = 1, 2, 3, 4
	m.color[5] = 9
	m.Poke(0xDD02, 0x03)
	for _, tc := range []struct {
		pa   byte
		want byte
	}{{3, 0xC5}, {2, 2}, {1, 0xC5}, {0, 4}} {
		m.Poke(0xDD00, tc.pa)
		if got := bus.VICRead(0x1000); got != tc.want {
			t.Errorf("$DD00=%d: $1000 in bank reads %02X, want %02X", tc.pa, got, tc.want)
		}
	}
	m.Poke(0xDD00, 3)
	m.ram[0x3FFF] = 0x77
	if bus.VICRead(0x3FFF) != 0x77 || bus.ColorRead(0x405) != 9 {
		t.Fatal("bank 0 RAM or colour")
	}
	// DDR input: pulled up, bank 0.
	m.Poke(0xDD02, 0)
	if m.vicBase != 0 {
		t.Fatalf("base %04X", m.vicBase)
	}
}

type fakeVideo struct {
	steps    int
	lastLine uint16
	ss, sb   byte
}

func (f *fakeVideo) Step(c vicii.Cycle, regs *[0x40]byte, bus VideoBus) {
	f.steps++
	f.lastLine = c.Line
}

func (f *fakeVideo) Collisions() (byte, byte) {
	ss, sb := f.ss, f.sb
	f.ss, f.sb = 0, 0
	return ss, sb
}

func TestVideoStepsAndCollisions(t *testing.T) {
	fv := &fakeVideo{}
	m := newSynth(t, Config{Video: fv})
	m.RunFrame()
	if fv.steps != CyclesPerFrame || fv.lastLine != LinesPerFrame-1 {
		t.Fatalf("%d steps, last line %d", fv.steps, fv.lastLine)
	}
	m.Poke(0xD01A, 0x04) // sprite-sprite IRQ on
	fv.ss = 0x03
	if v := m.read(0xD01E); v != 0x03 {
		t.Fatalf("$D01E %02X", v)
	}
	if v := m.Peek(0xD019); v&0x84 != 0x84 {
		t.Fatalf("$D019 %02X", v)
	}
	if m.read(0xD01E) != 0 {
		t.Fatal("collision register not cleared by the read")
	}
	m.Poke(0xD019, 0x04)
	if m.Peek(0xD019)&0x04 != 0 {
		t.Fatal("flag not acknowledged")
	}
	fv.sb = 0x80
	m.RunCycles(CyclesPerLine * 2)
	if m.Peek(0xD01F) != 0x80 || m.Peek(0xD019)&0x02 == 0 {
		t.Fatal("sprite-background latch")
	}
}

func TestRasterIRQ(t *testing.T) {
	m := newSynth(t, Config{})
	m.RunFrame()
	runCode(m, 3*CyclesPerFrame,
		0xA9, 0x64, 0x8D, 0x12, 0xD0, // raster 100
		0xA9, 0x01, 0x8D, 0x1A, 0xD0, // raster IRQ on
		0xA9, 0x7F, 0x8D, 0x0D, 0xDC, // CIA 1 off
		0x58,             // CLI
		0x4C, 0x10, 0x10, // JMP *
	)
	// The handler does not acknowledge the VIC, so it runs again and again;
	// it must at least run.
	if m.ram[2] == 0 {
		t.Fatal("no raster interrupt")
	}
}

func TestBadlineStallsCPU(t *testing.T) {
	m := newSynth(t, Config{})
	m.Poke(0xD011, 0x1B) // screen on
	m.RunFrame()
	m.RunFrame()
	// Count NOPs in a frame with and without badlines.
	count := func() int {
		n := 0
		m.OnExec = func(pc uint16) bool { n++; return false }
		m.RunFrame()
		m.OnExec = nil
		return n
	}
	runCode(m, 1, 0x4C, 0x00, 0x10)
	on := count()
	m.Poke(0xD011, 0x0B)
	m.RunFrame()
	off := count()
	if on >= off {
		t.Fatalf("instructions with badlines %d, without %d", on, off)
	}
}

func TestExecAndAccessHooks(t *testing.T) {
	m := newSynth(t, Config{})
	copy(m.ram[0x1000:], []byte{0xEA, 0xEA, 0x8D, 0x00, 0x20, 0x4C, 0x00, 0x10}) // NOP NOP STA $2000 JMP $1000
	r := m.Registers()
	r.PC = 0x1000
	m.SetRegisters(r)
	m.OnExec = func(pc uint16) bool { return pc == 0x1001 }
	if got := m.RunFrame(); got != StopExec || m.Registers().PC != 0x1001 {
		t.Fatalf("exec stop %v at %04X", got, m.Registers().PC)
	}
	m.OnExec = nil
	m.OnAccess = func(addr uint16, v byte, write bool) bool { return write && addr == 0x2000 }
	if got := m.RunFrame(); got != StopAccess || m.Registers().PC != 0x1005 {
		t.Fatalf("access stop %v at %04X", got, m.Registers().PC)
	}
	m.OnAccess = nil
	// Resume: the frame finishes.
	if got := m.RunFrame(); got != StopNone {
		t.Fatal(got)
	}
	// After a stop the instruction runs on resume without stopping again.
	m.OnExec = func(pc uint16) bool { return pc == 0x1000 }
	if m.RunFrame() != StopExec {
		t.Fatal("no stop")
	}
	if m.RunCycles(3) != StopNone || m.Registers().PC == 0x1000 {
		t.Fatal("resume stopped again at once")
	}
}

func TestJam(t *testing.T) {
	m := newSynth(t, Config{})
	runCode(m, 1, 0x02)
	if m.RunFrame() != StopJam || !m.Jammed() {
		t.Fatal("JAM")
	}
	m.Reset()
	if m.Jammed() {
		t.Fatal("reset keeps the jam")
	}
}

func TestLoadPRGSetsBASICPointers(t *testing.T) {
	m := newSynth(t, Config{})
	m.ram[0x2B], m.ram[0x2C] = 0x01, 0x08
	load, end, err := m.LoadPRG([]byte{0x01, 0x08, 1, 2, 3})
	if err != nil || load != 0x0801 || end != 0x0804 {
		t.Fatal(load, end, err)
	}
	if m.ram[0x2D] != 0x04 || m.ram[0x2E] != 0x08 || m.ram[0x31] != 0x04 || m.ram[0x0803] != 3 {
		t.Fatal("pointers")
	}
	m.ram[0x2D] = 0
	if _, _, err := m.LoadPRG([]byte{0x00, 0xC0, 9}); err != nil || m.ram[0xC000] != 9 || m.ram[0x2D] != 0 {
		t.Fatal("machine code load changed BASIC pointers")
	}
	if _, _, err := m.LoadPRG([]byte{0xFF, 0xFF, 1, 2}); err == nil {
		t.Fatal("overflow accepted")
	}
	if _, _, err := m.LoadPRG([]byte{1}); err == nil {
		t.Fatal("short accepted")
	}
}

func TestTypeFeedsKeyboardBuffer(t *testing.T) {
	m := newSynth(t, Config{})
	m.ram[kbMax] = 10
	m.ram[kbCount] = 0
	if n := m.Type("print 1\n~"); n != 8 {
		t.Fatalf("took %d", n)
	}
	m.RunFrame()
	if m.ram[kbCount] != 8 || string(m.ram[kbBuf:kbBuf+7]) != "PRINT 1" || m.ram[kbBuf+7] != 0x0D {
		t.Fatalf("buffer % x", m.ram[kbBuf:kbBuf+10])
	}
}

func TestROMLoaderFromFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, n int) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, bytes.Repeat([]byte{7}, n), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	src := ROMSource{Kernal: write("k", KernalSize), Basic: write("b", BasicSize), Chargen: write("c", ChargenSize)}
	set, err := LoadROMs(src)
	if err != nil {
		t.Fatal(err)
	}
	if set.Info[vicerom.Kernal].Known != "" || !strings.Contains(set.Notes()[0], "not a known image") {
		t.Fatal(set.Notes())
	}
	// Synthetic KERNAL: the traps cannot work.
	m, err := New(Config{ROMs: set})
	if err != nil {
		t.Fatal(err)
	}
	if m.DriveTrapsOn() || !strings.Contains(m.TrapNote(), "virtual drive is off") {
		t.Fatal(m.TrapNote())
	}
	src.Basic = write("short", 100)
	if _, err := LoadROMs(src); err == nil {
		t.Fatal("short BASIC accepted")
	}
	src.Basic = filepath.Join(dir, "missing")
	if _, err := LoadROMs(src); err == nil {
		t.Fatal("missing file accepted")
	}
	// No path and no VICE: an error, not a panic.
	if _, err := LoadROMs(ROMSource{}); err == nil {
		t.Fatal("nothing accepted")
	}
	info := ROMInfo{Kind: vicerom.Kernal, CRC: 0xDBE3E7C7, Known: knownROMs[0xDBE3E7C7]}
	if info.Note() != "KERNAL ROM 901227-03" {
		t.Fatal(info.Note())
	}
}

// E56-B4: the high latch byte never starts a timer; only the control
// register does (a 6526, not a 6522).
func TestCIAHighLatchByteDoesNotStart(t *testing.T) {
	var c cia
	c.reset()
	c.write(0x0E, 0x08) // one-shot, not started
	c.write(0x04, 0x10)
	c.write(0x05, 0x00)
	c.write(0x0F, 0x08)
	c.write(0x06, 0x10)
	c.write(0x07, 0x00)
	if c.cra&1 != 0 || c.crb&1 != 0 {
		t.Fatalf("started: cra %02X crb %02X", c.cra, c.crb)
	}
	if c.ta != 0x10 || c.tb != 0x10 {
		t.Fatalf("a stopped timer should load: %04X %04X", c.ta, c.tb)
	}
	for i := 0; i < 100; i++ {
		c.tick()
	}
	if c.icr != 0 || c.ta != 0x10 {
		t.Fatalf("ran: icr %02X ta %04X", c.icr, c.ta)
	}
	c.write(0x0E, 0x09) // start
	n := 0
	for i := 0; i < 100; i++ {
		c.tick()
		if c.icr&icrTA != 0 {
			n++
			c.icr = 0
		}
	}
	if n != 1 || c.cra&1 != 0 {
		t.Fatalf("one-shot: %d underflows, cra %02X", n, c.cra)
	}
}

// E56-P5: a machine Reset resets the SID.
func TestResetResetsAudio(t *testing.T) {
	fa := &fakeAudio{}
	m := newSynth(t, Config{Audio: fa})
	before := fa.resets
	m.Reset()
	if fa.resets != before+1 {
		t.Fatalf("resets %d, want %d", fa.resets, before+1)
	}
}

// E56-R5: the collision flag is raised in the cycle the pixels meet, not at
// the next line start.
func TestCollisionPolledEveryCycle(t *testing.T) {
	fv := &fakeVideo{}
	m := newSynth(t, Config{Video: fv})
	m.RunFrame()
	m.RunCycles(10) // somewhere inside a line
	fv.ss = 0x03
	m.RunCycles(1)
	if m.colFlags&4 == 0 {
		t.Fatal("collision flag not raised within a cycle")
	}
}

// E56-P6: a KERNAL file in the BASIC slot and the reverse are refused.
func TestROMWrongSlotRefused(t *testing.T) {
	dir := t.TempDir()
	basic := bytes.Repeat([]byte{0xBA}, BasicSize)
	copy(basic[0:], []byte{0x94, 0xE3, 0x7B, 0xE3})
	copy(basic[4:], "CBMBASIC")
	kernal := bytes.Repeat([]byte{0xEA}, KernalSize)
	copy(kernal[0x1FFA:], []byte{0x43, 0xFE, 0xE2, 0xFC, 0x48, 0xFF})
	put := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	chargen := put("c", make([]byte, ChargenSize))
	kp, bp := put("k", kernal), put("b", basic)
	if _, err := LoadROMs(ROMSource{Kernal: kp, Basic: bp, Chargen: chargen}); err != nil {
		t.Fatalf("right slots: %v", err)
	}
	_, err := LoadROMs(ROMSource{Kernal: bp, Basic: bp, Chargen: chargen})
	if !errors.Is(err, ErrROMWrongKind) || !errors.Is(err, ErrROM) || !strings.Contains(err.Error(), "this is the BASIC ROM, not the KERNAL ROM") {
		t.Fatalf("BASIC as KERNAL: %v", err)
	}
	_, err = LoadROMs(ROMSource{Kernal: kp, Basic: kp, Chargen: chargen})
	if !errors.Is(err, ErrROMWrongKind) || !strings.Contains(err.Error(), "this is the KERNAL ROM, not the BASIC ROM") {
		t.Fatalf("KERNAL as BASIC: %v", err)
	}
	if _, err := NewROMSet(basic, kernal, make([]byte, ChargenSize)); !errors.Is(err, ErrROMWrongKind) {
		t.Fatalf("NewROMSet swapped: %v", err)
	}
}

func TestRealROMsAreTheRightKind(t *testing.T) {
	set := realROMs(t)
	if k, ok := romKindOf(set.Kernal); !ok || k != vicerom.Kernal {
		t.Fatal("real KERNAL not recognised")
	}
	if k, ok := romKindOf(set.Basic); !ok || k != vicerom.Basic {
		t.Fatal("real BASIC not recognised")
	}
}
