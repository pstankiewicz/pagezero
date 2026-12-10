package xmega65

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// realOpenROMs is the setup of the end-to-end tests: the real xmega65
// (PAGEZERO_MEGA65_TESTS=1, PAGEZERO_XMEGA65 or xmega65 on PATH) with its
// built-in Open-ROMs (-useinitrom, no ROM file), a program written to a
// temporary folder, and a fresh PageZero profile there: the run goes
// through Xemu's own -prg as in the IDE, past the onboarding a fresh
// profile has.
func realOpenROMs(t *testing.T, prg []byte) (exe, dir, prgPath string) {
	t.Helper()
	if os.Getenv("PAGEZERO_MEGA65_TESTS") != "1" {
		t.Skip("set PAGEZERO_MEGA65_TESTS=1")
	}
	exe = os.Getenv("PAGEZERO_XMEGA65")
	if exe == "" {
		exe, _ = exec.LookPath("xmega65")
	}
	if exe == "" {
		t.Skip("no xmega65")
	}
	dir = t.TempDir()
	prgPath = filepath.Join(dir, "t.prg")
	if err := os.WriteFile(prgPath, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	return exe, dir, prgPath
}

// basicSYS is "10 SYS2061" at $0801: the code follows at $080D.
var basicSYS = []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0}

// A Run: the program prints through the KERNAL and returns; Xemu exits at
// the READY that follows (-prgexit) and leaves its screen in a file.
func TestRealOpenROMsRun(t *testing.T) {
	// LDX #0; loop: LDA msg,X; BEQ done; JSR $FFD2; INX; BNE loop; done: RTS; msg: "PZ OK", 0
	code := []byte{0xA2, 0x00, 0xBD, 0x1B, 0x08, 0xF0, 0x06, 0x20, 0xD2, 0xFF, 0xE8, 0xD0, 0xF5, 0x60}
	prg := append(append(append([]byte(nil), basicSYS...), code...), 'P', 'Z', ' ', 'O', 'K', 0)
	if 0x0801+len(prg)-2-6 != 0x081B {
		t.Fatal("message address")
	}
	exe, dir, path := realOpenROMs(t, prg)
	screen := filepath.Join(dir, "screen.txt")
	start := time.Now()
	p, err := Launch(Config{Exe: exe, PRG: path, Mute: true, WorkDir: dir, Profile: filepath.Join(dir, "profile"),
		Extra: []string{"-headless", "-prgexit", "-dumpscreen", screen}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop() })
	select {
	case <-p.Exited():
	case <-time.After(30 * time.Second):
		t.Fatalf("no READY after the program in 30 s\n%s", p.Output())
	}
	t.Logf("boot, run and exit: %v", time.Since(start))
	if err := p.ExitErr(); err != nil {
		t.Fatalf("%v\n%s", err, p.Output())
	}
	b, err := os.ReadFile(screen)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, "PZ OK\nREADY.") || !strings.Contains(p.Output(), "Open-ROMs detected with version 210824") {
		t.Fatalf("screen:\n%s\n%s", s, p.Output())
	}
}

// Debug: breakpoints set before Xemu loads the program, on the
// instruction right after the SYS target (exact, before it runs) and later
// on, a step, and the program's end.
func TestRealOpenROMsDebug(t *testing.T) {
	// $080D LDA #$42; $080F STA $C000; $0812 LDX #$07; $0814 RTS
	code := []byte{0xA9, 0x42, 0x8D, 0x00, 0xC0, 0xA2, 0x07, 0x60}
	prg := append(append([]byte(nil), basicSYS...), code...)
	exe, dir, path := realOpenROMs(t, prg)
	tr, err := NewTransport(runtime.GOOS, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tr.Cleanup)
	p, err := Launch(Config{Exe: exe, PRG: path, Mute: true, WorkDir: dir, Monitor: tr.Arg(),
		Profile: filepath.Join(dir, "profile"), Extra: []string{"-headless"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop() })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	m, err := DialMonitor(ctx, tr, p.Exited())
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Output())
	}
	lines := fakeLines{1: {0x080D}, 2: {0x080F}, 3: {0x0812}, 4: {0x0814}}
	s, err := Attach(ctx, m, Options{Hold: true, PRG: prg, Lines: lines, StartAddr: 0x080D, HasStart: true,
		CallTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		s.Close()
		for range s.Events() {
		}
	}()
	bp, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 2})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStopFor(t, s, 30*time.Second, p)
	t.Logf("first stop after %v", time.Since(start))
	regs, _, _ := s.Registers()
	if st.Reason != debugger.ReasonBreakpoint || st.PC != 0x080F || st.Line != 2 || regs.A != 0x42 ||
		len(st.Points) != 1 || st.Points[0] != bp.ID {
		t.Fatalf("stop %+v %+v", st, regs)
	}
	mv, err := s.ReadMemory(ctx, debugger.BankCPU, 0x080D, len(code))
	if err != nil || string(mv.Data) != string(code) {
		t.Fatalf("program in memory %x %v", mv.Data, err)
	}
	if err := s.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStopFor(t, s, 10*time.Second, p)
	if st.PC != 0x0812 {
		t.Fatalf("step %+v", st)
	}
	mv, err = s.ReadMemory(ctx, debugger.BankCPU, 0xC000, 1)
	if err != nil || mv.Data[0] != 0x42 {
		t.Fatalf("$C000 %x %v", mv.Data, err)
	}
	if err := s.RemovePoint(ctx, bp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 4}); err != nil {
		t.Fatal(err)
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStopFor(t, s, 10*time.Second, p)
	regs, _, _ = s.Registers()
	if st.PC != 0x0814 || st.Reason != debugger.ReasonBreakpoint || regs.X != 7 {
		t.Fatalf("line 4 %+v %+v", st, regs)
	}
	mv, err = s.ReadMemory(ctx, debugger.BankCPU, 0x0814, 1)
	if err != nil || mv.Data[0] != 0x60 {
		t.Fatalf("the BRA is still there: %x %v", mv.Data, err)
	}
}

// waitStopFor is waitStop with a longer limit and Xemu's output on failure.
func waitStopFor(t *testing.T, s *Session, d time.Duration, p *Process) *debugger.Stop {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				t.Fatalf("events closed\n%s", p.Output())
			}
			if ev.Kind == debugger.EventError {
				t.Fatalf("error %v", ev.Err)
			}
			if ev.Kind == debugger.EventStopped && ev.Stop != nil {
				return ev.Stop
			}
		case <-timeout:
			t.Fatalf("no stop in %v\n%s", d, p.Output())
		}
	}
}
