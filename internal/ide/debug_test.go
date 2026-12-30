package ide

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

func (r *rig) startDebug() {
	r.t.Helper()
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Debug: true}); err != nil {
		r.t.Fatal(err)
	}
}

func hasCall(f *idetest.Session, prefix string) bool { return f.Count(prefix) > 0 }

func waitCond(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDebugAppliesBreakpointsBeforeTheProgramStarts(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n20 print 2\n30 end\n"}, basicProject)
	fake := idetest.New()
	var opts debugger.Options
	r.attachFn = func(o debugger.Options) (DebugSession, error) { opts = o; return fake, nil }
	r.ctl.Breakpoints.Toggle("a.bas", 2)
	r.ctl.Breakpoints.Toggle("a.bas", 3)
	r.ctl.Breakpoints.Update("a.bas", 3, func(b *Breakpoint) { b.Disabled = true })

	r.startDebug()
	st := r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	if st.Result == nil || st.Result.Profile != "debug" {
		t.Fatalf("not built with the debug profile: %+v", st.Result)
	}
	if opts.BasicLines == nil || opts.Lines == nil {
		t.Fatal("the debugger got no line maps")
	}
	calls := fake.Calls()
	// Order: breakpoints, BASIC error stop, then autostart.
	want := []string{"AddBreakpoint a.bas:2 basic=true", "AddBreakpoint a.bas:3 basic=true", "StopOnBasicError true", "Autostart"}
	var got []string
	for _, c := range calls {
		for _, w := range want {
			if strings.HasPrefix(c, w) {
				got = append(got, w)
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("calls %q", calls)
	}
	if !strings.Contains(strings.Join(calls, "|"), "a.bas:3 basic=true cond=\"\" ignore=0 log=\"\" off=true") {
		t.Fatalf("the disabled breakpoint was set enabled: %q", calls)
	}
	if !st.Debug.Basic {
		t.Fatal("a .bas program is not marked BASIC")
	}
	r.ctl.Shutdown()
}

func TestDebugStopStepsAndSyncs(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n20 print 2\n30 end\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	d := r.ctl.Debug()
	if d == nil {
		t.Fatal("no debug session")
	}

	fake.StopAt(0xA7D8, debugger.ReasonBreakpoint, "a.bas", 2)
	st := r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	if st.Debug.Stop.Line != 2 || st.Debug.Stop.Reason != debugger.ReasonBreakpoint {
		t.Fatalf("stop %+v", st.Debug.Stop)
	}
	gen := st.Debug.Gen

	// BASIC steps by line.
	d.StepOver()
	waitCond(t, "BasicStep", func() bool { return hasCall(fake, "BasicStep") })
	r.wait("running", func(st Status) bool { return st.Debug.State == debugger.Running })
	fake.StopAt(0xA7D8, debugger.ReasonBasicLine, "a.bas", 3)
	st = r.wait("second stop", func(st Status) bool { return st.Debug.Stopped() && st.Debug.Gen > gen })

	// A breakpoint added while the program is stopped reaches the session.
	r.ctl.ToggleBreakpoint("a.bas", 1)
	waitCond(t, "live add", func() bool { return hasCall(fake, "AddBreakpoint a.bas:1") })
	r.ctl.Breakpoints.Update("a.bas", 1, func(b *Breakpoint) { b.Condition = "A == 1"; b.Log = "x" })
	r.ctl.BreakpointsChanged()
	waitCond(t, "condition", func() bool { return hasCall(fake, "SetPointCondition") && hasCall(fake, "SetPointLog") })
	r.ctl.ToggleBreakpoint("a.bas", 1)
	waitCond(t, "remove", func() bool { return hasCall(fake, "RemovePoint") })

	// A failing command shows up in the status, not as a crash.
	fake.Fail = context.DeadlineExceeded
	d.Continue()
	r.wait("error status", func(st Status) bool { return st.Debug.Err != "" })

	// Stopping ends the session.
	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
	r.wait("ended", func(st Status) bool { return st.Kind == KindStopped && !st.Debug.Active })
	if r.ctl.Debug() != nil {
		t.Fatal("the session is still there")
	}
}

func TestDebugRunWithoutAttachFailsCleanly(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 end\n"}, basicProject)
	r.startDebug() // attachFn is nil: "no debugger"
	st := r.wait("failure", idle)
	if st.Kind != KindCrashed || st.Debug.Active {
		t.Fatalf("status %+v", st)
	}
	select {
	case s := <-r.sessions:
		if s.stops == 0 {
			t.Fatal("the emulator was left running")
		}
	case <-time.After(time.Second):
		t.Fatal("no emulator was launched")
	}
}

func TestDebugEmulatorCrashEndsTheSession(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 goto 10\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	fake.StopAt(0xA7D8, debugger.ReasonBreakpoint, "a.bas", 1)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })

	vs := <-r.sessions
	vs.end(errors.New("exit status 1"), "emulator died")
	st := r.wait("crash", func(st Status) bool { return st.Kind == KindCrashed })
	if st.Debug.Active || r.ctl.Debug() != nil {
		t.Fatal("the debug session outlived the emulator")
	}
	// A command on the dead session is harmless.
	r.ctl.BreakpointsChanged()
	if st.Errors == 0 {
		t.Fatal("the crash was not reported as a problem")
	}
}

func TestDebugReadsRegistersAndMemory(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 end\n"}, basicProject)
	fake := idetest.New()
	fake.Mem[0x0400], fake.Mem[0x0401] = 0x41, 0x42
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	d := r.ctl.Debug()
	if _, err := d.ReadMemory(0x400, 2); !errors.Is(err, ErrRunning) || errors.Is(err, ErrNoSession) {
		t.Fatalf("running program: %v", err)
	}
	if _, err := d.Registers(); !errors.Is(err, ErrRunning) {
		t.Fatalf("running program: %v", err)
	}
	fake.StopAt(0xA7D8, debugger.ReasonBreakpoint, "a.bas", 1)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	b, err := d.ReadMemory(0x400, 2)
	if err != nil || len(b) != 2 || b[0] != 0x41 || b[1] != 0x42 {
		t.Fatalf("read %x, %v", b, err)
	}
	if regs, err := d.Registers(); err != nil || regs.PC != 0xA7D8 {
		t.Fatalf("registers %+v, %v", regs, err)
	}
	for _, c := range []struct {
		addr uint16
		n    int
	}{{0, 0}, {0, MaxReadMemory + 1}, {0xFFFF, 2}} {
		if _, err := d.ReadMemory(c.addr, c.n); err == nil {
			t.Errorf("read %04x+%d: no error", c.addr, c.n)
		}
	}
}

func TestDebugPokeMemory(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 end\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	d := r.ctl.Debug()
	if d != nil {
		if _, err := d.PokeMemory(0x400, []byte{1}); !errors.Is(err, ErrNoSession) {
			t.Fatalf("no session: %v", err)
		}
	}
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	d = r.ctl.Debug()
	// running: the write halts and goes on
	b, err := d.PokeMemory(0x400, []byte{0x41, 0x42})
	if err != nil || len(b) != 2 || b[0] != 0x41 || b[1] != 0x42 || fake.Mem[0x401] != 0x42 {
		t.Fatalf("poke %x, %v", b, err)
	}
	for _, c := range []struct {
		addr uint16
		n    int
	}{{0, 0}, {0, MaxReadMemory + 1}, {0xFFFF, 2}} {
		if _, err := d.PokeMemory(c.addr, make([]byte, c.n)); err == nil {
			t.Errorf("poke %04x+%d: no error", c.addr, c.n)
		}
	}
}
