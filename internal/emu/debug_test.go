package emu

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
	"pagezero/internal/vicii"
)

// The debugger on the built-in machine, with synthetic ROMs (no ROM data):
// a tiny program is written into RAM and PC set to it.

// testProg at $1000:
//
//	1000 LDX #$00
//	1002 INX            ; loop
//	1003 STX $2000
//	1006 JSR $1010
//	1009 CPX #$0A
//	100B BNE $1002
//	100D JMP $100D
//	1010 LDA $2000
//	1013 RTS
var testProg = []byte{
	0xA2, 0x00,
	0xE8,
	0x8E, 0x00, 0x20,
	0x20, 0x10, 0x10,
	0xE0, 0x0A,
	0xD0, 0xF5,
	0x4C, 0x0D, 0x10,
	0xAD, 0x00, 0x20,
	0x60,
}

// testLines maps the program's instructions to lines 1-9 of "prog.s".
type testLines struct{}

var testLineAddrs = []uint16{0x1000, 0x1002, 0x1003, 0x1006, 0x1009, 0x100B, 0x100D, 0x1010, 0x1013}

func (testLines) AddrsOf(file string, line int) []uint16 {
	if file != "prog.s" || line < 1 || line > len(testLineAddrs) {
		return nil
	}
	return []uint16{testLineAddrs[line-1]}
}

func (testLines) LineAt(addr uint16) (string, int, bool) {
	for i, a := range testLineAddrs {
		if a == addr {
			return "prog.s", i + 1, true
		}
	}
	return "", 0, false
}

func ctxT(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// debugSetup makes a running session with a held debugger, the program in
// memory and PC at $1000.
func debugSetup(t *testing.T, opt DebugOptions) (*Session, *Debugger) {
	t.Helper()
	return debugSetupStd(t, vicii.PAL, opt)
}

// debugSetupStd is debugSetup on a machine of a video standard.
func debugSetupStd(t *testing.T, std vicii.Variant, opt DebugOptions) (*Session, *Debugger) {
	t.Helper()
	s, err := NewSession(Config{ROMs: synthROMs(t), Standard: std}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	opt.Hold = true
	if opt.Lines == nil {
		opt.Lines = testLines{}
	}
	d, err := Attach(ctxT(t), s, opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	waitStop(t, d, debugger.ReasonPause)
	if err := d.WriteMemory(ctxT(t), debugger.BankCPU, 0x1000, testProg); err != nil {
		t.Fatal(err)
	}
	if err := d.SetRegister(ctxT(t), "PC", 0x1000); err != nil {
		t.Fatal(err)
	}
	waitStop(t, d, debugger.ReasonPause) // the amended stop
	return s, d
}

// waitStop reads events until a stop and checks its reason.
func waitStop(t *testing.T, d *Debugger, want debugger.Reason) *debugger.Stop {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-d.Events():
			if !ok {
				t.Fatal("events closed")
			}
			if ev.Kind == debugger.EventStopped {
				if ev.Stop.Reason != want {
					t.Fatalf("stop reason %v at $%04x, want %v", ev.Stop.Reason, ev.Stop.PC, want)
				}
				return ev.Stop
			}
		case <-timeout:
			t.Fatalf("no stop (%v)", want)
		}
	}
}

func TestBuiltinBreakpointStepsAndLines(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	p, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "prog.s", Line: 4}) // JSR at $1006
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonBreakpoint)
	if st.PC != 0x1006 || !st.HasLine || st.File != "prog.s" || st.Line != 4 || len(st.Points) != 1 || st.Points[0] != p.ID {
		t.Fatalf("stop %+v", st)
	}
	if st.Registers.X != 1 || !st.HasCycles {
		t.Fatalf("registers %+v", st.Registers)
	}
	// Step into the subroutine.
	if err := d.StepInto(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonStep)
	if st.PC != 0x1010 || st.Registers.SP != 0xFD-2+2-2 && st.Registers.SP == 0 {
		t.Fatalf("step into: %+v", st)
	}
	sp := st.Registers.SP
	// Step out of it.
	if err := d.StepOut(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonStep)
	if st.PC != 0x1009 || st.Registers.SP != sp+2 {
		t.Fatalf("step out: PC $%04x SP $%02x (in $%02x)", st.PC, st.Registers.SP, sp)
	}
	// Continue: the breakpoint hits again with X = 2.
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonBreakpoint)
	if st.Registers.X != 2 || !st.Changed.X || !st.HasSince {
		t.Fatalf("second hit %+v", st)
	}
	// Step over the JSR.
	if err := d.StepOver(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonStep)
	if st.PC != 0x1009 || st.Registers.A != 2 {
		t.Fatalf("step over: %+v", st)
	}
	// Run to cursor (line 7, the end loop) past the disabled breakpoint.
	if err := d.SetPointEnabled(ctx, p.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := d.RunToLine(ctx, "prog.s", 7); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonRunTo)
	if st.PC != 0x100D || st.Registers.X != 10 {
		t.Fatalf("run to: %+v", st)
	}
	frames, err := d.CallStack(ctx)
	if err != nil || len(frames) != 1 || frames[0].Line != 7 {
		t.Fatalf("call stack %+v %v", frames, err)
	}
	if pts := d.Points(); len(pts) != 1 || pts[0].Hits != 2 || pts[0].Enabled {
		t.Fatalf("points %+v", pts)
	}
}

func TestBuiltinConditionIgnoreAndLog(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1009, Condition: "(X == 5) && (@cpu:$2000 == 5)"}); err != nil {
		t.Fatal(err)
	}
	logp, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1010, Log: "x={X:d}"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	var logs []string
	timeout := time.After(10 * time.Second)
	var st *debugger.Stop
	for st == nil {
		select {
		case ev := <-d.Events():
			switch ev.Kind {
			case debugger.EventLog:
				if ev.PointID != logp.ID {
					t.Fatalf("log of point %d", ev.PointID)
				}
				logs = append(logs, ev.Message)
			case debugger.EventStopped:
				st = ev.Stop
			}
		case <-timeout:
			t.Fatal("no stop")
		}
	}
	if st.Reason != debugger.ReasonBreakpoint || st.Registers.X != 5 {
		t.Fatalf("stop %+v", st)
	}
	if strings.Join(logs, ",") != "x=1,x=2,x=3,x=4,x=5" {
		t.Fatalf("logs %q", logs)
	}
	// An ignore count: the third hit of the store's line stops.
	if err := d.SetPointEnabled(ctx, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := d.RemovePoint(ctx, logp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1002, Ignore: 2}); err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonBreakpoint)
	if st.PC != 0x1002 || st.Registers.X != 7 {
		t.Fatalf("ignore: %+v", st)
	}
	// Bad conditions are refused.
	for _, c := range []string{"A ==", "(A == 1", "Q == 1", "@foo:$10 == 1", "A = 1"} {
		if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1000, Condition: c}); err == nil {
			t.Errorf("condition %q accepted", c)
		}
	}
}

func TestBuiltinWatchpoints(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	// A load watch over the code itself: fetches are not loads.
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x1000, Len: 6, Mode: binmon.OpLoad}); err != nil {
		t.Fatal(err)
	}
	st0, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x2000, Mode: binmon.OpStore, Condition: "X == 3"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonWatchpoint)
	if st.PC != 0x1006 || st.Access == nil || st.Access.PC != 0x1003 || st.Access.Addr != 0x2000 || !st.Access.Write || st.Registers.X != 3 {
		t.Fatalf("store watch: %+v %+v", st, st.Access)
	}
	if len(st.Points) != 1 || st.Points[0] != st0.ID {
		t.Fatalf("points %v", st.Points)
	}
	// A load watch on $2000 stops after the LDA in the subroutine.
	if err := d.RemovePoint(ctx, st0.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x2000, Mode: binmon.OpLoad}); err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonWatchpoint)
	if st.PC != 0x1013 || st.Access == nil || st.Access.PC != 0x1010 || !st.Access.Read || st.Registers.A != 3 {
		t.Fatalf("load watch: %+v %+v", st, st.Access)
	}
	// An execute watchpoint.
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x100D, Mode: binmon.OpExec}); err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Points() {
		if p.Start == 0x2000 || p.Start == 0x1000 {
			if err := d.SetPointEnabled(ctx, p.ID, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonWatchpoint)
	if st.PC != 0x100D {
		t.Fatalf("exec watch: %+v", st)
	}
}

func TestBuiltinRegistersMemoryAndBanks(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if err := d.SetRegister(ctx, "A", 0x42); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonPause)
	r, _, err := d.Registers()
	if err != nil || r.A != 0x42 || st.Registers.A != 0x42 || r.Port1 != 0x37 && r.Port1 != 0x17 {
		t.Fatalf("registers %+v %v", r, err)
	}
	if err := d.SetRegister(ctx, "A", 0x100); err == nil {
		t.Fatal("9-bit A accepted")
	}
	if err := d.SetRegister(ctx, "Q", 1); err == nil {
		t.Fatal("unknown register accepted")
	}
	// The CPU sees the KERNAL at $E000, the RAM bank the RAM below it.
	if err := d.WriteMemory(ctx, debugger.BankRAM, 0xE000, []byte{0x11}); err != nil {
		t.Fatal(err)
	}
	cpu, err := d.ReadMemory(ctx, debugger.BankCPU, 0xE000, 3)
	if err != nil || cpu.Data[0] != 0x4C {
		t.Fatalf("cpu bank %x %v", cpu.Data, err)
	}
	ram, err := d.ReadMemory(ctx, debugger.BankRAM, 0xE000, 1)
	if err != nil || ram.Data[0] != 0x11 {
		t.Fatalf("ram bank %x %v", ram.Data, err)
	}
	rom, err := d.ReadMemory(ctx, debugger.BankROM, 0xA000, 1)
	if err != nil || rom.Data[0] != 0xBA {
		t.Fatalf("rom bank %x %v", rom.Data, err)
	}
	if err := d.WriteMemory(ctx, debugger.BankROM, 0xA000, []byte{1}); err == nil {
		t.Fatal("ROM write accepted")
	}
	if err := d.WriteMemory(ctx, debugger.BankIO, 0xD020, []byte{0x05}); err != nil {
		t.Fatal(err)
	}
	io, err := d.ReadMemory(ctx, debugger.BankIO, 0xD020, 1)
	if err != nil || io.Data[0]&0x0F != 0x05 {
		t.Fatalf("io bank %x %v", io.Data, err)
	}
	if _, err := d.ReadMemory(ctx, "nope", 0, 1); err == nil {
		t.Fatal("unknown bank accepted")
	}
	if _, err := d.ReadMemory(ctx, debugger.BankCPU, 0xFFFF, 2); err == nil {
		t.Fatal("range over $FFFF accepted")
	}
	// Changed marks: the loop's store shows as changed at the next stop.
	if _, err := d.ReadMemory(ctx, debugger.BankCPU, 0x2000, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1009}); err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	waitStop(t, d, debugger.ReasonBreakpoint)
	mv, err := d.ReadMemory(ctx, debugger.BankCPU, 0x2000, 1)
	if err != nil || mv.Data[0] != 1 || !mv.Changed[0] {
		t.Fatalf("changed: %+v %v", mv, err)
	}
	// WithHalted reads and writes on the machine's goroutine.
	err = d.WithHalted(ctx, func(h debugger.Halted) error {
		pc, _ := h.PC()
		if pc != 0x1009 {
			return errors.New("bad PC")
		}
		return h.Write(debugger.BankCPU, 0x2001, []byte{9})
	})
	if err != nil {
		t.Fatal(err)
	}
	mv, _ = d.ReadMemory(ctx, debugger.BankCPU, 0x2001, 1)
	if mv.Data[0] != 9 {
		t.Fatalf("WithHalted write: %x", mv.Data)
	}
}

func TestBuiltinPauseJamBRKAndReset(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	// Run into the end loop, then pause.
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if err := d.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonPause)
	if st.PC != 0x100D && st.PC != 0x100E {
		t.Logf("paused at $%04x", st.PC)
	}
	// A BRK stops at the handler with the BRK's address.
	if err := d.WriteMemory(ctx, debugger.BankCPU, 0x3000, []byte{0x00, 0xEA, 0x02}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetRegister(ctx, "PC", 0x3000); err != nil {
		t.Fatal(err)
	}
	waitStop(t, d, debugger.ReasonPause)
	if err := d.StopOnInterrupts(ctx, debugger.InterruptStops{BRK: true}); err != nil {
		t.Fatal(err)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonBRK)
	if st.PC != 0xE100 || st.InterruptedPC != 0x3000 {
		t.Fatalf("BRK: %+v", st)
	}
	// The RTI returns to $3002: a JAM.
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	waitStop(t, d, debugger.ReasonJAM)
	// Reset: stopped at the reset vector.
	if err := d.Reset(ctx, true); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonOther)
	if st.PC != 0xE000 {
		t.Fatalf("reset: %+v", st)
	}
}

func TestBuiltinRasterAndFrame(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if err := d.RunToRaster(ctx, 100); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonRaster)
	if !st.Registers.HasRaster || st.Registers.Raster != 100 {
		t.Fatalf("raster: %+v", st.Registers)
	}
	c0 := st.Cycles
	if err := d.StepFrame(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonRaster)
	if st.Registers.Raster != 0 || st.CyclesSince == 0 || st.Cycles <= c0 {
		t.Fatalf("frame: %+v", st)
	}
	if err := d.RunToRaster(ctx, 400); err == nil {
		t.Fatal("line 400 accepted")
	}
}

// lineTable makes a LineTable for the program: one line per instruction.
func TestBuiltinLineStep(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{LineTable: debugger.NewLineTable(lineSpans(), testLineAddrs, nil)})
	ctx := ctxT(t)
	if !d.CanStepLine() {
		t.Fatal("cannot step by lines at $1000")
	}
	if err := d.StepLine(ctx, debugger.StepOver); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonStep)
	if st.PC != 0x1002 {
		t.Fatalf("line step: %+v", st)
	}
}

func lineSpans() []debugger.LineSpan {
	var out []debugger.LineSpan
	for i, a := range testLineAddrs {
		end := uint32(a) + 1
		if i+1 < len(testLineAddrs) {
			end = uint32(testLineAddrs[i+1])
		}
		out = append(out, debugger.LineSpan{Line: i + 1, Start: uint32(a), End: end})
	}
	return out
}

func TestBuiltinAutostartAndUnsupported(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	dir := t.TempDir()
	prg := filepath.Join(dir, "p.prg")
	if err := os.WriteFile(prg, append([]byte{0x00, 0x10}, testProg...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x2000, Mode: binmon.OpStore}); err != nil {
		t.Fatal(err)
	}
	// The synthetic KERNAL never reaches READY: the program is not started,
	// but the machine runs and the watchpoint waits for $1000.
	if err := d.Autostart(ctx, prg, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	if d.State() != debugger.Running {
		t.Fatalf("state %v", d.State())
	}
	if err := d.Autostart(ctx, filepath.Join(dir, "x.crt"), debugger.AutostartOptions{}); !errors.Is(err, debugger.ErrUnsupported) {
		t.Fatalf("cartridge: %v", err)
	}
	for name, err := range map[string]error{
		"snapshot": d.SaveSnapshot(ctx, "x"),
		"basic":    d.BasicStep(ctx),
		"profile":  d.ProfileStart(ctx),
		"writes":   d.StartWriteCount(ctx, 0, 1),
	} {
		if !errors.Is(err, debugger.ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Basic: true, BasicLine: 10}); !errors.Is(err, debugger.ErrUnsupported) {
		t.Errorf("BASIC breakpoint: %v", err)
	}
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x300, Space: binmon.MemDrive8}); !errors.Is(err, debugger.ErrUnsupported) {
		t.Errorf("drive breakpoint: %v", err)
	}
	if err := d.StopOnBasicError(ctx, true); !errors.Is(err, debugger.ErrUnsupported) {
		t.Errorf("BASIC errors: %v", err)
	}
}

func TestBuiltinCloseDetaches(t *testing.T) {
	s, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1002}); err != nil {
		t.Fatal(err)
	}
	if _, err := Attach(ctx, s, DebugOptions{}); !errors.Is(err, ErrAttached) {
		t.Fatalf("second attach: %v", err)
	}
	d.Close()
	<-d.Exited()
	for range d.Events() {
	}
	hooked := true
	done := make(chan struct{})
	s.Do(func(m *c64emu.Machine) {
		hooked = m.OnExec != nil || m.OnAccess != nil || s.onHalt != nil || s.held.Load()
		close(done)
	})
	<-done
	if hooked {
		t.Fatal("hooks left after Close")
	}
	if err := d.Continue(ctx); !errors.Is(err, debugger.ErrExited) {
		t.Fatalf("continue after close: %v", err)
	}
	// A new debugger can attach.
	d2, err := Attach(ctx, s, DebugOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d2.Close()
}

func TestBuiltinSessionEndExits(t *testing.T) {
	s, d := debugSetup(t, DebugOptions{})
	s.Close()
	select {
	case <-d.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("debugger did not end with the session")
	}
	if d.State() != debugger.Exited {
		t.Fatalf("state %v", d.State())
	}
}

// The frame loop with breakpoints and watchpoints in, none hit, allocates
// nothing.
func TestBuiltinFrameLoopAllocFree(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x4000, Condition: "A == 1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddWatchpoint(ctx, debugger.WatchSpec{Addr: 0x5000, Len: 16, Mode: binmon.OpLoad | binmon.OpStore}); err != nil {
		t.Fatal(err)
	}
	// A conditional breakpoint that is reached but false allocates nothing
	// either.
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: 0x1002, Condition: "X == $FF"}); err != nil {
		t.Fatal(err)
	}
	var allocs float64
	err := d.call(ctx, func(m *c64emu.Machine) {
		d.h.letGo(goal{})
		d.s.held.Store(true) // the test runs the frames itself
		allocs = testing.AllocsPerRun(20, func() { m.RunFrame() })
	})
	if err != nil {
		t.Fatal(err)
	}
	if allocs != 0 {
		t.Fatalf("%v allocations per frame", allocs)
	}
}

func TestCondCompile(t *testing.T) {
	env := fakeEnv{a: 0x20, x: 5, m: 7}
	for text, want := range map[string]bool{
		"A == $20":                    true,
		"A == 20":                     true, // hexadecimal, like VICE
		"(A == 20) && (X == 5)":       true,
		"(A == 21) || (X != 5)":       false,
		"X + 1 == 6":                  true,
		"@cpu:$d012 == 7":             true,
		"@$1000 >= %111":              true,
		"X < A":                       true,
		"-X + 5 == 0":                 true,
		"(X / 0 == 1) || (A == $20)":  true,
		"FL == 0":                     true,
		"((((A == $20))))":            true,
		"A > $ff":                     false,
		"(RL == 0) && (CY == 0)":      true,
		"(SP == 0) && (PC == 0)":      true,
		"a0 == $A0":                   true,
		"(X == 5) && (@io:$d020 > 6)": true,
	} {
		c, err := compileCond(text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		if got := c.eval(env); got != want {
			t.Errorf("%q = %v, want %v", text, got, want)
		}
	}
	for _, bad := range []string{"A", "A ==", "== 1", "A == (1", "A == 1)", "@x:1 == 1", "A == $", strings.Repeat("(", 40) + "A == 1" + strings.Repeat(")", 40)} {
		if _, err := compileCond(bad); err == nil {
			t.Errorf("%q compiled", bad)
		}
	}
	if c, err := compileCond("  "); c != nil || err != nil {
		t.Fatalf("empty: %v %v", c, err)
	}
}

type fakeEnv struct {
	a, x, m int
}

func (f fakeEnv) reg(r condReg) int {
	switch r {
	case regA:
		return f.a
	case regX:
		return f.x
	}
	return 0
}

func (f fakeEnv) mem(byte, uint16) int { return f.m }
