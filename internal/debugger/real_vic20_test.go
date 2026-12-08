package debugger

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/vice"
)

// TestRealVIC20Timing checks the VIC-20 profile's timing against xvic: the
// cycle within a raster line never reaches the line length and comes close
// to it, and the last line of the frame exists. It also reads RAM and I/O
// through the bank names of the C64, which xvic does not have. Opt in with
// PAGEZERO_VICE_TESTS=1 (xvic on PATH).
func TestRealVIC20Timing(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.ExeName(machine.VIC20.ViceBinary))
	if err != nil {
		t.Skip("xvic is not on PATH")
	}
	exe, _ = filepath.Abs(exe)
	for _, ntsc := range []bool{false, true} {
		tm := machine.VIC20.Timing(ntsc)
		t.Run(tm.Name, func(t *testing.T) {
			cfg := vice.Config{Exe: exe, Model: machine.VIC20.ViceModelFor(ntsc), Memory: machine.VIC20.ViceMemory,
				SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
			vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
			if err != nil {
				t.Fatal(err)
			}
			defer vs.Stop()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			dbg, err := Attach(ctx, vs.Client(), Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer dbg.Close()
			time.Sleep(time.Second) // let the KERNAL start
			if err := dbg.Pause(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := dbg.WaitStopped(ctx); err != nil {
				t.Fatal(err)
			}
			// Step a few lines' worth of instructions: the cycle within the
			// line stays below its length and gets near it.
			maxCyc := 0
			for i := 0; i < 120; i++ {
				if err := dbg.StepInto(ctx); err != nil {
					t.Fatal(err)
				}
				st, err := dbg.WaitStopped(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if !st.Registers.HasRaster {
					t.Fatal("xvic reports no raster line")
				}
				maxCyc = max(maxCyc, int(st.Registers.Cycle))
			}
			t.Logf("highest cycle in a line: %d", maxCyc)
			if maxCyc >= tm.CyclesPerLine || maxCyc < tm.CyclesPerLine-6 {
				t.Errorf("highest cycle in a line %d, profile says %d per line", maxCyc, tm.CyclesPerLine)
			}
			if err := dbg.RunToRaster(ctx, tm.Lines-1); err != nil {
				t.Fatal(err)
			}
			st, err := dbg.WaitStopped(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if int(st.Registers.Raster) != tm.Lines-1 {
				t.Errorf("stopped on line %d, want %d", st.Registers.Raster, tm.Lines-1)
			}
			// RAM and I/O through the C64's bank names: xvic answers from
			// the CPU's view.
			ram, err := dbg.ReadMemory(ctx, BankRAM, 0x2B, 2)
			if err != nil || int(ram.Data[0])|int(ram.Data[1])<<8 != int(machine.VIC20.BasicStart) {
				t.Errorf("TXTTAB through %q: %v %v", BankRAM, ram.Data, err)
			}
			io, err := dbg.ReadMemory(ctx, BankIO, 0x900F, 1)
			if err != nil || io.Data[0] != 0x1B {
				t.Errorf("$900F through %q: %v %v", BankIO, io.Data, err)
			}
		})
	}
}
