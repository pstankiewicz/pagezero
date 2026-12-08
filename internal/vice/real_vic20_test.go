package vice

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/vice/binmon"
)

// TestRealVIC20Layout starts xvic with every RAM expansion of the VIC-20
// profile and reads what the KERNAL set up: the BASIC start (TXTTAB), the
// top of BASIC memory (MEMSIZ) and the screen page (HIBASE) must be the
// profile's. With "32k" block 5 at $A000 must be RAM. Opt in with
// PAGEZERO_VICE_TESTS=1 (xvic on PATH).
func TestRealVIC20Layout(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(ExeName(machine.VIC20.ViceBinary))
	if err != nil {
		t.Skip("xvic is not on PATH")
	}
	exe, _ = filepath.Abs(exe)
	for _, exp := range machine.Expansions(machine.VIC20ID) {
		t.Run(exp, func(t *testing.T) {
			m, _ := machine.VIC20For(exp)
			cfg := Config{Exe: exe, Model: m.ViceModel, Memory: m.ViceMemory, SoundDevice: "dummy",
				StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
			s, err := Launch(context.Background(), cfg, Program{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			c := s.Client()
			// Every monitor command stops the emulation: read, resume, wait,
			// until the KERNAL has set the pointers or the deadline passes.
			var got []byte
			deadline := time.Now().Add(30 * time.Second)
			for {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				zp, err1 := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x2B, End: 0x38})
				hib, err2 := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0288, End: 0x0288})
				cancel()
				if err1 == nil && err2 == nil {
					got = append(append(got[:0], zp...), hib...)
					start := int(zp[0]) | int(zp[1])<<8
					top := int(zp[12]) | int(zp[13])<<8
					if start == int(m.BasicStart) && top == int(m.BasicEnd) && int(hib[0])<<8 == int(m.Memory.ScreenDefault) {
						break
					}
				}
				if err := c.Resume(context.Background()); err != nil {
					t.Fatal(err)
				}
				if time.Now().After(deadline) {
					t.Fatalf("TXTTAB..MEMSIZ, HIBASE = % X; want BASIC $%04X-$%04X, screen $%04X",
						got, m.BasicStart, m.BasicEnd, m.Memory.ScreenDefault)
				}
				time.Sleep(100 * time.Millisecond)
			}
			// Block 5: RAM with "32k", nothing without.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := c.MemorySet(ctx, binmon.MemMain, 0, 0xA000, []byte{0x5A, 0xA5}, false); err != nil {
				t.Fatal(err)
			}
			b5, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xA000, End: 0xA001})
			if err != nil {
				t.Fatal(err)
			}
			ram := b5[0] == 0x5A && b5[1] == 0xA5
			if want := exp == "32k"; ram != want {
				t.Errorf("block 5 RAM = %v, want %v (% X)", ram, want, b5)
			}
		})
	}
}
