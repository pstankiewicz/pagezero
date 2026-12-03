package debugger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
)

// events collects what a session reports.
type events struct {
	ch chan Event
}

func collect(d *Session) *events {
	e := &events{ch: make(chan Event, 4096)}
	go func() {
		for ev := range d.Events() {
			select {
			case e.ch <- ev:
			default:
			}
		}
	}()
	return e
}

// next returns the next event of a kind within the timeout.
func (e *events) next(t *testing.T, kind EventKind, timeout time.Duration) Event {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-e.ch:
			if ev.Kind == kind {
				return ev
			}
		case <-deadline:
			t.Fatalf("no event of kind %d within %v", kind, timeout)
		}
	}
}

func TestRealConditionIgnoreAndLogpoint(t *testing.T) {
	e := startReal(t, Options{})
	evs := collect(e.dbg)
	ctx := e.ctx()

	// X is the number of earlier calls when the subroutine starts.
	cond, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub, Condition: "X == $05"})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	st := e.stop(addrSub, ReasonBreakpoint)
	if st.Registers.X != 5 {
		t.Fatalf("X=%d", st.Registers.X)
	}
	if _, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub, Condition: "X == 1; quit"}); err == nil {
		t.Fatal("a condition with a semicolon was accepted")
	}
	if _, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub, Condition: "(X & 1) == 0"}); err == nil {
		t.Fatal("a condition VICE does not know was accepted")
	}
	e.must(e.dbg.RemovePoint(ctx, cond.ID))

	// Ignore three hits: the fourth stops.
	ign, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub, Ignore: 3})
	e.must(err)
	x0 := st.Registers.X
	e.must(e.dbg.Continue(ctx))
	st = e.stop(addrSub, ReasonBreakpoint)
	if want := x0 + 4; st.Registers.X != want { // the run goes on from the call after the one that stopped
		t.Fatalf("X=%d, want %d", st.Registers.X, want)
	}
	if got := e.dbg.Points()[0].Hits; got != 4 {
		t.Fatalf("hits %d", got)
	}
	e.must(e.dbg.RemovePoint(ctx, ign.ID))

	// A logpoint prints and goes on.
	lp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub, Log: "x={X:d} pc={PC} d020={$d020}"})
	e.must(err)
	e.must(e.dbg.Continue(ctx))
	for i := 0; i < 3; i++ {
		ev := evs.next(t, EventLog, 10*time.Second)
		if ev.PointID != lp.ID || len(ev.Message) < 10 || ev.Message[:2] != "x=" {
			t.Fatalf("log %+v", ev)
		}
	}
	if s := e.dbg.State(); s != Running {
		t.Fatalf("a logpoint stopped the program: %v", s)
	}
	// Adding a breakpoint while the program runs pauses it for the command only.
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrJump})
	e.must(err)
	e.stop(addrJump, ReasonBreakpoint)
	_ = bp
}

func TestRealMemoryRegistersAndScreen(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrAfter})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	st := e.stop(addrAfter, ReasonBreakpoint)

	v, err := e.dbg.ReadMemory(ctx, "", addrStart, 14)
	e.must(err)
	if string(v.Data) != string(loopPRG[14:28]) {
		t.Fatalf("code % x", v.Data)
	}
	for _, c := range v.Changed {
		if c {
			t.Fatal("first read cannot have changes")
		}
	}
	// $D020 changes as the program runs; the view says so.
	b0, err := e.dbg.ReadMemory(ctx, "", 0xD020, 1)
	e.must(err)
	e.must(e.dbg.WriteMemory(ctx, "", 0xD020, []byte{b0.Data[0] ^ 0x05}))
	if b, _ := e.dbg.ReadMemory(ctx, "", 0xD020, 1); b.Data[0] != b0.Data[0]^0x05 {
		t.Fatalf("write not visible: %x", b.Data)
	}
	e.must(e.dbg.Continue(ctx))
	st = e.stop(addrAfter, ReasonBreakpoint)
	b1, err := e.dbg.ReadMemory(ctx, "", 0xD020, 1)
	e.must(err)
	if !b1.Changed[0] {
		t.Fatalf("D020 %x -> %x not reported as changed", b0.Data, b1.Data)
	}
	ram, err := e.dbg.ReadMemory(ctx, BankRAM, 0xA000, 4)
	e.must(err)
	if len(ram.Data) != 4 {
		t.Fatal("ram read")
	}
	if _, err := e.dbg.ReadMemory(ctx, "nope", 0, 1); err == nil {
		t.Fatal("unknown bank accepted")
	}

	// Registers can be edited.
	e.must(e.dbg.SetRegister(ctx, "X", 0x42))
	regs, ch, err := e.dbg.Registers()
	e.must(err)
	if regs.X != 0x42 || !ch.X {
		t.Fatalf("%+v %+v", regs, ch)
	}
	e.must(e.dbg.SetRegister(ctx, "PC", addrJump))
	e.must(e.dbg.StepInto(ctx)) // the JMP
	e.stop(addrCall, ReasonStep)
	if err := e.dbg.SetRegister(ctx, "A", 0x100); err == nil {
		t.Fatal("A = $100 accepted")
	}
	_ = st

	// A screen grab works while stopped.
	d, err := e.dbg.Screen(ctx)
	e.must(err)
	if d.DebugWidth == 0 || len(d.Pixels) != int(d.DebugWidth)*int(d.DebugHeight) || d.InnerWidth != 320 {
		t.Fatalf("display %dx%d inner %dx%d", d.DebugWidth, d.DebugHeight, d.InnerWidth, d.InnerHeight)
	}
}

func TestRealInterruptsBRKAndJAM(t *testing.T) {
	e := startReal(t, Options{}, "-jamaction", "2")
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrAfter})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	e.stop(addrAfter, ReasonBreakpoint)

	e.must(e.dbg.RemovePoint(ctx, e.dbg.Points()[0].ID))
	// An IRQ arrives every frame.
	e.must(e.dbg.StopOnInterrupts(ctx, InterruptStops{IRQ: true}))
	e.must(e.dbg.Continue(ctx))
	st, err := e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonIRQ {
		t.Fatalf("reason %v at %#04x", st.Reason, st.PC)
	}
	// Only BRK now: the IRQs go by, a BRK in the code stops. Route the loop
	// through: jmp $0819 -> nop; brk.
	e.must(e.dbg.StopOnInterrupts(ctx, InterruptStops{BRK: true}))
	e.must(e.dbg.WriteMemory(ctx, "", 0x0816, []byte{0x19}))
	e.must(e.dbg.WriteMemory(ctx, "", 0x081A, []byte{0x00}))
	e.must(e.dbg.Continue(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBRK || st.InterruptedPC != 0x081A {
		t.Fatalf("reason %v at %#04x interrupted %#04x", st.Reason, st.PC, st.InterruptedPC)
	}
	e.must(e.dbg.StopOnInterrupts(ctx, InterruptStops{}))

	// An illegal opcode jams the CPU.
	e.must(e.dbg.SetRegister(ctx, "PC", 0x0818))
	e.must(e.dbg.WriteMemory(ctx, "", 0x0818, []byte{0x02}))
	e.must(e.dbg.Continue(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonJAM {
		t.Fatalf("reason %v at %#04x", st.Reason, st.PC)
	}
}

// basicPRG tokenises lines of (number, body) into a program at $0801.
func basicPRG(lines ...basicLine) []byte {
	out := []byte{0x01, 0x08}
	addr := 0x0801
	for _, l := range lines {
		next := addr + 5 + len(l.body)
		out = append(out, byte(next), byte(next>>8), byte(l.n), byte(l.n>>8))
		out = append(out, l.body...)
		out = append(out, 0)
		addr = next
	}
	return append(out, 0, 0)
}

type basicLine struct {
	n    int
	body []byte
}

func TestRealBasic(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	const (
		tokEq    = 0xB2
		tokDiv   = 0xAD
		tokGoto  = 0x89
		tokPrint = 0x99
	)
	prg := basicPRG(
		basicLine{10, []byte{'A', tokEq, '1'}},
		basicLine{20, []byte{'B', tokEq, '2'}},
		basicLine{30, []byte{'C', tokEq, '1', tokDiv, '0'}},
		basicLine{40, []byte{tokGoto, '4', '0'}},
	)
	path := filepath.Join(t.TempDir(), "basic.prg")
	e.must(os.WriteFile(path, prg, 0o600))

	e.must(e.dbg.StopOnBasicError(ctx, true))
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	st, err := e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBreakpoint || st.BasicLine != 20 || len(st.Points) != 1 || st.Points[0] != bp.ID {
		t.Fatalf("%+v", st)
	}
	if line, err := e.dbg.BasicLine(ctx); err != nil || line != 20 {
		t.Fatalf("line %d %v", line, err)
	}
	e.must(e.dbg.BasicStep(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicLine || st.BasicLine != 30 {
		t.Fatalf("%+v", st)
	}
	// The error: ?DIVISION BY ZERO ERROR (number 20) in line 30.
	e.must(e.dbg.Continue(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicError || st.BasicError != 20 || st.BasicLine != 30 || st.BasicText != "?DIVISION BY ZERO ERROR" {
		t.Fatalf("%+v", st)
	}
}

func TestRealFrameAndRaster(t *testing.T) {
	e := startReal(t, Options{RasterLine: 0})
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrAfter})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	st := e.stop(addrAfter, ReasonBreakpoint)
	if !st.Registers.HasRaster {
		t.Skip("this machine reports no raster line")
	}
	e.must(e.dbg.RemovePoint(ctx, e.dbg.Points()[0].ID))
	start := time.Now()
	for i := 0; i < 2; i++ {
		e.must(e.dbg.StepFrame(ctx))
		st, err := e.dbg.WaitStopped(ctx)
		e.must(err)
		if st.Reason != ReasonRaster || st.Registers.Raster != 0 {
			t.Fatalf("frame %d: %v raster %d pc %#04x", i, st.Reason, st.Registers.Raster, st.PC)
		}
	}
	t.Logf("two frames took %v", time.Since(start))
	e.must(e.dbg.RunToRaster(ctx, 100))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonRaster || st.Registers.Raster != 100 {
		t.Fatalf("%v raster %d", st.Reason, st.Registers.Raster)
	}
}

// TestRealCycles checks that TextClock reads a stopwatch from VICE's text
// monitor. The second reading was not higher than the first (the monitor
// holds the CPU), so nothing here depends on it. Used as a Session Clock it did not work with VICE 3.10: a
// stopwatch command makes VICE run the CPU on, so the stop it was read at
// does not hold. See Options.Clock.
func TestRealCycles(t *testing.T) {
	addr := freeAddr(t)
	clock, err := NewTextClock(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer clock.Close()
	e := startReal(t, Options{}, "-remotemonitor", "-remotemonitoraddress", "ip4://"+addr)
	ctx := e.ctx()
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	time.Sleep(500 * time.Millisecond)
	n, err := clock.Cycles(ctx)
	e.must(err)
	if n == 0 {
		t.Fatal("stopwatch reads 0")
	}
}

func TestRealRebind(t *testing.T) {
	cfg := realConfig(t)
	first := startReal(t, Options{})
	ctx := first.ctx()
	bp, err := first.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub})
	first.must(err)
	if err := first.vice.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-first.dbg.Done():
		t.Fatal("the session ended with the emulator")
	case <-time.After(100 * time.Millisecond):
	}
	deadline := time.Now().Add(5 * time.Second)
	for first.dbg.State() != Exited && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if first.dbg.State() != Exited {
		t.Fatal("exit not noticed")
	}
	// A new emulator, the same session: the breakpoint is still there.
	vs, err := vice.Launch(ctx, cfg, vice.Program{})
	first.must(err)
	defer vs.Stop()
	first.must(first.dbg.Rebind(ctx, vs.Client()))
	first.must(first.dbg.Autostart(ctx, first.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))
	st := first.stop(addrSub, ReasonBreakpoint)
	if len(st.Points) != 1 || st.Points[0] != bp.ID {
		t.Fatalf("%+v", st)
	}
}
