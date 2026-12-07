package debugger

// Tests of the debugger against a real VICE, in the spirit of the plugin's
// tests/c64_asm/test_real_vice.py and test_real_vice_pro.py (MIT licensed; see
// THIRD_PARTY_NOTICES.md): a breakpoint, stepping into and out, a watchpoint
// on the border colour, conditions and ignored hits, a pause, the cycle
// counter. They open an emulator window, so they run only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run Real -v
//
// and x64sc is on PATH. The program is a few bytes, no assembler and no ROM
// files are involved: VICE brings its own.

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// loopPRG is
//
//	10 SYS2061
//	$080D  ldx #0
//	$080F  jsr sub          ; returns to $0812
//	$0812  stx $d020
//	$0815  jmp $080f
//	$0818  nop
//	$0819  nop
//	$081A  sub: inx
//	$081B  rts
var loopPRG = []byte{
	0x01, 0x08, // load address
	0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '1', 0x00, 0x00, 0x00,
	0xA2, 0x00, // 080D ldx #0
	0x20, 0x1A, 0x08, // 080F jsr $081a
	0x8E, 0x20, 0xD0, // 0812 stx $d020
	0x4C, 0x0F, 0x08, // 0815 jmp $080f
	0xEA, 0xEA, // 0818, 0819 nop nop
	0xE8, // 081A inx
	0x60, // 081B rts
}

const (
	addrStart  = 0x080D
	addrCall   = 0x080F
	addrAfter  = 0x0812
	addrJump   = 0x0815
	addrSub    = 0x081A
	addrReturn = 0x081B
)

func realConfig(t *testing.T) vice.Config {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	return vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}
}

type realEnv struct {
	t    *testing.T
	vice *vice.Session
	dbg  *Session
	prg  string
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func startReal(t *testing.T, opt Options, extraArgs ...string) *realEnv {
	t.Helper()
	cfg := realConfig(t)
	cfg.ExtraArgs = extraArgs
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dbg, err := Attach(ctx, vs.Client(), opt)
	if err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	prg := filepath.Join(t.TempDir(), "loop.prg")
	if err := os.WriteFile(prg, loopPRG, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		dbg.Close()
		if err := vs.Stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
	})
	return &realEnv{t: t, vice: vs, dbg: dbg, prg: prg}
}

func (e *realEnv) ctx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	e.t.Cleanup(cancel)
	return ctx
}

func (e *realEnv) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

// stop waits for the next stop and checks its PC and reason.
func (e *realEnv) stop(pc uint16, reason Reason) *Stop {
	e.t.Helper()
	st, err := e.dbg.WaitStopped(e.ctx())
	if err != nil {
		e.t.Fatal(err)
	}
	if st.PC != pc || st.Reason != reason {
		e.t.Fatalf("stopped at %#04x for %v, want %#04x for %v", st.PC, st.Reason, pc, reason)
	}
	return st
}

func TestRealBreakpointStepWatch(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}))

	// The breakpoint stops at the start of the subroutine.
	st := e.stop(addrSub, ReasonBreakpoint)
	if len(st.Points) != 1 || st.Points[0] != bp.ID || st.Registers.X != 0 {
		t.Fatalf("%+v", st)
	}
	if got := st.Registers.FlagString(); len(got) != 8 {
		t.Fatalf("flags %q", got)
	}

	// Step into: INX.
	e.must(e.dbg.StepInto(ctx))
	st = e.stop(addrReturn, ReasonStep)
	if st.Registers.X != 1 || !st.Changed.X || !st.Changed.PC || st.Changed.A {
		t.Fatalf("X=%d changed %+v", st.Registers.X, st.Changed)
	}
	// The stack holds the return address; the call stack shows it.
	frames, err := e.dbg.CallStack(ctx)
	e.must(err)
	// Below the program's own frame sit the BASIC interpreter's (it called SYS).
	if len(frames) < 2 || frames[0].PC != addrReturn || frames[1].PC != addrAfter ||
		frames[1].CallSite != addrCall || frames[0].Entry != addrSub || !frames[0].HasEntry {
		t.Fatalf("frames %+v", frames)
	}
	// Step into the RTS: back after the JSR.
	e.must(e.dbg.StepInto(ctx))
	e.stop(addrAfter, ReasonStep)

	// Continue: the loop calls the subroutine again.
	e.must(e.dbg.Continue(ctx))
	st = e.stop(addrSub, ReasonBreakpoint)
	if st.Registers.X != 1 {
		t.Fatalf("X=%d", st.Registers.X)
	}
	// Step out of the subroutine.
	e.must(e.dbg.StepOut(ctx))
	e.stop(addrAfter, ReasonStep)

	// Step over the JSR with the breakpoint out of the way.
	e.must(e.dbg.SetPointEnabled(ctx, bp.ID, false))
	e.must(e.dbg.StepInto(ctx)) // stx
	e.stop(addrJump, ReasonStep)
	e.must(e.dbg.StepInto(ctx)) // jmp
	e.stop(addrCall, ReasonStep)
	e.must(e.dbg.StepOver(ctx)) // jsr as a whole
	st = e.stop(addrAfter, ReasonStep)
	if st.Registers.X != 3 {
		t.Fatalf("X=%d", st.Registers.X)
	}

	// A breakpoint inside the subroutine stops a step over too.
	e.must(e.dbg.SetPointEnabled(ctx, bp.ID, true))
	e.must(e.dbg.RunTo(ctx, addrCall))
	e.stop(addrCall, ReasonRunTo)
	e.must(e.dbg.StepOver(ctx))
	e.stop(addrSub, ReasonBreakpoint)
	e.must(e.dbg.RemovePoint(ctx, bp.ID))

	// A watchpoint on a store to the border colour: VICE stops after the STX.
	w, err := e.dbg.AddWatchpoint(ctx, WatchSpec{Addr: 0xD020, Mode: binmon.OpStore})
	e.must(err)
	e.must(e.dbg.Continue(ctx))
	st = e.stop(addrJump, ReasonWatchpoint)
	if st.Access == nil || st.Access.PC != addrAfter || st.Access.Addr != 0xD020 || !st.Access.Write || st.Access.Read {
		t.Fatalf("access %+v", st.Access)
	}
	if len(st.Points) != 1 || st.Points[0] != w.ID {
		t.Fatalf("points %v", st.Points)
	}
	e.must(e.dbg.RemovePoint(ctx, w.ID))

	// Pause a running program.
	e.must(e.dbg.Continue(ctx))
	time.Sleep(200 * time.Millisecond)
	e.must(e.dbg.Pause(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonPause {
		t.Fatalf("reason %v", st.Reason)
	}
}
