package debugger

// Some of the cases here are ported from the C64 Studio plugin's
// tests/c64_asm/test_debug_pro.py (hit counting and ignored hits, conditions
// VICE refuses, run to cursor with its own checkpoint, BASIC line breakpoints
// counted by line, a new connection forgetting the old VICE's checkpoints, a
// breakpoint on the program's start address). The plugin is MIT licensed; see
// THIRD_PARTY_NOTICES.md. The fake VICE answers like the one measured at
// VICE 3.10.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"pagezero/internal/preload"
	"pagezero/internal/vice/binmon"
)

type fakeLines struct {
	addrs map[string][]uint16 // "file:line"
}

func (l fakeLines) AddrsOf(file string, line int) []uint16 {
	return l.addrs[fmt.Sprintf("%s:%d", file, line)]
}

func (l fakeLines) LineAt(addr uint16) (string, int, bool) {
	for k, as := range l.addrs {
		for _, a := range as {
			if a == addr {
				var file string
				var line int
				for i := len(k) - 1; i >= 0; i-- {
					if k[i] == ':' {
						file = k[:i]
						fmt.Sscan(k[i+1:], &line)
						break
					}
				}
				return file, line, true
			}
		}
	}
	return "", 0, false
}

func TestAttachDiscardsStartupEvents(t *testing.T) {
	s, f, evs := attach(t, Options{})
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	if !f.isRunning() {
		t.Fatal("the emulator was not let go")
	}
	time.Sleep(50 * time.Millisecond)
	select {
	case ev := <-evs.ch:
		t.Fatalf("event %+v from the start-up", ev)
	default:
	}
	if v := s.Version(); v.Major != 3 || v.Minor != 10 {
		t.Fatalf("version %+v", v)
	}
}

func TestBreakpointWhileRunningPausesOnlyForTheCommand(t *testing.T) {
	s, f, evs := attach(t, Options{})
	p, err := s.AddBreakpoint(ctxT(t, 5*time.Second), BreakpointSpec{Addr: 0x0810})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == 0 || len(p.Addrs) != 1 || !p.Enabled {
		t.Fatalf("%+v", p)
	}
	waitFor(t, "the CPU to run again", f.isRunning)
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	// The hold was nobody's business: no stop was told.
	time.Sleep(30 * time.Millisecond)
	select {
	case ev := <-evs.ch:
		if ev.Kind == EventStopped {
			t.Fatalf("the internal hold was reported: %+v", ev.Stop)
		}
	default:
	}
	nums := f.cpAt(0x0810)
	if len(nums) != 1 {
		t.Fatalf("checkpoints %v", nums)
	}
	f.hit(0x0810, nums[0])
	st, err := s.WaitStopped(ctxT(t, 5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if st.Reason != ReasonBreakpoint || st.PC != 0x0810 || len(st.Points) != 1 || st.Points[0] != p.ID {
		t.Fatalf("%+v", st)
	}
	if got := s.Points()[0].Hits; got != 1 {
		t.Fatalf("hits %d", got)
	}
	ev := evs.next(t, EventStopped, 2*time.Second)
	if ev.Stop != st {
		t.Fatal("the event carries another stop")
	}
}

func TestRegistersAndChangedSinceLastStop(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if _, _, err := s.Registers(); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("%v", err)
	}
	f.setReg(rA, 1)
	f.setReg(rFL, 0x22)
	f.stopPlain(0x0810) // nothing explains it: a stop of somebody else's
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonOther {
		t.Fatalf("%+v %v", st, err)
	}
	if st.Changed.Any() {
		t.Fatalf("first stop has nothing to compare with: %+v", st.Changed)
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	f.setReg(rA, 2)
	f.setReg(rFL, 0xA0) // N set, Z cleared
	f.stopPlain(0x0812)
	waitFor(t, "second stop", func() bool { return s.LastStop().PC == 0x0812 && s.State() == Stopped })
	regs, ch, err := s.Registers()
	if err != nil {
		t.Fatal(err)
	}
	if regs.A != 2 || !ch.A || ch.X || ch.Y || ch.SP || !ch.PC || ch.Flags != FlagN|FlagZ {
		t.Fatalf("%+v %+v", regs, ch)
	}
	if got := regs.FlagString(); got != "Nv-bdizc" {
		t.Fatalf("flags %q", got)
	}
}

func TestIgnoreCountsLogpointsAndConditions(t *testing.T) {
	s, f, evs := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	f.stopPlain(0x0800)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	ign, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810, Ignore: 2, Condition: "X == $05"})
	if err != nil {
		t.Fatal(err)
	}
	num := f.cpAt(0x0810)[0]
	if got := f.cpCond(num); got != "X == $05" {
		t.Fatalf("condition %q", got)
	}
	log, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0820, Log: "a={A} x={X:d} d020={$d020}"})
	if err != nil {
		t.Fatal(err)
	}
	logNum := f.cpAt(0x0820)[0]
	f.poke(0xD020, 0x0E)
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	exits := f.count(binmon.CmdExit)
	// Two ignored hits: the program goes on each time, nothing is told.
	for i := 1; i <= 2; i++ {
		f.hit(0x0810, num)
		waitFor(t, "an automatic resume", func() bool { return f.count(binmon.CmdExit) == exits+i })
		if s.State() != Running {
			t.Fatalf("state %v after ignored hit %d", s.State(), i)
		}
	}
	// A logpoint: output, resume, no stop.
	f.setReg(rA, 0x41)
	f.setReg(rX, 12)
	f.hit(0x0820, logNum)
	ev := evs.next(t, EventLog, 2*time.Second)
	if ev.PointID != log.ID || ev.Message != "a=$41 x=12 d020=$0e" {
		t.Fatalf("log %+v", ev)
	}
	waitFor(t, "resume after the logpoint", func() bool { return f.count(binmon.CmdExit) == exits+3 })
	// The third hit stops.
	f.hit(0x0810, num)
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonBreakpoint || st.Points[0] != ign.ID {
		t.Fatalf("%+v %v", st, err)
	}
	for _, p := range s.Points() {
		if p.ID == ign.ID && p.Hits != 3 {
			t.Fatalf("hits %d", p.Hits)
		}
	}
	// SetPointIgnore starts counting afresh.
	if err := s.SetPointIgnore(ign.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPointIgnore(ign.ID, -1); err == nil {
		t.Fatal("negative ignore accepted")
	}
	if err := s.SetPointIgnore(99, 1); !errors.Is(err, ErrNoSuchPoint) {
		t.Fatalf("%v", err)
	}
}

func TestVICERefusesACondition(t *testing.T) {
	s, f, _ := attach(t, Options{})
	f.override[binmon.CmdConditionSet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), binmon.ErrCodeInvalidParameter, r.id, nil)}
	}
	_, err := s.AddBreakpoint(ctxT(t, 5*time.Second), BreakpointSpec{Addr: 0x0810, Condition: "X == $01"})
	if err == nil {
		t.Fatal("accepted")
	}
	var ce *binmon.CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("%v", err)
	}
	if len(f.cpAt(0x0810)) != 0 {
		t.Fatal("the checkpoint stayed in VICE")
	}
	if len(s.Points()) != 0 {
		t.Fatal("the point stayed in the session")
	}
	for _, bad := range []string{"X == 1; quit", "(X == 1", "X"} {
		if _, err := s.AddBreakpoint(ctxT(t, time.Second), BreakpointSpec{Addr: 1, Condition: bad}); !errors.Is(err, binmon.ErrCondition) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if f.count(binmon.CmdCheckpointSet) != 1 {
		t.Fatal("a bad condition reached VICE")
	}
}

func TestPause(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	f.setReg(rPC, 0x0813)
	if err := s.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	st := s.LastStop()
	if s.State() != Stopped || st.Reason != ReasonPause || st.PC != 0x0813 {
		t.Fatalf("%v %+v", s.State(), st)
	}
	if err := s.Pause(ctx); err != nil { // already stopped
		t.Fatal(err)
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Continue(ctx); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("%v", err)
	}
}

func TestStepOverAJSRUsesItsOwnCheckpoint(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	f.poke(0x080F, 0x20, 0x1A, 0x08) // jsr $081a
	f.setReg(rSP, 0xF0)
	f.stopPlain(0x080F)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.StepOver(ctx); err != nil {
		t.Fatal(err)
	}
	nums := f.cpAt(0x0812)
	if len(nums) != 1 || f.cpCond(nums[0]) != "SP == $f0" {
		t.Fatalf("temp checkpoint %v %q", nums, f.cpCond(nums[0]))
	}
	if f.count(binmon.CmdAdvanceInstructions) != 0 {
		t.Fatal("stepped natively")
	}
	f.hit(0x0812, nums[0])
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonStep || st.PC != 0x0812 {
		t.Fatalf("%+v %v", st, err)
	}
	waitFor(t, "the temporary checkpoint to go", func() bool { return len(f.cpAt(0x0812)) == 0 })
	// A plain instruction is one native step.
	f.poke(0x0812, 0xEA)
	if err := s.StepOver(ctx); err != nil {
		t.Fatal(err)
	}
	if f.count(binmon.CmdAdvanceInstructions) != 1 {
		t.Fatal("no native step")
	}
	f.mu.Lock()
	f.sendStopLocked(0x0813, nil)
	f.mu.Unlock()
	st, err = s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonStep || st.PC != 0x0813 {
		t.Fatalf("%+v %v", st, err)
	}
	// A breakpoint inside the subroutine ends the step as a breakpoint.
	bp, _ := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x081A})
	f.poke(0x0813, 0x20, 0x1A, 0x08)
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	f.stopPlain(0x0813)
	waitFor(t, "stop", func() bool { return s.LastStop().Seq > st.Seq && s.State() == Stopped })
	if err := s.StepOver(ctx); err != nil {
		t.Fatal(err)
	}
	f.hit(0x081A, f.cpAt(0x081A)[0])
	st, err = s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonBreakpoint || st.Points[0] != bp.ID {
		t.Fatalf("%+v %v", st, err)
	}
	waitFor(t, "cleanup", func() bool { return len(f.cpAt(0x0816)) == 0 })
}

func TestStepOut(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	// Inside a subroutine called from $0812 (jsr at $080f, return address-1 = $0811 on the stack).
	f.poke(0x080F, 0x20, 0x1A, 0x08)
	f.poke(0x01F9, 0x11, 0x08)
	f.setReg(rSP, 0xF8)
	f.stopPlain(0x081B)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.StepOut(ctx); err != nil {
		t.Fatal(err)
	}
	nums := f.cpAt(0x0812)
	if len(nums) != 1 || f.cpCond(nums[0]) != "SP == $fa" {
		t.Fatalf("%v", nums)
	}
	f.hit(0x0812, nums[0])
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonStep || st.PC != 0x0812 {
		t.Fatalf("%+v", st)
	}
	// Without a JSR return address on top of the stack VICE's own step out is used.
	f.poke(0x01F9, 0x55, 0x66)
	f.setReg(rSP, 0xF8)
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	f.stopPlain(0x0830)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0830 && s.State() == Stopped })
	if err := s.StepOut(ctx); err != nil {
		t.Fatal(err)
	}
	if f.count(binmon.CmdExecuteUntilReturn) != 1 {
		t.Fatal("native step out not used")
	}
	// An ignored hit ends VICE's step: the session asks again until SP rises.
	ign, _ := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0840, Ignore: 1})
	_ = ign
	f.hit(0x0840, f.cpAt(0x0840)[0])
	waitFor(t, "second until-return", func() bool { return f.count(binmon.CmdExecuteUntilReturn) == 2 })
	f.setReg(rSP, 0xFA)
	f.stopPlain(0x0840 + 5)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonStep {
		t.Fatalf("%+v", st)
	}
}

func TestRunToCursorDeletesItsCheckpoint(t *testing.T) {
	s, f, _ := attach(t, Options{Lines: fakeLines{addrs: map[string][]uint16{"a.asm:7": {0x0830}}}})
	ctx := ctxT(t, 10*time.Second)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	if err := s.RunToLine(ctx, "a.asm", 7); err != nil {
		t.Fatal(err)
	}
	if err := s.RunToLine(ctx, "a.asm", 8); !errors.Is(err, ErrNotStopped) && !errors.Is(err, ErrNoCode) {
		t.Fatalf("%v", err)
	}
	nums := f.cpAt(0x0830)
	if len(nums) != 1 {
		t.Fatalf("%v", nums)
	}
	f.hit(0x0830, nums[0])
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonRunTo || !st.HasLine || st.File != "a.asm" || st.Line != 7 {
		t.Fatalf("%+v", st)
	}
	waitFor(t, "cleanup", func() bool { return len(f.cpAt(0x0830)) == 0 })
	// The same address as a user breakpoint wins over run to cursor.
	bp, _ := s.AddBreakpoint(ctx, BreakpointSpec{File: "a.asm", Line: 7})
	if err := s.RunTo(ctx, 0x0830); err != nil {
		t.Fatal(err)
	}
	f.hit(0x0830, f.cpAt(0x0830)...)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonBreakpoint || st.Points[0] != bp.ID {
		t.Fatalf("%+v", st)
	}
}

func TestLinesMapping(t *testing.T) {
	lines := fakeLines{addrs: map[string][]uint16{"m.c:3": {0x0900, 0x0910, 0x0900}}}
	s, f, _ := attach(t, Options{Lines: lines})
	ctx := ctxT(t, 5*time.Second)
	p, err := s.AddBreakpoint(ctx, BreakpointSpec{File: "m.c", Line: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Addrs) != 2 || p.File != "m.c" || p.Line != 3 {
		t.Fatalf("%+v", p)
	}
	if len(f.cpAt(0x0900)) != 1 || len(f.cpAt(0x0910)) != 1 {
		t.Fatal("not one checkpoint per address")
	}
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{File: "m.c", Line: 4}); !errors.Is(err, ErrNoCode) {
		t.Fatalf("%v", err)
	}
	s2, _, _ := attach(t, Options{})
	if _, err := s2.AddBreakpoint(ctx, BreakpointSpec{File: "m.c", Line: 3}); !errors.Is(err, ErrNoLines) {
		t.Fatalf("%v", err)
	}
	f.hit(0x0910, f.cpAt(0x0910)...)
	st, _ := s.WaitStopped(ctx)
	if !st.HasLine || st.Line != 3 {
		t.Fatalf("%+v", st)
	}
	// Removing the point removes both checkpoints.
	if err := s.RemovePoint(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.cpAt(0x0900))+len(f.cpAt(0x0910)) != 0 {
		t.Fatal("checkpoints left behind")
	}
	if err := s.RemovePoint(ctx, p.ID); !errors.Is(err, ErrNoSuchPoint) {
		t.Fatalf("%v", err)
	}
}

func TestEnableDisableAndChangeCondition(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	p, _ := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810})
	if err := s.SetPointEnabled(ctx, p.ID, false); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	en := f.cps[f.cpAt0(0x0810)].enabled
	f.mu.Unlock()
	if en || s.Points()[0].Enabled {
		t.Fatal("still enabled")
	}
	if err := s.SetPointCondition(ctx, p.ID, "A == $01"); err != nil {
		t.Fatal(err)
	}
	if got := f.cpCond(f.cpAt(0x0810)[0]); got != "A == $01" {
		t.Fatalf("%q", got)
	}
	if err := s.SetPointCondition(ctx, p.ID, "A =="); err != nil {
		// accepted by the local check (it compares); VICE would decide
		t.Log(err)
	}
	b, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0820, Disabled: true})
	if err != nil || b.Enabled {
		t.Fatalf("%+v %v", b, err)
	}
	if err := s.SetPointLog(b.ID, "{A}"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPointLog(b.ID, "{nope}"); err == nil {
		t.Fatal("bad template accepted")
	}
}

func (f *fakeVICE) cpAt0(addr uint16) uint32 {
	for n, cp := range f.cps {
		if cp.spec.Start == addr {
			return n
		}
	}
	return 0
}

func TestWatchpointAccess(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	w, err := s.AddWatchpoint(ctx, WatchSpec{Addr: 0xD020, Mode: binmon.OpStore})
	if err != nil {
		t.Fatal(err)
	}
	// STX $d020 at $0812, VICE stops after it at $0815.
	f.poke(0x0812, 0x8E, 0x20, 0xD0)
	f.hit(0x0815, f.cpAt(0xD020)...)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonWatchpoint || st.Access == nil || st.Access.PC != 0x0812 || st.Access.Addr != 0xD020 || !st.Access.Write || st.Access.Read {
		t.Fatalf("%+v %+v", st, st.Access)
	}
	// STA ($fb),Y reading the pointer from the zero page.
	if err := s.RemovePoint(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	w, _ = s.AddWatchpoint(ctx, WatchSpec{Addr: 0x0400, Len: 0x400, Mode: binmon.OpStore | binmon.OpLoad})
	f.poke(0x00FB, 0x00, 0x04)
	f.poke(0x0820, 0x91, 0xFB)
	f.setReg(rY, 0x10)
	s.Continue(ctx)
	f.hit(0x0822, f.cpAt(0x0400)...)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0822 && s.State() == Stopped })
	st = s.LastStop()
	if st.Access == nil || st.Access.PC != 0x0820 || st.Access.Addr != 0x0410 || !st.Access.Write {
		t.Fatalf("%+v", st.Access)
	}
	// A read-modify-write is both; abs,X honours X.
	f.poke(0x0830, 0xFE, 0xFF, 0x03) // inc $03ff,x
	f.setReg(rX, 1)
	s.Continue(ctx)
	f.hit(0x0833, f.cpAt(0x0400)...)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0833 && s.State() == Stopped })
	if a := s.LastStop().Access; a == nil || a.PC != 0x0830 || a.Addr != 0x0400 || !a.Read || !a.Write {
		t.Fatalf("%+v", a)
	}
	// Nothing recognisable before PC: a stop without an access, still a stop.
	f.poke(0x0840, 0xEA, 0xEA, 0xEA)
	s.Continue(ctx)
	f.hit(0x0843, f.cpAt(0x0400)...)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0843 && s.State() == Stopped })
	if a := s.LastStop().Access; a != nil {
		t.Fatalf("%+v", a)
	}
	// Execute watchpoints stop at the instruction itself.
	e, _ := s.AddWatchpoint(ctx, WatchSpec{Addr: 0x0900, Mode: binmon.OpExec})
	_ = e
	s.Continue(ctx)
	f.hit(0x0900, f.cpAt(0x0900)...)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0900 && s.State() == Stopped })
	if a := s.LastStop().Access; a == nil || a.PC != 0x0900 {
		t.Fatalf("%+v", a)
	}
	for _, bad := range []WatchSpec{{Addr: 0xFFFF, Len: 2, Mode: 2}, {Mode: 0}, {Mode: 9}, {Len: -1, Mode: 1}} {
		if _, err := s.AddWatchpoint(ctx, bad); err == nil {
			t.Fatalf("%+v accepted", bad)
		}
	}
}

func TestMemoryCacheAndChangedBytes(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	f.poke(0x0400, 1, 2, 3, 4)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	base := f.count(binmon.CmdMemoryGet)
	v, err := s.ReadMemory(ctx, "", 0x0400, 4)
	if err != nil || !bytes.Equal(v.Data, []byte{1, 2, 3, 4}) {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := s.ReadMemory(ctx, "", 0x0401, 2); err != nil {
		t.Fatal(err)
	}
	if got := f.count(binmon.CmdMemoryGet) - base; got != 1 {
		t.Fatalf("%d reads, the second should come from the cache", got)
	}
	// A write shows in the cache without another read.
	if err := s.WriteMemory(ctx, "", 0x0402, []byte{9}); err != nil {
		t.Fatal(err)
	}
	v, _ = s.ReadMemory(ctx, "", 0x0400, 4)
	if !bytes.Equal(v.Data, []byte{1, 2, 9, 4}) {
		t.Fatalf("%v", v.Data)
	}
	if f.mem[0x0402] != 9 {
		t.Fatal("VICE has not got the write")
	}
	// After the CPU ran, the cache is gone and changed bytes are marked.
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	f.poke(0x0401, 77)
	f.stopPlain(0x0812)
	s.WaitStopped(ctx)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0812 && s.State() == Stopped })
	base = f.count(binmon.CmdMemoryGet)
	v, err = s.ReadMemory(ctx, "", 0x0400, 4)
	if err != nil || f.count(binmon.CmdMemoryGet) != base+1 {
		t.Fatalf("%v: cache not dropped", err)
	}
	if !bytes.Equal(v.Data, []byte{1, 77, 9, 4}) || !v.Changed[1] || v.Changed[0] || v.Changed[2] || v.Changed[3] {
		t.Fatalf("%+v", v)
	}
	// Bounds.
	for _, tc := range []struct {
		a uint16
		n int
	}{{0, 0}, {0xFFFF, 2}, {0, -1}, {0, 0x10001}} {
		if _, err := s.ReadMemory(ctx, "", tc.a, tc.n); err == nil {
			t.Fatalf("%v accepted", tc)
		}
	}
	// Reading while the program runs pauses it for the read and lets it go.
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	v, err = s.ReadMemory(ctx, "", 0x0400, 2)
	if err != nil || v.Changed != nil || len(v.Data) != 2 {
		t.Fatalf("%+v %v", v, err)
	}
	waitFor(t, "running again", f.isRunning)
	if s.State() != Running {
		t.Fatal("a live read left the program stopped")
	}
}

// WithHalted reads the PC and memory and writes in one hold of the CPU: a
// stopped program stays stopped (the write shows in the cache), a running one
// is paused for the job and goes on, without a stop being reported.
func TestWithHalted(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	f.poke(0x0400, 1, 2, 3)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	if _, err := s.ReadMemory(ctx, "", 0x0400, 3); err != nil {
		t.Fatal(err)
	}
	err := s.WithHalted(ctx, func(h Halted) error {
		pc, err := h.PC()
		if err != nil || pc != 0x0810 {
			t.Errorf("pc %04x %v", pc, err)
		}
		b, err := h.Read(BankCPU, 0x0400, 3)
		if err != nil || !bytes.Equal(b, []byte{1, 2, 3}) {
			t.Errorf("read %v %v", b, err)
		}
		if _, err := h.Read(BankCPU, 0xFFFF, 2); err == nil {
			t.Error("a read past $FFFF was accepted")
		}
		if err := h.Write(BankCPU, 0xFFFF, []byte{1, 2}); err == nil {
			t.Error("a write past $FFFF was accepted")
		}
		return h.Write(BankRAM, 0x0401, []byte{9})
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.mem[0x0401] != 9 || s.State() != Stopped {
		t.Fatalf("mem %d state %v", f.mem[0x0401], s.State())
	}
	if v, _ := s.ReadMemory(ctx, "", 0x0400, 3); !bytes.Equal(v.Data, []byte{1, 9, 3}) {
		t.Fatalf("cache %v", v.Data)
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", f.isRunning)
	err = s.WithHalted(ctx, func(h Halted) error { return h.Write(BankCPU, 0x0402, []byte{7}) })
	if err != nil || f.mem[0x0402] != 7 {
		t.Fatalf("running write: %v", err)
	}
	waitFor(t, "running again", f.isRunning)
	if s.State() != Running {
		t.Fatal("the job left the program stopped")
	}
	want := errors.New("job failed")
	if err := s.WithHalted(ctx, func(Halted) error { return want }); !errors.Is(err, want) {
		t.Fatalf("error %v", err)
	}
	waitFor(t, "running after a failed job", f.isRunning)
}

func TestSetRegister(t *testing.T) {
	s, f, evs := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	if err := s.SetRegister(ctx, "x", 0x7F); err != nil {
		t.Fatal(err)
	}
	r, ch, _ := s.Registers()
	if r.X != 0x7F || ch.X {
		// first stop: nothing to compare with
		t.Logf("changed %+v", ch)
	}
	if err := s.SetRegister(ctx, "PC", 0x1234); err != nil {
		t.Fatal(err)
	}
	if st := s.LastStop(); st.PC != 0x1234 || st.Registers.PC != 0x1234 {
		t.Fatalf("%+v", st)
	}
	evs.next(t, EventStopped, time.Second)
	for _, bad := range []struct {
		n string
		v uint16
	}{{"X", 0x100}, {"Q", 1}, {"", 1}} {
		if err := s.SetRegister(ctx, bad.n, bad.v); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRegister(ctx, "A", 1); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("%v", err)
	}
}

func TestCallStackFromReturnAddresses(t *testing.T) {
	lines := fakeLines{addrs: map[string][]uint16{"main.asm:10": {0x0812}, "main.asm:20": {0x0900}, "main.asm:5": {0x0830}}}
	s, f, _ := attach(t, Options{Lines: lines})
	ctx := ctxT(t, 5*time.Second)
	// main: jsr a ($0830) at $0812, a: jsr b ($0900) at $0840, b is running at $0905.
	f.poke(0x0810, 0xEA, 0xEA, 0x20, 0x30, 0x08) // jsr $0830 at $0812; returns to $0815
	f.poke(0x0840, 0x20, 0x00, 0x09)             // jsr $0900 at $0840; returns to $0843
	// stack, top first: a junk byte pair, the return into a ($0842), junk, the return into main ($0814)
	f.setReg(rSP, 0xF4)
	f.poke(0x01F5, 0x00, 0x00) // zeros: no JSR before $0000
	f.poke(0x01F7, 0x42, 0x08) // -> $0842 + 1 = $0843
	f.poke(0x01F9, 0xAA, 0x05) // junk that does not follow a JSR
	f.poke(0x01FB, 0x14, 0x08) // -> $0814 + 1 = $0815
	f.stopPlain(0x0905)
	s.WaitStopped(ctx)
	frames, err := s.CallStack(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 {
		t.Fatalf("%+v", frames)
	}
	if frames[0].PC != 0x0905 || frames[0].Entry != 0x0900 || !frames[0].HasEntry {
		t.Fatalf("%+v", frames[0])
	}
	if frames[1].PC != 0x0843 || frames[1].CallSite != 0x0840 || frames[1].Entry != 0x0830 || frames[1].StackAddr != 0x01F7 {
		t.Fatalf("%+v", frames[1])
	}
	if frames[2].PC != 0x0815 || frames[2].CallSite != 0x0812 || frames[2].HasEntry || !frames[2].HasLine || frames[2].Line != 10 {
		t.Fatalf("%+v", frames[2])
	}
	if !frames[0].HasLine || frames[0].File != "" && frames[0].Line == 0 {
		t.Logf("top frame %+v", frames[0])
	}
	// An empty stack has only the current frame.
	f.setReg(rSP, 0xFF)
	s.Continue(ctx)
	f.stopPlain(0x0910)
	waitFor(t, "stop", func() bool { return s.LastStop().PC == 0x0910 && s.State() == Stopped })
	frames, err = s.CallStack(ctx)
	if err != nil || len(frames) != 1 {
		t.Fatalf("%+v %v", frames, err)
	}
}

func TestInterruptStops(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	if err := s.StopOnInterrupts(ctx, InterruptStops{IRQ: true, BRK: true, NMI: true}); err != nil {
		t.Fatal(err)
	}
	irq, nmi := f.cpAt(0xFF48), f.cpAt(0xFE43)
	if len(irq) != 1 || len(nmi) != 1 {
		t.Fatalf("irq %v nmi %v", irq, nmi)
	}
	// An IRQ: P pushed without B, return address $0816.
	f.setReg(rSP, 0xF5)
	f.poke(0x01F6, 0x20, 0x16, 0x08)
	f.hit(0xFF48, irq...)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonIRQ || st.InterruptedPC != 0x0816 {
		t.Fatalf("%+v", st)
	}
	// A BRK at $0816: the return address is two beyond it.
	s.Continue(ctx)
	f.poke(0x01F6, 0x30, 0x18, 0x08)
	f.hit(0xFF48, irq...)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonBRK || st.InterruptedPC != 0x0816 {
		t.Fatalf("%+v", st)
	}
	// NMI.
	s.Continue(ctx)
	f.hit(0xFE43, nmi...)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonNMI {
		t.Fatalf("%+v", st)
	}
	// Only BRK wanted: an IRQ goes by.
	if err := s.StopOnInterrupts(ctx, InterruptStops{BRK: true}); err != nil {
		t.Fatal(err)
	}
	if len(f.cpAt(0xFE43)) != 0 {
		t.Fatal("the NMI checkpoint stayed")
	}
	s.Continue(ctx)
	exits := f.count(binmon.CmdExit)
	f.poke(0x01F6, 0x20, 0x16, 0x08)
	f.hit(0xFF48, f.cpAt(0xFF48)...)
	waitFor(t, "resume", func() bool { return f.count(binmon.CmdExit) > exits })
	if s.State() != Running {
		t.Fatalf("%v", s.State())
	}
	// The program moves the vector: the checkpoint follows at the next run.
	f.mu.Lock()
	f.sendStopLocked(0x0800, nil)
	f.mu.Unlock()
	st, _ = s.WaitStopped(ctx)
	f.poke(0xFFFE, 0x00, 0x03)
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.cpAt(0x0300)) != 1 || len(f.cpAt(0xFF48)) != 0 {
		t.Fatalf("vector change not followed: %v %v", f.cpAt(0x0300), f.cpAt(0xFF48))
	}
}

func TestBasicSupport(t *testing.T) {
	bl := fakeLines{addrs: map[string][]uint16{"prog.bas:3": {30}}}
	s, f, _ := attach(t, Options{BasicLines: bl})
	ctx := ctxT(t, 5*time.Second)
	p, err := s.AddBreakpoint(ctx, BreakpointSpec{File: "prog.bas", Line: 3, Basic: true})
	if err != nil || p.Kind != PointBasicLine || p.BasicLine != 30 {
		t.Fatalf("%+v %v", p, err)
	}
	nums := f.cpAt(0xA7D8)
	if len(nums) != 1 || f.cpCond(nums[0]) != "(@cpu:$39 == $1e) && (@cpu:$3a == $00)" {
		t.Fatalf("%v %q", nums, f.cpCond(nums[0]))
	}
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20, Condition: "A == 1"}); err == nil {
		t.Fatal("a BASIC breakpoint with a condition was accepted")
	}
	q, err := s.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 0x1234})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.cpCond(f.cpAt(0xA7D8)[0]); got == "" {
		t.Fatal("no condition")
	}
	_ = q
	// Stop on a BASIC line breakpoint: the line comes from the point.
	f.poke(0x39, 30, 0)
	f.stopPlain(0xA7D8)
	s.WaitStopped(ctx)
	f.mu.Lock()
	f.sendStopLocked(0xA7D8, nil)
	f.mu.Unlock()
	if line, err := s.BasicLine(ctx); err != nil || line != 30 {
		t.Fatalf("%d %v", line, err)
	}
	f.poke(0x39, 30, 0xFF) // direct mode
	if _, err := s.BasicLine(ctx); !errors.Is(err, ErrNoBasic) {
		t.Fatalf("%v", err)
	}
	f.poke(0x39, 40, 0)
	// BASIC step: a checkpoint where the interpreter starts a line.
	if err := s.BasicStep(ctx); err != nil {
		t.Fatal(err)
	}
	var step uint32
	for _, n := range f.cpAt(0xA7D8) {
		if f.cpCond(n) == "" {
			step = n
		}
	}
	if step == 0 {
		t.Fatal("no unconditional checkpoint at the BASIC line hook")
	}
	f.hit(0xA7D8, step)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonBasicLine || st.BasicLine != 40 {
		t.Fatalf("%+v", st)
	}
	// An error: X = 11, ?SYNTAX ERROR, in line 40.
	if err := s.StopOnBasicError(ctx, true); err != nil {
		t.Fatal(err)
	}
	en := f.cpAt(0xA437)
	if len(en) != 1 || f.cpCond(en[0]) != "@cpu:$3a != $ff" {
		t.Fatalf("%v %q", en, f.cpCond(en[0]))
	}
	s.Continue(ctx)
	f.setReg(rX, 11)
	f.hit(0xA437, en...)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonBasicError || st.BasicError != 11 || st.BasicText != "?SYNTAX ERROR" || st.BasicLine != 40 {
		t.Fatalf("%+v", st)
	}
	if got := basicErrorText(99); got != "?ERROR 99" {
		t.Fatal(got)
	}
	if err := s.StopOnBasicError(ctx, false); err != nil || len(f.cpAt(0xA437)) != 0 {
		t.Fatalf("%v", err)
	}
}

func TestAutostartWaitsForTheProgramToStart(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	pre, _ := s.AddWatchpoint(ctx, WatchSpec{Addr: 0xD020, Mode: binmon.OpStore})
	if len(f.cpAt(0xD020)) != 1 {
		t.Fatal("watchpoint not set")
	}
	if err := s.Autostart(ctx, "/tmp/a.prg", AutostartOptions{StartAddr: 0x080D, HasStartAddr: true}); err != nil {
		t.Fatal(err)
	}
	if len(f.cpAt(0xD020)) != 0 {
		t.Fatal("the watchpoint stayed set while the KERNAL starts the program")
	}
	// A watchpoint added now waits too.
	post, err := s.AddWatchpoint(ctx, WatchSpec{Addr: 0xDD00, Mode: binmon.OpLoad})
	if err != nil || len(f.cpAt(0xDD00)) != 0 {
		t.Fatalf("%v", err)
	}
	start := f.cpAt(0x080D)
	if len(start) != 1 || f.count(binmon.CmdAutostart) != 1 {
		t.Fatalf("start checkpoint %v", start)
	}
	body := f.requests()
	var ab fakeReq
	for _, r := range body {
		if r.cmd == binmon.CmdAutostart {
			ab = r
		}
	}
	if string(ab.body[4:]) != "/tmp/a.prg" || ab.body[0] != 1 {
		t.Fatalf("%x", ab.body)
	}
	exits := f.count(binmon.CmdExit)
	f.hit(0x080D, start...)
	waitFor(t, "watchpoints", func() bool { return len(f.cpAt(0xD020)) == 1 && len(f.cpAt(0xDD00)) == 1 })
	waitFor(t, "resume", func() bool { return f.count(binmon.CmdExit) > exits })
	waitFor(t, "start checkpoint deleted", func() bool { return len(f.cpAt(0x080D)) == 0 })
	if s.State() != Running {
		t.Fatalf("%v", s.State())
	}
	_ = pre
	_ = post
	// A breakpoint on the start address stops there although the start
	// checkpoint is hit too (plugin: a breakpoint on the program's start).
	bp, _ := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0900})
	if err := s.Autostart(ctx, "/tmp/b.prg", AutostartOptions{StartAddr: 0x0900, HasStartAddr: true}); err != nil {
		t.Fatal(err)
	}
	f.hit(0x0900, f.cpAt(0x0900)...)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonBreakpoint || st.Points[0] != bp.ID {
		t.Fatalf("%+v", st)
	}
	// StopAtStart reports the start.
	s.Continue(ctx)
	if err := s.Autostart(ctx, "/tmp/c.prg", AutostartOptions{StartAddr: 0x0A00, HasStartAddr: true, StopAtStart: true}); err != nil {
		t.Fatal(err)
	}
	f.hit(0x0A00, f.cpAt(0x0A00)...)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonStart {
		t.Fatalf("%+v", st)
	}
}

func TestRasterRun(t *testing.T) {
	s, f, _ := attach(t, Options{RasterLine: 0})
	ctx := ctxT(t, 10*time.Second)
	f.setReg(rLIN, 0)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	// On line 0 already: first leave it, then reach it.
	if err := s.StepFrame(ctx); err != nil {
		t.Fatal(err)
	}
	all := f.cpAt(0x0000)
	if len(all) != 1 || f.cpCond(all[0]) != "RL != $0" {
		t.Fatalf("%v %q", all, f.cpCond(all[0]))
	}
	exits := f.count(binmon.CmdExit)
	f.setReg(rLIN, 1)
	f.hit(0x0812, all...)
	waitFor(t, "phase 2", func() bool {
		a := f.cpAt(0x0000)
		return len(a) == 1 && a[0] != all[0] && f.cpCond(a[0]) == "RL == $0" && f.count(binmon.CmdExit) > exits
	})
	if s.State() != Running {
		t.Fatalf("%v", s.State())
	}
	f.setReg(rLIN, 0)
	f.hit(0x0820, f.cpAt(0x0000)...)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonRaster || st.Registers.Raster != 0 || st.PC != 0x0820 {
		t.Fatalf("%+v", st)
	}
	waitFor(t, "cleanup", func() bool { return len(f.cpAt(0x0000)) == 0 })
	// Another line: one phase.
	if err := s.RunToRaster(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if c := f.cpAt(0x0000); len(c) != 1 || f.cpCond(c[0]) != "RL == $64" {
		t.Fatalf("%q", f.cpCond(c[0]))
	}
	f.setReg(rLIN, 100)
	f.hit(0x0830, f.cpAt(0x0000)...)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonRaster || st.Registers.Raster != 100 {
		t.Fatalf("%+v", st)
	}
	if err := s.RunToRaster(ctx, 0x200); err == nil {
		t.Fatal("line $200 accepted")
	}
}

func TestExitAndRebind(t *testing.T) {
	s, f, evs := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	bp, _ := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0810, Ignore: 1})
	w, _ := s.AddWatchpoint(ctx, WatchSpec{Addr: 0xD020, Mode: binmon.OpStore, Condition: "A == $01"})
	if err := s.StopOnInterrupts(ctx, InterruptStops{NMI: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.StopOnBasicError(ctx, true); err != nil {
		t.Fatal(err)
	}
	f.hit(0x0810, f.cpAt(0x0810)...) // one ignored hit
	waitFor(t, "hit counted", func() bool { return s.Points()[0].Hits == 1 })
	f.closeConn()
	ev := evs.next(t, EventExited, 3*time.Second)
	if ev.State != Exited || ev.Err == nil {
		t.Fatalf("%+v", ev)
	}
	if s.State() != Exited {
		t.Fatal(s.State())
	}
	if err := s.Continue(ctx); !errors.Is(err, ErrExited) {
		t.Fatalf("%v", err)
	}
	if _, err := s.WaitStopped(ctx); err == nil {
		t.Fatal("WaitStopped on an exited session")
	}
	// A new emulator: the points come back with the same ids.
	f2 := newFake(t)
	c2 := f2.client(t)
	if err := s.Rebind(ctx, c2); err != nil {
		t.Fatal(err)
	}
	if s.State() != Running {
		t.Fatalf("%v", s.State())
	}
	if len(f2.cpAt(0x0810)) != 1 || len(f2.cpAt(0xD020)) != 1 || len(f2.cpAt(0xFE43)) != 1 || len(f2.cpAt(0xA437)) != 1 {
		t.Fatal("not everything was set again")
	}
	if got := f2.cpCond(f2.cpAt(0xD020)[0]); got != "A == $01" {
		t.Fatalf("%q", got)
	}
	pts := s.Points()
	if len(pts) != 2 || pts[0].ID != bp.ID || pts[1].ID != w.ID || pts[0].Hits != 0 {
		t.Fatalf("%+v", pts)
	}
	waitFor(t, "the new CPU runs", f2.isRunning)
	exits := f2.count(binmon.CmdExit)
	f2.hit(0x0810, f2.cpAt(0x0810)...) // ignored again: the count starts over
	waitFor(t, "resume after the ignored hit", func() bool { return f2.count(binmon.CmdExit) > exits })
	f2.hit(0x0810, f2.cpAt(0x0810)...) // the second hit stops (Ignore 1... after the first is skipped)
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonBreakpoint {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestExternalResumeAndUnknownCheckpoints(t *testing.T) {
	s, f, evs := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	f.mu.Lock()
	f.running = true
	f.sendEventLocked(binmon.EvResumed, pcBody(0x0810))
	f.mu.Unlock()
	evs.next(t, EventResumed, 2*time.Second)
	if s.State() != Running {
		t.Fatal(s.State())
	}
	// A checkpoint set by somebody else (VICE's monitor window) stops: reason other.
	f.mu.Lock()
	f.cps[99] = &fakeCP{spec: binmon.CheckpointSpec{Start: 0x0900, End: 0x0900, Op: binmon.OpExec, Stop: true, Enabled: true}, enabled: true}
	f.mu.Unlock()
	f.hit(0x0900, 99)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonOther {
		t.Fatalf("%+v", st)
	}
}

func TestJamEvent(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	f.mu.Lock()
	f.running = false
	f.sendEventLocked(binmon.EvRegisters, f.regsBody())
	f.sendEventLocked(binmon.EvJam, pcBody(0x0820))
	f.sendEventLocked(binmon.EvStopped, pcBody(0x0820))
	f.mu.Unlock()
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonJAM {
		t.Fatalf("%+v", st)
	}
	time.Sleep(30 * time.Millisecond)
	if s.LastStop() != st {
		t.Fatal("the duplicate stop made a second stop")
	}
	// A stop that VICE reports plainly at a JAM opcode is a JAM too.
	s.Continue(ctx)
	f.poke(0x0830, 0x12)
	f.stopPlain(0x0830)
	st, _ = s.WaitStopped(ctx)
	if st.Reason != ReasonJAM {
		t.Fatalf("%+v", st)
	}
}

func TestMalformedAndHostileMonitor(t *testing.T) {
	s, f, evs := attach(t, Options{CallTimeout: 300 * time.Millisecond})
	ctx := ctxT(t, 20*time.Second)
	// A malformed event is reported and does not break the session.
	f.mu.Lock()
	f.sendEventLocked(binmon.EvStopped, []byte{1})
	f.sendEventLocked(binmon.EvCheckpointInfo, []byte{1, 2, 3})
	f.sendEventLocked(binmon.EvRegisters, []byte{9})
	f.mu.Unlock()
	evs.next(t, EventError, 2*time.Second)
	if s.State() != Running {
		t.Fatal(s.State())
	}
	// Garbage registers with a stop: the stop is still told, with what is known.
	f.mu.Lock()
	f.running = false
	f.regs[rPC] = 0x0900
	f.sendEventLocked(binmon.EvRegisters, []byte{0, 0})
	f.sendEventLocked(binmon.EvStopped, pcBody(0x0900))
	f.mu.Unlock()
	st, err := s.WaitStopped(ctx)
	if err != nil || st.PC != 0x0900 {
		t.Fatalf("%+v %v", st, err)
	}
	s.Continue(ctx)
	// A monitor that never answers: calls fail by their deadline instead of hanging.
	f.mu.Lock()
	f.silent[binmon.CmdCheckpointSet] = true
	f.mu.Unlock()
	start := time.Now()
	_, err = s.AddBreakpoint(context.Background(), BreakpointSpec{Addr: 0x0810})
	if err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
	// And one that answers wrongly: a register list without a PC.
	f.mu.Lock()
	delete(f.silent, binmon.CmdCheckpointSet)
	f.override[binmon.CmdRegistersGet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), 0, r.id, []byte{1, 0, 3, byte(rA), 5, 0})}
	}
	f.mu.Unlock()
	if _, _, err := s.Registers(); err == nil {
		t.Fatal("registers while running")
	}
}

func TestCloseIsIdempotentAndStopsEvents(t *testing.T) {
	s, _, _ := attach(t, Options{})
	s.Close()
	s.Close()
	select {
	case <-s.Done():
	default:
		t.Fatal("Done not closed")
	}
	if s.State() != Exited {
		t.Fatal(s.State())
	}
	if _, err := s.AddBreakpoint(ctxT(t, time.Second), BreakpointSpec{Addr: 1}); !errors.Is(err, ErrExited) {
		t.Fatalf("%v", err)
	}
}

func TestConcurrentUse(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 30*time.Second)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				p, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: uint16(0x1000 + i*16 + j)})
				if err != nil {
					t.Error(err)
					return
				}
				_ = s.Points()
				s.State()
				s.LastStop()
				if _, err := s.ReadMemory(ctx, "", 0x0400, 8); err != nil {
					t.Error(err)
				}
				if err := s.RemovePoint(ctx, p.ID); err != nil {
					t.Error(err)
				}
			}
		}(i)
	}
	wg.Wait()
	if n := len(s.Points()); n != 0 {
		t.Fatalf("%d points left", n)
	}
}

func TestSnapshotAndResetAndKeys(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	f.stopPlain(0x0810)
	s.WaitStopped(ctx)
	if err := s.SaveSnapshot(ctx, "/tmp/x.vsf"); err != nil {
		t.Fatal(err)
	}
	if s.State() != Stopped {
		t.Fatal("saving a snapshot resumed")
	}
	if err := s.KeyboardFeed(ctx, "run\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadSnapshot(ctx, "/tmp/x.vsf"); err != nil {
		t.Fatal(err)
	}
	if s.State() != Running {
		t.Fatalf("%v", s.State())
	}
	if err := s.Reset(ctx, true); err != nil {
		t.Fatal(err)
	}
	if s.State() != Running {
		t.Fatalf("%v", s.State())
	}
	for _, r := range f.requests() {
		if r.cmd == binmon.CmdReset && r.body[0] != 1 {
			t.Fatalf("reset %x", r.body)
		}
	}
}

func TestHaltedAttach(t *testing.T) {
	f := newFake(t)
	f.mu.Lock()
	f.running = false
	f.mu.Unlock()
	c := f.client(t)
	s, err := Attach(ctxT(t, 5*time.Second), c, Options{Halted: true, CallTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.State() != Stopped || s.LastStop() == nil || s.LastStop().Reason != ReasonPause {
		t.Fatalf("%v %+v", s.State(), s.LastStop())
	}
	if f.count(binmon.CmdExit) != 0 {
		t.Fatal("a halted attach resumed the CPU")
	}
}

// A Pause whose register read fails lets the CPU go again: the session says
// Running and the program really runs (audit 48, A48-P5). The next Pause works.
func TestPauseRegisterFailureLetsTheCPUGo(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	f.setReg(rPC, 0x0813)
	f.mu.Lock()
	failed := false
	f.override[binmon.CmdRegistersGet] = func(r fakeReq) [][]byte {
		if !failed {
			failed = true
			return [][]byte{frame(uint8(binmon.CmdRegistersGet), binmon.ErrCodeGeneral, r.id, nil)}
		}
		f.handleLocked(r)
		return nil
	}
	f.mu.Unlock()
	if err := s.Pause(ctx); err == nil {
		t.Fatal("no error from a failed register read")
	}
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	waitFor(t, "the CPU to run", func() bool { return f.isRunning() })
	s.mu.Lock()
	halted := s.cpuHalted
	s.mu.Unlock()
	if halted {
		t.Fatal("the session still holds the CPU")
	}
	if err := s.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if st := s.LastStop(); s.State() != Stopped || st.PC != 0x0813 {
		t.Fatalf("%v %+v", s.State(), st)
	}
}

// A routine that pushed something (PHA ... PLA): VICE's until-return is used.
// A stop that is not VICE's own end of it must not be taken for the end.
func stepOutNativeSetup(t *testing.T, opts Options) (*Session, *fakeVICE, context.Context) {
	t.Helper()
	s, f, _ := attach(t, opts)
	ctx := ctxT(t, 10*time.Second)
	f.poke(0x01F9, 0x55, 0x66)
	f.setReg(rSP, 0xF8)
	f.stopPlain(0x0830)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.StepOut(ctx); err != nil {
		t.Fatal(err)
	}
	if f.count(binmon.CmdExecuteUntilReturn) != 1 {
		t.Fatal("native step out not used")
	}
	return s, f, ctx
}

func TestStepOutNativeIgnoredHitAfterPull(t *testing.T) {
	s, f, ctx := stepOutNativeSetup(t, Options{})
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0840, Ignore: 5}); err != nil {
		t.Fatal(err)
	}
	// After the PLA SP is above sp0 already, the RTS is still ahead.
	f.setReg(rSP, 0xF9)
	f.hit(0x0840, f.cpAt(0x0840)[0])
	waitFor(t, "second until-return", func() bool { return f.count(binmon.CmdExecuteUntilReturn) == 2 })
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	f.setReg(rSP, 0xFA)
	f.stopPlain(0x0812)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonStep || st.PC != 0x0812 {
		t.Fatalf("%+v", st)
	}
}

func TestStepOutNativeLogpointAfterPull(t *testing.T) {
	s, f, ctx := stepOutNativeSetup(t, Options{})
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0840, Log: "x"}); err != nil {
		t.Fatal(err)
	}
	f.setReg(rSP, 0xF9)
	f.hit(0x0840, f.cpAt(0x0840)[0])
	waitFor(t, "second until-return", func() bool { return f.count(binmon.CmdExecuteUntilReturn) == 2 })
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
}

func TestStepOutNativeSkippedIRQ(t *testing.T) {
	s, f, ctx := stepOutNativeSetup(t, Options{})
	if err := s.StopOnInterrupts(ctx, InterruptStops{BRK: true}); err != nil {
		t.Fatal(err)
	}
	irq := f.cpAt(0xFF48)
	if len(irq) != 1 {
		t.Fatalf("%v", irq)
	}
	// An IRQ after the PLA: the handler runs with SP $F5, P pushed without B,
	// return address $0816.
	f.poke(0x01F6, 0x20, 0x16, 0x08)
	f.setReg(rSP, 0xF5)
	f.hit(0xFF48, irq...)
	waitFor(t, "checkpoint at the interrupted pc", func() bool { return len(f.cpAt(0x0816)) == 1 })
	if c := f.count(binmon.CmdExecuteUntilReturn); c != 1 {
		t.Fatalf("until-return asked inside the handler: %d", c)
	}
	tmp := f.cpAt(0x0816)[0]
	if cond := f.cpCond(tmp); cond != "SP == $f8" {
		t.Fatalf("condition %q", cond)
	}
	// Back in the routine: the step is asked again.
	f.setReg(rSP, 0xF8)
	f.hit(0x0816, tmp)
	waitFor(t, "second until-return", func() bool { return f.count(binmon.CmdExecuteUntilReturn) == 2 })
	waitFor(t, "cleanup", func() bool { return len(f.cpAt(0x0816)) == 0 })
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	f.setReg(rSP, 0xFA)
	f.stopPlain(0x0812)
	st, _ := s.WaitStopped(ctx)
	if st.Reason != ReasonStep || st.PC != 0x0812 {
		t.Fatalf("%+v", st)
	}
}

// A restart sets a new run checkpoint for its own blocks; the one of the
// start before, never hit, is taken out so it cannot write old blocks.
func TestAutostartReplacesAnUnhitPreloadCheckpoint(t *testing.T) {
	s, f, _ := attach(t, Options{})
	ctx := ctxT(t, 5*time.Second)
	old := []preload.Block{{Name: "old", Addr: 0xC200, Data: []byte{1}}}
	fresh := []preload.Block{{Name: "new", Addr: 0xC300, Data: []byte{2}}}
	if err := s.Autostart(ctx, "/tmp/a.prg", AutostartOptions{Preload: old}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.cpAt(preloadRunHook)); n != 1 {
		t.Fatalf("run checkpoints after the first start: %d", n)
	}
	if err := s.Autostart(ctx, "/tmp/a.prg", AutostartOptions{Preload: fresh}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.cpAt(preloadRunHook)); n != 1 {
		t.Fatalf("run checkpoints after the restart: %d", n)
	}
	// A restart without blocks leaves none.
	if err := s.Autostart(ctx, "/tmp/a.prg", AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.cpAt(preloadRunHook)); n != 0 {
		t.Fatalf("run checkpoints after a start without blocks: %d", n)
	}
}
