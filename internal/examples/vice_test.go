package examples_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/debugger"
	"pagezero/internal/machine"
	"pagezero/internal/vice"
)

// Opt-in smoke test against a real VICE (PAGEZERO_VICE_TESTS=1, x64sc on
// PATH, sound is the dummy device): a few examples run under the debugger,
// stop at a label of the running code, and the test reads back what the
// program did.
func TestExamplesRunInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	m := machine.Default()
	exe, err := exec.LookPath(vice.ExeName(m.ViceBinary))
	if err != nil {
		t.Skipf("%s is not on PATH", m.ViceBinary)
	}
	exe, _ = filepath.Abs(exe)

	cases := []struct {
		id, run, label string // the target to run, the label to stop at
		check          func(t *testing.T, read func(bank string, addr uint16, n int) []byte)
	}{
		{"raster-bar", "main", "irq", func(t *testing.T, read func(string, uint16, int) []byte) {
			if v := read(debugger.BankIO, 0xD01A, 1)[0]; v&1 != 1 {
				t.Errorf("$d01a = %02X: no raster interrupt", v)
			}
		}},
		{"stable-raster", "main", "same", func(t *testing.T, read func(string, uint16, int) []byte) {
			if v := read(debugger.BankIO, 0xD011, 1)[0]; v&0x10 != 0 {
				t.Errorf("$d011 = %02X: the screen is on", v)
			}
		}},
		{"music-player", "main", "next_step", func(t *testing.T, read func(string, uint16, int) []byte) {
			if v := read(debugger.BankIO, 0xD400+24, 1)[0]; v&0x0f != 0x0f {
				t.Errorf("SID volume %02X: init did not run", v)
			}
		}},
		{"disk-load", "disk", "done", func(t *testing.T, read func(string, uint16, int) []byte) {
			// The loaded file is printed: screen codes of "THIS TEXT".
			want := []byte{20, 8, 9, 19, 32, 20, 5, 24, 20}
			if got := read(debugger.BankRAM, 0x0400, len(want)); !bytes.Equal(got, want) {
				t.Errorf("screen % X, want % X", got, want)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			p := extract(t, c.id)
			opts := build.Options{Settings: defaultSettings(), Compilers: builtin.Compilers(), Trusted: true}
			res, err := build.Build(context.Background(), p, c.run, opts)
			if err != nil || !res.OK {
				t.Fatalf("build: %v %+v", err, res)
			}
			dbgInfo, prg, disk := res.Debug, res.Output, ""
			if dbgInfo == nil { // a disk: the labels are those of its program
				pr, err := build.Build(context.Background(), p, "loader", opts)
				if err != nil || !pr.OK {
					t.Fatalf("build loader: %v", err)
				}
				dbgInfo, prg, disk = pr.Debug, pr.Output, res.Output
			}
			l, ok := dbgInfo.Lookup(c.label)
			if !ok {
				t.Fatalf("no label %s", c.label)
			}
			cfg := vice.Config{
				Exe: exe, Model: m.ViceModelFor(false), InjectPRG: true, Disk8: disk,
				SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(),
			}
			s, err := vice.Launch(context.Background(), cfg, vice.Program{})
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "rom") {
					t.Skipf("no ROMs: %v", err)
				}
				t.Fatal(err)
			}
			defer s.Stop()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			dbg, err := debugger.Attach(ctx, s.Client(), debugger.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer dbg.Close()
			if _, err := dbg.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: uint16(l.Addr)}); err != nil {
				t.Fatal(err)
			}
			if err := dbg.Autostart(ctx, prg, debugger.AutostartOptions{}); err != nil {
				t.Fatal(err)
			}
			st, err := dbg.WaitStopped(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if st.PC != uint16(l.Addr) {
				t.Fatalf("stopped at $%04X, want $%04X", st.PC, l.Addr)
			}
			c.check(t, func(bank string, addr uint16, n int) []byte {
				mv, err := dbg.ReadMemory(ctx, bank, addr, n)
				if err != nil {
					t.Fatalf("read %s $%04X: %v", bank, addr, err)
				}
				return mv.Data
			})
		})
	}
}
