package vice

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/memdoc"
	"pagezero/internal/vice/binmon"
)

// TestRealPlus4AndC128Cells starts xplus4 and x128 as the IDE does (their
// model, x128 with +go64) and checks cells the memory documentation names
// against the running machine: the BASIC start and top, the jiffy clock
// counting up, the IRQ vector pointing into the KERNAL ROM, and on the C128
// the 40-column MODE and the MMU in C128 mode with the power-on
// configuration. Opt in with PAGEZERO_VICE_TESTS=1 (the emulators on PATH).
func TestRealPlus4AndC128Cells(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	for _, m := range []machine.Profile{machine.Plus4, machine.C128} {
		t.Run(m.ID, func(t *testing.T) {
			exe, err := exec.LookPath(ExeName(m.ViceBinary))
			if err != nil {
				t.Skipf("%s is not on PATH", m.ViceBinary)
			}
			exe, _ = filepath.Abs(exe)
			set, ok := memdoc.For(m.ID)
			if !ok {
				t.Fatal("no documentation")
			}
			addr := func(name string) uint16 {
				h := set.ByName(name)
				if len(h) == 0 {
					t.Fatalf("%s is not documented", name)
				}
				return h[0].Addr()
			}
			cfg := Config{Exe: exe, Model: m.ViceModel, ExtraArgs: m.ViceArgs, SoundDevice: "dummy",
				StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
			s, err := Launch(context.Background(), cfg, Program{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			c := s.Client()
			read := func(a uint16, n int) []byte {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				b, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: a, End: a + uint16(n-1)})
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			word := func(b []byte) int { return int(b[0]) | int(b[1])<<8 }
			// Wait for the KERNAL and BASIC to set up.
			txttab := addr("TXTTAB")
			deadline := time.Now().Add(40 * time.Second)
			for word(read(txttab, 2)) != int(m.BasicStart) {
				if time.Now().After(deadline) {
					t.Fatalf("TXTTAB never became $%04X", m.BasicStart)
				}
				_ = c.Resume(context.Background())
				time.Sleep(200 * time.Millisecond)
			}
			_ = c.Resume(context.Background())
			time.Sleep(2 * time.Second) // until READY.
			top := "MEMSIZ"
			if m.ID == machine.C128ID {
				top = "MAX_MEM_1"
			}
			if got := word(read(addr(top), 2)); got != int(m.BasicEnd) {
				t.Errorf("%s = $%04X, want $%04X", top, got, m.BasicEnd)
			}
			// The jiffy clock, high byte first: the low byte is the last.
			tm := addr("TIME")
			t0 := read(tm, 3)
			_ = c.Resume(context.Background())
			time.Sleep(500 * time.Millisecond)
			t1 := read(tm, 3)
			v0 := int(t0[0])<<16 | int(t0[1])<<8 | int(t0[2])
			v1 := int(t1[0])<<16 | int(t1[1])<<8 | int(t1[2])
			if v1 <= v0 || v1-v0 > 200 {
				t.Errorf("TIME % X then % X", t0, t1)
			}
			if irq := word(read(addr("CINV"), 2)); irq < 0xC000 {
				t.Errorf("CINV = $%04X, not in the KERNAL", irq)
			}
			if m.ID == machine.C128ID {
				if mode := read(addr("MODE"), 1)[0]; mode != 0 {
					t.Errorf("MODE = $%02X, want the 40-column screen", mode)
				}
				mmu := read(0xD500, 12)
				if _, r := m.IOAt(0xD505); r.Decode(mmu[5])[5].Text != "C128" || mmu[0] != 0 {
					t.Errorf("MMU % X: not C128 mode with $FF00 = $00", mmu)
				}
				if mmu[11]>>4 != 2 {
					t.Errorf("VR = $%02X", mmu[11])
				}
			} else {
				ted := read(0xFF00, 0x20)
				if _, r := m.IOAt(0xFF13); r.Decode(ted[0x13])[0].Text != "ROM" {
					t.Errorf("$FF13 = $%02X: the ROMs are not in", ted[0x13])
				}
				if vm := int(ted[0x14]&0xF8) << 8; vm != 0x0800 {
					t.Errorf("video matrix at $%04X", vm)
				}
			}
		})
	}
}
