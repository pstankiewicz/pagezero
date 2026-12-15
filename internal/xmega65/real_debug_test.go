package xmega65

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// guardEmulator ends p when the test ends, however it ends, and after a
// watchdog time that is far below go test's own timeout (which kills the
// test binary without running any Cleanup and used to orphan the emulator
// at 100 % CPU). A killed emulator makes a stuck test fail instead of hang.
func guardEmulator(t *testing.T, p *Process) {
	t.Helper()
	t.Cleanup(func() { _ = p.Stop() })
	w := time.AfterFunc(2*time.Minute, func() { _ = p.Stop() })
	t.Cleanup(func() { w.Stop() })
}

// realXemu starts the real xmega65 headless with a debug monitor, in its own
// settings folder (XEMU_PREF_DIR) and with a virtual SD card from an empty
// folder: nothing of the user's Xemu is read or written. It needs
// PAGEZERO_MEGA65_TESTS=1, xmega65 (PAGEZERO_XMEGA65 or on PATH) and a ROM
// in PAGEZERO_MEGA65_ROM (the Open-ROMs image does).
func realXemu(t *testing.T) (*Process, *Monitor, Transport) {
	t.Helper()
	if os.Getenv("PAGEZERO_MEGA65_TESTS") != "1" {
		t.Skip("set PAGEZERO_MEGA65_TESTS=1")
	}
	exe := os.Getenv("PAGEZERO_XMEGA65")
	if exe == "" {
		exe, _ = exec.LookPath("xmega65")
	}
	rom := os.Getenv("PAGEZERO_MEGA65_ROM")
	if exe == "" || rom == "" {
		t.Skip("no xmega65 or no PAGEZERO_MEGA65_ROM")
	}
	dir := t.TempDir()
	prg := filepath.Join(dir, "t.prg")
	if err := os.WriteFile(prg, testPRG, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"pref", "sd"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := NewTransport(runtime.GOOS, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tr.Cleanup)
	if runtime.GOOS != "windows" && !tr.Unix {
		t.Fatal("not a Unix socket")
	}
	p, err := Launch(Config{Exe: exe, PRG: prg, ROM: rom, Mute: true, WorkDir: dir, Monitor: tr.Arg(),
		Extra: []string{"-headless", "-virtsd", "-sdimg", filepath.Join(dir, "sd")},
		Env:   []string{"XEMU_PREF_DIR=" + filepath.Join(dir, "pref") + string(filepath.Separator)}})
	if err != nil {
		t.Fatal(err)
	}
	guardEmulator(t, p)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	m, err := DialMonitor(ctx, tr, p.Exited())
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Output())
	}
	return p, m, tr
}

// The session on the real Xemu: the test puts a small program into memory
// through the monitor and points PC at it. Its profile is a plain fresh one,
// so the boot stops in the MEGA65's onboarding utility, which waits for a
// key: the CPU is in the hypervisor's context then, with interrupts off.
// The -prg path, in PageZero's profile, is real_openroms_test.go.
func TestRealSession(t *testing.T) {
	p, m, tr := realXemu(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// $5000: INX; JSR $5007; JMP $5000; $5007: INY; RTS; $5009: EOM
	// (never run)
	prg := []byte{0x00, 0x50, 0xE8, 0x20, 0x07, 0x50, 0x4C, 0x00, 0x50, 0xC8, 0x60, 0xEA}
	lines := fakeLines{1: {0x5000}, 2: {0x5001}, 3: {0x5004}, 4: {0x5007}, 5: {0x5008}}
	s, err := Attach(ctx, m, Options{Hold: true, PRG: prg, Lines: lines})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		s.Close()
		for range s.Events() {
		}
	}()
	if err := s.WriteMemory(ctx, debugger.BankCPU, 0x5000, prg[2:]); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Command(ctx, "g5000"); err != nil {
		t.Fatal(err)
	}
	mv, err := s.ReadMemory(ctx, debugger.BankCPU, 0x5000, len(prg)-2)
	if err != nil || string(mv.Data) != string(prg[2:]) {
		t.Fatalf("read back %x %v", mv.Data, err)
	}
	bp, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 1}); err == nil {
		t.Fatal("a second breakpoint was accepted")
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	regs, _, _ := s.Registers()
	if st.Reason != debugger.ReasonBreakpoint || st.PC != 0x5007 || st.Line != 4 || len(st.Points) != 1 || st.Points[0] != bp.ID {
		t.Fatalf("stop %+v", st)
	}
	y0 := regs.Y
	if !regs.Has45GS02 {
		t.Fatal("no 45GS02 registers")
	}
	mv, err = s.ReadMemory(ctx, debugger.BankCPU, 0x5007, 1)
	if err != nil || mv.Data[0] != 0xC8 {
		t.Fatalf("the BRA is still there: %x %v", mv.Data, err)
	}
	// Step into: INY runs.
	if err := s.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, s)
	regs, ch, _ := s.Registers()
	if st.PC != 0x5008 || regs.Y != y0+1 || !ch.Y {
		t.Fatalf("step into %+v %+v", st, regs)
	}
	// RTS, JMP, then step over the JSR.
	for _, want := range []uint16{0x5004, 0x5000, 0x5001} {
		if err := s.StepInto(ctx); err != nil {
			t.Fatal(err)
		}
		if st = waitStop(t, s); st.PC != want {
			t.Fatalf("step to %04x: %+v", want, st)
		}
	}
	if err := s.SetPointEnabled(ctx, bp.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.StepOver(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, s)
	regs, _, _ = s.Registers()
	if st.PC != 0x5004 || st.Reason != debugger.ReasonStep || regs.Y != y0+2 {
		t.Fatalf("step over %+v %+v", st, regs)
	}
	if err := s.RunTo(ctx, 0x5001); err != nil {
		t.Fatal(err)
	}
	if st = waitStop(t, s); st.PC != 0x5001 || st.Reason != debugger.ReasonRunTo {
		t.Fatalf("run to %+v", st)
	}
	// Run freely and pause.
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if err := s.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, s)
	if st.Reason != debugger.ReasonPause || st.PC < 0x5000 || st.PC > 0x5008 {
		t.Fatalf("pause %+v", st)
	}
	// The 28-bit space: the CPU's $5000 is chip RAM $05000 here.
	lin, err := s.ReadLinear(ctx, 0x0005000, 4)
	if err != nil || lin[0] != 0xE8 {
		t.Fatalf("linear %x %v", lin, err)
	}
	// The BRA comes out when the session closes on a running program. The
	// breakpoint is on code that never runs: a connection dropped while
	// Xemu still has output for it (a hit) leaves Xemu's monitor unusable
	// until it is restarted, so the check reconnects only after a quiet
	// close.
	if err := s.RemovePoint(ctx, bp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x5009}); err != nil {
		t.Fatal(err)
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	armed, err := s.mon.Command(ctx, "m07775009")
	if _, data, perr := ParseMemLine(armed[0]); err != nil || perr != nil || data[0] != 0x80 {
		t.Fatalf("no BRA while running: %q %v", armed, err)
	}
	s.Close()
	for range s.Events() {
	}
	m2, err := DialMonitor(ctx, tr, p.Exited())
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	lines2, err := m2.Command(ctx, "m07775009")
	if err != nil || len(lines2) == 0 {
		t.Fatalf("%q %v", lines2, err)
	}
	if _, data, err := ParseMemLine(lines2[0]); err != nil || data[0] != 0xEA {
		t.Fatalf("after Close: %q %v", lines2, err)
	}
}
