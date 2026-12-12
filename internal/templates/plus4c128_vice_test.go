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

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/debugger"
	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// viceFor finds the emulator of a machine for the opt-in tests against a
// real VICE.
func viceFor(t *testing.T, m machine.Profile) string {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	name := vice.ExeName(m.ViceBinary)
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

// launchMachine starts the machine's emulator as the IDE does: its model,
// its fixed options, the program (or none, for the debugger).
func launchMachine(t *testing.T, m machine.Profile, prog vice.Program, inject bool) *vice.Session {
	t.Helper()
	cfg := vice.Config{
		Exe: viceFor(t, m), Model: m.ViceModelFor(false), ExtraArgs: m.ViceArgs, InjectPRG: inject,
		SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(),
	}
	s, err := vice.Launch(context.Background(), cfg, prog)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "rom") {
			t.Skipf("%s has no ROMs: %v", m.ViceBinary, err)
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s
}

// TestRealPlus4AndC128AsmTemplates builds the machine code templates, runs
// them under the debugger in xplus4 and x128, stops at a breakpoint and
// reads back through the binary monitor what the program wrote: the
// greeting on the screen, a colour register and the BASIC start. Opt in
// with PAGEZERO_VICE_TESTS=1 (the emulators on PATH, sound is the dummy
// device, the ROMs come from the VICE install).
func TestRealPlus4AndC128AsmTemplates(t *testing.T) {
	for _, c := range []struct {
		id, text    string
		reg         uint16
		regVal      byte
		regMask     byte
		attr        uint16
		attrVal     byte
		txttab      uint16
		ioPanelName string
	}{
		{"plus4-asm", "HELLO, PLUS/4!", 0xFF19, 0x6E, 0x7F, 0x0800, 0x77, 0x2B, "EXTCOL"},
		{"c128-asm", "HELLO, C128!", 0xD020, 0x00, 0x0F, 0xD800, 0x07, 0x2D, "EXTCOL"},
	} {
		t.Run(c.id, func(t *testing.T) {
			res, p := buildTemplate(t, c.id)
			m, _ := p.MachineProfile()
			done, ok := res.Debug.Lookup("done")
			if !ok {
				t.Fatal("no label done")
			}
			s := launchMachine(t, m, vice.Program{}, true)
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
					t.Fatalf("read %s $%04X: %v", bank, addr, err)
				}
				return mv.Data
			}
			want := screenCodes(c.text)
			if got := read(debugger.BankRAM, uint16(m.Memory.ScreenDefault), len(want)); !bytes.Equal(got, want) {
				t.Errorf("screen at $%04X: % X, want % X", m.Memory.ScreenDefault, got, want)
			}
			if got := read(debugger.BankIO, c.reg, 1); got[0]&c.regMask != c.regVal {
				t.Errorf("$%04X = %02X, want %02X", c.reg, got[0], c.regVal)
			}
			if got := read(debugger.BankCPU, c.attr, 1); got[0]&c.regMask != c.attrVal {
				t.Errorf("colour at $%04X = %02X, want %02X", c.attr, got[0], c.attrVal)
			}
			if got := read(debugger.BankCPU, c.txttab, 2); int(got[0])|int(got[1])<<8 != int(m.BasicStart) {
				t.Errorf("TXTTAB = % X, want $%04X", got, m.BasicStart)
			}
			// The I/O panel's chips decode the register.
			if _, r := m.IOAt(c.reg); r == nil || r.Name != c.ioPanelName {
				t.Errorf("no register %s at $%04X", c.ioPanelName, c.reg)
			}
		})
	}
}

// TestRealPlus4AndC128BASIC builds a tiny BASIC program of each machine's
// own dialect, autostarts it as a plain run does and reads through the
// binary monitor the byte it pokes. Opt in with PAGEZERO_VICE_TESTS=1.
func TestRealPlus4AndC128BASIC(t *testing.T) {
	for _, c := range []struct{ machine, src string }{
		{"plus4", "10 a=6*7:poke 8192,a:scnclr\n20 do:loop\n"},
		{"c128", "10 a=6*7:bank 0:poke 8192,a:scnclr\n20 do:loop\n"},
	} {
		t.Run(c.machine, func(t *testing.T) {
			m, _ := machine.Target(c.machine)
			viceFor(t, m)
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte("machine = \""+c.machine+"\"\n[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "a.bas"), []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := project.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			res, err := build.Build(context.Background(), p, "main", build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
			if err != nil || !res.OK || res.LoadAddress != m.BasicStart {
				t.Fatalf("build: %v %+v", err, res)
			}
			s := launchMachine(t, m, vice.Program{Path: res.Output}, false)
			cl := s.Client()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			banks, err := cl.BanksAvailable(ctx)
			cancel()
			if err != nil {
				t.Fatal(err)
			}
			ram := uint16(0)
			for _, b := range banks {
				if b.Name == "ram" {
					ram = b.ID
				}
			}
			deadline := time.Now().Add(60 * time.Second)
			for {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				got, err := cl.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: ram, Start: 0x2000, End: 0x2000})
				cancel()
				if err == nil && got[0] == 42 {
					return
				}
				if err := cl.Resume(context.Background()); err != nil {
					t.Fatal(err)
				}
				if time.Now().After(deadline) {
					t.Fatalf("$2000 = % X (%v), want 2A", got, err)
				}
				time.Sleep(200 * time.Millisecond)
			}
		})
	}
}
