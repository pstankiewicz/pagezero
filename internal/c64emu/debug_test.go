package c64emu

import "testing"

func TestEnteredReportsInterrupts(t *testing.T) {
	m := newSynth(t, Config{})
	type entry struct {
		pc   uint16
		kind Interrupt
		from uint16
	}
	var got []entry
	m.OnExec = func(pc uint16) bool {
		if k, from := m.Entered(); k != IntNone {
			got = append(got, entry{pc, k, from})
		}
		return false
	}
	// CLI, then a CIA 1 timer A interrupt while the CPU loops at $1001.
	m.Poke(0xDC04, 0x10)
	m.Poke(0xDC05, 0x00)
	m.Poke(0xDC0D, 0x81)
	m.Poke(0xDC0E, 0x11)
	runCode(m, 200, 0x58, 0x4C, 0x01, 0x10) // CLI; JMP $1001
	if len(got) == 0 || got[0].pc != 0xE100 || got[0].kind != IntIRQ || got[0].from&0xFFF0 != 0x1000 {
		t.Fatalf("IRQ entries %+v", got)
	}
	got = nil
	m.Restore()
	m.RunCycles(100)
	nmi := false
	for _, e := range got {
		nmi = nmi || e.kind == IntNMI && e.pc == 0xE200
	}
	if !nmi {
		t.Fatalf("no NMI entry in %+v", got)
	}
}

func TestEnteredKeptAcrossAnExecStop(t *testing.T) {
	m := newSynth(t, Config{})
	stop := true
	m.OnExec = func(pc uint16) bool {
		k, _ := m.Entered()
		if pc == 0xE100 && k == IntIRQ && stop {
			stop = false
			return true
		}
		return false
	}
	m.Poke(0xDC04, 0x10)
	m.Poke(0xDC05, 0x00)
	m.Poke(0xDC0D, 0x81)
	m.Poke(0xDC0E, 0x11)
	copy(m.ram[0x1000:], []byte{0x58, 0x4C, 0x01, 0x10})
	r := m.Registers()
	r.PC = 0x1000
	m.SetRegisters(r)
	if m.RunCycles(400) != StopExec || m.Registers().PC != 0xE100 {
		t.Fatalf("no stop at the handler: PC $%04x", m.Registers().PC)
	}
}

func TestPeekBanks(t *testing.T) {
	m := newSynth(t, Config{})
	m.PokeRAM(0xA000, 0x11)
	m.PokeRAM(0xD000, 0x22)
	if m.Peek(0xA000) != 0xBA || m.PeekROM(0xA000) != 0xBA || m.PeekRAM(0xA000) != 0x11 {
		t.Fatal("BASIC area")
	}
	if m.PeekROM(0xD000) != 0xC5 || m.PeekROM(0x2000) != m.PeekRAM(0x2000) {
		t.Fatal("ROM bank")
	}
	if ddr, port := m.Port(); ddr != 0 || port&7 != 7 {
		t.Fatalf("port %02x %02x", ddr, port)
	}
	m.PokeIO(0xD020, 0x07)
	m.Poke(0, 0x2F)
	m.Poke(1, 0x30) // all RAM
	if m.Peek(0xD000) != 0x22 || m.PeekIO(0xD020)&0x0F != 0x07 {
		t.Fatalf("I/O bank with RAM mapped: %02x %02x", m.Peek(0xD000), m.PeekIO(0xD020))
	}
	m.PokeIO(0xD021, 0x03)
	if m.PeekRAM(0xD021) == 0x03 || m.PeekIO(0xD021)&0x0F != 0x03 {
		t.Fatal("PokeIO with RAM mapped")
	}
}
