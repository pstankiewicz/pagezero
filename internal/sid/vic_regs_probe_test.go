package sid

import (
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/vice/binmon"
)

// What the VIC's registers give back. The probe writes $FF, then $00, to
// every register of $D000-$D03F and reads each back; then it reads the light
// pen latches and the collision registers twice and decrements $D013 (Still
// Floateeng runs DEC $D013 as a delay and its flags go on into the tune). The
// raster registers ($D011, $D012) and the interrupt flags ($D019) depend on
// the moment and are not compared; $D015 stays 0, so that no sprite shows and
// no collision can happen.

const (
	vicProbeTable = 0xC000
	vicProbeDone  = 0xC1FF
	vicProbeLen   = 0x90
)

func vicRegsProgram() []byte {
	var code []byte
	for pass, v := range []byte{0xFF, 0x00} {
		for r := uint16(0); r < 0x40; r++ {
			w := v
			if r == 0x15 {
				w = 0
			}
			code = cat(code, lda(w), sta(0xD000+r), ldaAbs(0xD000+r), sta(vicProbeTable+uint16(pass)*0x40+r))
		}
	}
	extra := []uint16{0xD013, 0xD014, 0xD01E, 0xD01F, 0xD013, 0xD014, 0xD01E, 0xD01F}
	for i, a := range extra {
		code = cat(code, ldaAbs(a), sta(vicProbeTable+0x80+uint16(i)))
	}
	// DEC $D013: the flags (PHP) and what reads back.
	code = cat(code, []byte{0xCE, 0x13, 0xD0, 0x08, 0x68}, sta(vicProbeTable+0x88), ldaAbs(0xD013), sta(vicProbeTable+0x89))
	code = cat(sei(), code, lda(0x55), sta(vicProbeDone), jmp(0))
	n := len(code)
	code[n-2], code[n-1] = byte(0x0810+n-3), byte((0x0810+n-3)>>8)
	stub := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00}
	for len(stub) < 0x0810-0x0801+2 {
		stub = append(stub, 0)
	}
	return append(stub, code...)
}

// vicProbeMask keeps the bytes of the table that do not depend on the moment.
func vicProbeMask(b []byte) []byte {
	out := append([]byte(nil), b...)
	for pass := 0; pass < 2; pass++ {
		for _, r := range []int{0x11, 0x12, 0x19} {
			out[pass*0x40+r] = 0
		}
	}
	clear(out[0x8A:]) // not written by the probe
	return out
}

func modelVICRegs(t *testing.T, prg []byte) []byte {
	t.Helper()
	tm := machine.C64.PAL
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, palClockHz, 50)
	copy(m.ram[0x0801:], prg[2:])
	m.cpu.PC = 0x0810
	for i := 0; i < 1_000_000 && m.ram[vicProbeDone] != 0x55; i++ {
		m.sync()
		m.cpu.Step()
	}
	if m.ram[vicProbeDone] != 0x55 {
		t.Fatal("the probe did not finish in the model")
	}
	return append([]byte(nil), m.ram[vicProbeTable:vicProbeTable+vicProbeLen]...)
}

// TestVICRegisterReads keeps what x64sc gave (TestVICEVICRegisters).
func TestVICRegisterReads(t *testing.T) {
	got := modelVICRegs(t, vicRegsProgram())
	want := make([]byte, vicProbeLen)
	for pass, v := range []byte{0xFF, 0x00} {
		for r := 0; r < 0x40; r++ {
			x := v
			switch {
			case r == 0x13 || r == 0x14 || r == 0x1E || r == 0x1F:
				x = 0 // light pen latches and collisions: not written
			case r == 0x15:
				x = 0
			case r == 0x16:
				x |= 0xC0
			case r == 0x18:
				x |= 0x01
			case r == 0x1A:
				x |= 0xF0
			case r >= 0x20 && r <= 0x2E:
				x |= 0xF0
			case r >= 0x2F:
				x = 0xFF
			}
			want[pass*0x40+r] = x
		}
	}
	want[0x88] = 0xB4 // DEC $D013 of 0: N, and the unused and B bits of PHP, I
	if g, w := vicProbeMask(got), vicProbeMask(want); string(g) != string(w) {
		for i := range g {
			if g[i] != w[i] {
				t.Errorf("byte $%02X: model %02X, want %02X", i, g[i], w[i])
			}
		}
	}
}

func TestVICEVICRegisters(t *testing.T) {
	exe := viceExe(t)
	prg := vicRegsProgram()
	got := viceRunProgram(t, exe, false, prg, 0x0810, vicProbeDone, vicProbeTable, vicProbeLen)
	model := modelVICRegs(t, prg)
	t.Logf("VICE  % x", got)
	t.Logf("model % x", model)
	g, m := vicProbeMask(got), vicProbeMask(model)
	for i := range g {
		if g[i] != m[i] {
			t.Errorf("byte $%02X: VICE %02X, model %02X", i, g[i], m[i])
		}
	}
}

// viceRunProgram boots VICE, puts a PRG in its RAM, runs it from pc and
// returns n bytes at table once the byte at done is $55.
func viceRunProgram(t *testing.T, exe string, ntsc bool, prg []byte, pc, done, table uint16, n int) []byte {
	t.Helper()
	b := launchBox(t, exe, ntsc)
	b.reset()
	cp := b.exec(0xE5CD)
	if err := b.c.Resume(b.ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.waitAt(0xE5CD, 60*time.Second); !ok {
		t.Fatal("VICE did not boot")
	}
	b.c.CheckpointDelete(b.ctx, cp)
	load := uint16(prg[0]) | uint16(prg[1])<<8
	if err := b.c.MemorySet(b.ctx, binmon.MemMain, 1, load, prg[2:], false); err != nil {
		t.Fatal(err)
	}
	if _, err := b.c.RegistersSet(b.ctx, binmon.MemMain, []binmon.RegisterValue{{ID: 3, Value: pc}}); err != nil {
		t.Fatal(err)
	}
	if err := b.c.Resume(b.ctx); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		d, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 1, Start: done, End: done})
		if err == nil && len(d) == 1 && d[0] == 0x55 {
			out, err := b.c.MemoryGet(b.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: 1, Start: table, End: table + uint16(n) - 1})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		// After a stop of a checkpoint, a command leaves the CPU stopped.
		if err := b.c.Resume(b.ctx); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("the program did not finish in VICE: registers %v\n%s", b.regs(), b.history(20))
	return nil
}

