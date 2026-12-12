package xmega65

import (
	"context"
	"errors"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// fakeLines maps line n of "t.s" to one address each.
type fakeLines map[int][]uint16

func (l fakeLines) AddrsOf(file string, line int) []uint16 {
	if file != "t.s" {
		return nil
	}
	return l[line]
}

func (l fakeLines) LineAt(addr uint16) (string, int, bool) {
	for n, as := range l {
		if len(as) > 1 {
			continue // a macro's line: not where code is shown
		}
		for _, a := range as {
			if a == addr {
				return "t.s", n, true
			}
		}
	}
	return "", 0, false
}

var testLines = fakeLines{1: {0x080D}, 2: {0x080E}, 3: {0x0811}, 4: {0x0814}, 5: {0x0815}, 9: {0x080D, 0x0814}}

func ctxT(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// waitStop waits for the next stop event.
func waitStop(t *testing.T, s *Session) *debugger.Stop {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				t.Fatal("events closed")
			}
			if ev.Kind == debugger.EventStopped {
				return ev.Stop
			}
		case <-timeout:
			t.Fatal("no stop")
		}
	}
}

func newTestSession(t *testing.T, opt Options) (*fakeXemu, *Session) {
	t.Helper()
	f, m := newFakeXemu(t)
	if opt.Lines == nil {
		opt.Lines = testLines
	}
	if opt.PRG == nil {
		opt.PRG = testPRG
	}
	s, err := Attach(ctxT(t), m, opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close()
		for range s.Events() {
		}
	})
	return f, s
}

// A breakpoint on a line stops before its instruction runs: the BRA trick
// puts PC back on it and the registers are those before it.
func TestBreakpointStopsBeforeTheInstruction(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.loadPRG(testPRG, 0x080D)
	ctx := ctxT(t)
	p, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 4}) // INY at $0814
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	if st.Reason != debugger.ReasonBreakpoint || st.PC != 0x0814 || !st.HasLine || st.Line != 4 || len(st.Points) != 1 || st.Points[0] != p.ID {
		t.Fatalf("stop %+v", st)
	}
	regs, _, err := s.Registers()
	if err != nil || regs.Y != 0 || regs.X != 1 || !regs.Has45GS02 || regs.SPH != 0x01 {
		t.Fatalf("regs %+v %v (INY must not have run)", regs, err)
	}
	if b := f.byteAt(0x0814); b != 0xC8 {
		t.Fatalf("the BRA is still in memory: %02x", b)
	}
	// Continue: the instruction runs once, the next round stops again.
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, s)
	regs, ch, _ := s.Registers()
	if st.PC != 0x0814 || regs.Y != 1 || regs.X != 2 || !ch.Y || !ch.X {
		t.Fatalf("second stop %+v regs %+v", st, regs)
	}
}

// Memory of a running program shows the program's byte where the BRA is;
// writing there changes the byte under it.
func TestMemoryWhileArmed(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.loadPRG(testPRG, 0x0811) // JMP $080D first
	ctx := ctxT(t)
	f.mu.Lock()
	f.mem[0x2000] = 0x4C // a loop elsewhere: JMP $2000
	f.mem[0x2001], f.mem[0x2002] = 0x00, 0x20
	f.pc = 0x2000
	f.mu.Unlock()
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x080D}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	if f.byteAt(0x080D) != 0x80 {
		t.Fatalf("no BRA: %02x", f.byteAt(0x080D))
	}
	mv, err := s.ReadMemory(ctx, debugger.BankCPU, 0x0800, 0x20)
	if err != nil || mv.Data[0x0D] != 0xE8 {
		t.Fatalf("%x %v", mv.Data, err)
	}
	if err := s.WriteMemory(ctx, debugger.BankCPU, 0x080D, []byte{0x1B}); err != nil {
		t.Fatal(err)
	}
	if f.byteAt(0x080D) != 0x80 {
		t.Fatal("write removed the BRA")
	}
	// Pause: the BRA goes and the written byte is there.
	if err := s.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	if st.Reason != debugger.ReasonPause || f.byteAt(0x080D) != 0x1B {
		t.Fatalf("%+v %02x", st, f.byteAt(0x080D))
	}
	mv, err = s.ReadMemory(ctx, debugger.BankRAM, 0x080D, 1)
	if err != nil || mv.Data[0] != 0x1B {
		t.Fatalf("%x %v", mv.Data, err)
	}
}

func TestStepIntoAndOver(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.loadPRG(testPRG, 0x080D)
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x080D}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	// PC starts on the breakpoint: the first run steps over it and stops
	// there the next time round.
	st := waitStop(t, s)
	if st.PC != 0x080D {
		t.Fatalf("%+v", st)
	}
	if err := s.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	if st = waitStop(t, s); st.PC != 0x080E || st.Reason != debugger.ReasonStep {
		t.Fatalf("step into %+v", st)
	}
	if err := s.StepOver(ctx); err != nil { // JSR $0814
		t.Fatal(err)
	}
	st = waitStop(t, s)
	regs, _, _ := s.Registers()
	if st.PC != 0x0811 || st.Reason != debugger.ReasonStep || regs.Y == 0 {
		t.Fatalf("step over %+v %+v", st, regs)
	}
	if f.byteAt(0x0811) != 0x4C {
		t.Fatal("BRA left at the return address")
	}
	if err := s.RunToLine(ctx, "t.s", 4); err != nil {
		t.Fatal(err)
	}
	if st = waitStop(t, s); st.PC != 0x0814 || st.Reason != debugger.ReasonRunTo {
		t.Fatalf("run to %+v", st)
	}
	if err := s.SetRegister(ctx, "PC", 0x080D); err != nil {
		t.Fatal(err)
	}
	if st := s.LastStop(); st.PC != 0x080D || st.Line != 1 {
		t.Fatalf("after set PC %+v", st)
	}
	if err := s.SetRegister(ctx, "A", 1); !errors.Is(err, debugger.ErrUnsupported) {
		t.Fatalf("set A: %v", err)
	}
}

// Xemu has one breakpoint: a second enabled one is refused, a disabled one
// is kept and can be enabled once the first is off.
func TestOneBreakpoint(t *testing.T) {
	_, s := newTestSession(t, Options{Hold: true})
	ctx := ctxT(t)
	a, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 2}); !errors.Is(err, ErrOneBreakpoint) {
		t.Fatalf("second: %v", err)
	}
	b, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 2, Disabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPointEnabled(ctx, b.ID, true); !errors.Is(err, ErrOneBreakpoint) {
		t.Fatalf("enable: %v", err)
	}
	if err := s.SetPointEnabled(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPointEnabled(ctx, b.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "t.s", Line: 9, Disabled: true}); !errors.Is(err, ErrManyAddrs) {
		t.Fatalf("two addresses: %v", err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 1, Condition: "A == 1", Disabled: true}); !errors.Is(err, ErrNoConditions) {
		t.Fatalf("condition: %v", err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 1, Log: "x", Disabled: true}); !errors.Is(err, ErrNoLogpoints) {
		t.Fatalf("log: %v", err)
	}
	if _, err := s.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 1}); !errors.Is(err, debugger.ErrUnsupported) {
		t.Fatalf("watch: %v", err)
	}
	if err := s.RemovePoint(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if ps := s.Points(); len(ps) != 1 || ps[0].ID != b.ID || !ps[0].Enabled {
		t.Fatalf("%+v", ps)
	}
}

// An ignore count lets hits go by.
func TestIgnoreCount(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.loadPRG(testPRG, 0x080D)
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x0814, Ignore: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitStop(t, s)
	if regs, _, _ := s.Registers(); regs.Y != 2 {
		t.Fatalf("Y %d: two hits must go by; %+v %q", regs.Y, s.LastStop(), f.commands())
	}
}

// An interrupt taken just before the instruction at the breakpoint leaves
// the BRA; the program stops when it comes back.
func TestInterruptBeforeBreakpoint(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.loadPRG(testPRG, 0x080D)
	f.mu.Lock()
	f.irqNext = false
	f.mu.Unlock()
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x0814}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.irqNext = true // the hit serves an IRQ instead of the BRA
	f.mu.Unlock()
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	regs, _, _ := s.Registers()
	if st.PC != 0x0814 || st.Reason != debugger.ReasonBreakpoint || regs.Y != 0 {
		t.Fatalf("%+v %+v", st, regs)
	}
}

// A breakpoint set before the program is in memory waits at the program's
// start, then gets its BRA.
func TestBreakpointBeforeLoad(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true, StartAddr: 0x080D, HasStart: true})
	f.mu.Lock()
	f.mem[0x3000], f.mem[0x3001], f.mem[0x3002] = 0x4C, 0x00, 0x30 // the "boot": JMP $3000
	f.pc = 0x3000
	f.prg, f.start, f.loadAt = testPRG, 0x080D, 500
	f.mu.Unlock()
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x0814}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	regs, _, _ := s.Registers()
	if st.PC != 0x0814 || regs.Y != 0 || st.Reason != debugger.ReasonBreakpoint {
		t.Fatalf("%+v %+v", st, regs)
	}
	if f.byteAt(0x0814) != 0xC8 {
		t.Fatal("BRA left")
	}
}

// Other code at the program's start before the program is loaded (the
// onboarding utility Hyppo runs at $080D) is not the program: the session
// keeps waiting there and the stop is still exact, with the BRA.
func TestStartHitBeforeLoadWaitsOn(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true, StartAddr: 0x080D, HasStart: true})
	f.mu.Lock()
	f.mem[0x3000], f.mem[0x3001], f.mem[0x3002] = 0x4C, 0x0D, 0x08 // the "boot": JMP $080D
	// The "utility" at $080D: INX; JMP $3000.
	f.mem[0x080D], f.mem[0x080E], f.mem[0x080F], f.mem[0x0810] = 0xE8, 0x4C, 0x00, 0x30
	f.pc = 0x3000
	f.prg, f.start, f.loadAt = testPRG, 0x080D, 500
	f.mu.Unlock()
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x0814}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	regs, _, _ := s.Registers()
	if st.PC != 0x0814 || regs.Y != 0 || st.Reason != debugger.ReasonBreakpoint {
		t.Fatalf("%+v %+v", st, regs)
	}
	if f.byteAt(0x0814) != 0xC8 {
		t.Fatal("BRA left")
	}
}

// The start is guarded one instruction late, so the CPU stands on the
// second instruction then: a breakpoint there stops at once, before it
// runs, not on a later pass.
func TestBreakpointAfterStart(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true, StartAddr: 0x080D, HasStart: true})
	f.mu.Lock()
	f.mem[0x3000], f.mem[0x3001], f.mem[0x3002] = 0x4C, 0x00, 0x30 // JMP $3000
	f.pc = 0x3000
	f.prg, f.start, f.loadAt = testPRG, 0x080D, 500
	f.mu.Unlock()
	ctx := ctxT(t)
	bp, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x080E})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	regs, _, _ := s.Registers()
	if st.PC != 0x080E || regs.X != 1 || regs.Y != 0 || st.Reason != debugger.ReasonBreakpoint ||
		len(st.Points) != 1 || st.Points[0] != bp.ID {
		t.Fatalf("%+v %+v", st, regs)
	}
	// Continue: the next pass stops there again.
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, s)
	regs, _, _ = s.Registers()
	if st.PC != 0x080E || regs.X != 2 || regs.Y != 1 {
		t.Fatalf("second pass %+v %+v", st, regs)
	}
}

// Outside the program there is no BRA: Xemu stops one instruction late and
// the stop says where the CPU really is.
func TestBreakpointOutsideProgramIsLate(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.mu.Lock()
	f.mem[0x4000] = 0xE8 // INX
	f.mem[0x4001], f.mem[0x4002], f.mem[0x4003] = 0x4C, 0x00, 0x40
	f.pc = 0x4000
	f.mu.Unlock()
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x4000}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, s)
	if st.PC != 0x4001 || st.Reason != debugger.ReasonBreakpoint {
		t.Fatalf("%+v", st)
	}
}

// Closing the session takes the BRA out of a running program.
func TestCloseRestoresTheProgram(t *testing.T) {
	f, m := newFakeXemu(t)
	f.loadPRG(testPRG, 0x0811)
	f.mu.Lock()
	f.mem[0x2000], f.mem[0x2001], f.mem[0x2002] = 0x4C, 0x00, 0x20
	f.pc = 0x2000
	f.mu.Unlock()
	ctx := ctxT(t)
	s, err := Attach(ctx, m, Options{Hold: true, PRG: testPRG})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x080D}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	if f.byteAt(0x080D) != 0x80 {
		t.Fatal("no BRA")
	}
	s.Close()
	for range s.Events() {
	}
	select {
	case <-s.Lost():
		t.Fatal("Lost after Close")
	default:
	}
	if f.byteAt(0x080D) != 0xE8 {
		t.Fatalf("BRA left after Close: %02x", f.byteAt(0x080D))
	}
}

// The commands sent are the protocol's: LF-terminated single lines, never
// an empty one (it would single-step).
func TestNoEmptyCommands(t *testing.T) {
	f, s := newTestSession(t, Options{Hold: true})
	f.loadPRG(testPRG, 0x080D)
	ctx := ctxT(t)
	if _, err := s.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x0814}); err != nil {
		t.Fatal(err)
	}
	if err := s.Autostart(ctx, "", debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitStop(t, s)
	for _, c := range f.commands() {
		if c == "" {
			t.Fatalf("empty command in %q", f.commands())
		}
	}
}

// The emulator ending ends the session with EventExited.
func TestExited(t *testing.T) {
	f, s := newTestSession(t, Options{})
	_ = f.conn.Close()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				t.Fatal("closed without EventExited")
			}
			if ev.Kind == debugger.EventExited {
				if s.State() != debugger.Exited {
					t.Fatal("state")
				}
				select {
				case <-s.Lost():
				default:
					t.Fatal("Lost not closed")
				}
				return
			}
		case <-timeout:
			t.Fatal("no exit")
		}
	}
}
