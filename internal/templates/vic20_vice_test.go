package templates_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/machine"
	"pagezero/internal/vice"
)

// xvicExe finds xvic for the opt-in tests against a real VICE.
func xvicExe(t *testing.T) string {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	name := vice.ExeName(machine.VIC20.ViceBinary)
	exe, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s is not on PATH", name)
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// launchXvic starts xvic as the IDE does for a debug session of a VIC-20
// project: its model and RAM expansion, no program yet. A VICE that cannot
// find its VIC-20 ROMs skips the test.
func launchXvic(t *testing.T, exe string, m machine.Profile) *vice.Session {
	t.Helper()
	cfg := vice.Config{
		Exe: exe, Model: m.ViceModelFor(false), Memory: m.ViceMemory, InjectPRG: true,
		SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(),
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "rom") {
			t.Skipf("xvic has no ROMs: %v", err)
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s
}

// screenCodes turns upper case letters and punctuation into VIC-20 screen
// codes (the same as the C64's for these characters).
func screenCodes(s string) []byte {
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c -= 0x40
		}
		out[i] = c
	}
	return out
}

// TestRealVIC20Template builds the VIC-20 template for three expansions,
// runs it in xvic under the debugger, stops at a breakpoint and reads back
// what the program wrote: the greeting on the screen where the expansion
// puts it, the colours and the BASIC start. Opt in with PAGEZERO_VICE_TESTS=1
// (xvic on PATH, sound is the dummy device, ROMs come from the VICE install;
// -raminitrandomchance 0 is passed and xvic takes it).
func TestRealVIC20Template(t *testing.T) {
	exe := xvicExe(t)
	for _, exp := range []string{"none", "3k", "8k"} {
		t.Run(exp, func(t *testing.T) {
			res, p := buildVIC20(t, exp)
			m, ok := p.MachineProfile()
			if !ok {
				t.Fatal("no profile")
			}
			done, ok := res.Debug.Lookup("done")
			if !ok {
				t.Fatal("no label done")
			}
			s := launchXvic(t, exe, m)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			dbg, err := debugger.Attach(ctx, s.Client(), debugger.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer dbg.Close()
			if _, err := dbg.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: uint16(done.Addr)}); err != nil {
				t.Fatal(err)
			}
			if err := dbg.Autostart(ctx, res.Output, debugger.AutostartOptions{StartAddr: m.BasicStart + 12, HasStartAddr: true}); err != nil {
				t.Fatal(err)
			}
			st, err := dbg.WaitStopped(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if st.PC != uint16(done.Addr) || st.Reason != debugger.ReasonBreakpoint {
				t.Fatalf("stopped at $%04X for %v, want $%04X", st.PC, st.Reason, done.Addr)
			}
			read := func(bank string, addr uint16, n int) []byte {
				t.Helper()
				mv, err := dbg.ReadMemory(ctx, bank, addr, n)
				if err != nil {
					t.Fatalf("read $%04X: %v", addr, err)
				}
				return mv.Data
			}
			// RAM and I/O come through the CPU bank: xvic has no others.
			want := screenCodes("HELLO, VIC-20!")
			if got := read(debugger.BankRAM, uint16(m.Memory.ScreenDefault), len(want)); !bytes.Equal(got, want) {
				t.Errorf("screen at $%04X: % X, want % X", m.Memory.ScreenDefault, got, want)
			}
			if got := read(debugger.BankIO, 0x900F, 1); got[0] != 0x6E {
				t.Errorf("$900F = %02X", got[0])
			}
			color := uint16(0x9400)
			if m.Memory.ScreenDefault == 0x1E00 {
				color = 0x9600
			}
			if got := read(debugger.BankCPU, color, 1); got[0]&15 != 7 {
				t.Errorf("colour RAM $%04X = %02X", color, got[0])
			}
			if got := read(debugger.BankCPU, 0x2B, 2); int(got[0])|int(got[1])<<8 != int(m.BasicStart) {
				t.Errorf("TXTTAB = % X, want $%04X", got, m.BasicStart)
			}
			// The I/O panel's registers decode from the same read.
			if _, r := m.IOAt(0x900F); r == nil || r.Decode(0x6E)[2].Text != "6 blue" {
				t.Error("VICCRF does not decode")
			}
		})
	}
}
