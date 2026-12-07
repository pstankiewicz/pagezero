package debugger

// Ported from tests/c64_asm/test_cstep.py of the C64 Studio plugin (MIT; see
// THIRD_PARTY_NOTICES.md): stepping by lines on a fake 6502 (JSR, RTS, JMP and
// plain instructions with a hardware stack), then the same on the fake VICE.
// The program and the line table are the plugin's.

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

type fakeOp struct {
	kind   string // "op", "jsr", "rts", "jmp"
	arg    uint16
	length uint16
}

var cstepProgram = map[uint16]fakeOp{
	0x100: {"op", 0, 3}, 0x103: {"jsr", 0x500, 0}, 0x106: {"rts", 0, 0},
	0x200: {"op", 0, 1}, 0x201: {"op", 0, 2}, 0x203: {"jsr", 0x100, 0}, 0x206: {"op", 0, 3},
	0x209: {"op", 0, 1}, 0x20A: {"jmp", 0x209, 0}, 0x20D: {"jsr", 0x600, 0},
	0x500: {"op", 0, 2}, 0x502: {"op", 0, 2}, 0x504: {"rts", 0, 0},
	0x600: {"jmp", 0x600, 0},
}

// cstepTable: f() at $0100: line 0 a plain instruction, line 1 calls the
// library at $0500, line 2 RTS. main() at $0200: line 3 two instructions, line
// 4 calls f, line 5, line 6 a one-line loop, line 7 calls a routine that never
// returns.
func cstepTable() *LineTable {
	return NewLineTable(
		[]LineSpan{
			{0x100, 0x103, 0}, {0x103, 0x106, 1}, {0x106, 0x107, 2},
			{0x200, 0x203, 3}, {0x203, 0x206, 4}, {0x206, 0x209, 5}, {0x209, 0x20D, 6},
			{0x20D, 0x210, 7},
		},
		cstepStarts,
		[]FuncSpan{{0x100, 0x107}, {0x200, 0x210}},
	)
}

var cstepStarts = []uint16{0x100, 0x103, 0x106, 0x200, 0x203, 0x206, 0x209, 0x20D}

// fakeCPU has only what stepping looks at. hold: the first step stays in place
// (VICE on a breakpoint's address).
type fakeCPU struct {
	pc          uint16
	sp          uint8
	stack       []uint16
	hold        bool
	breakpoints map[uint16]bool
}

func (f *fakeCPU) Regs() (uint16, uint8) { return f.pc, f.sp }

func (f *fakeCPU) Read(addr uint16, n int) []byte {
	op, ok := cstepProgram[addr]
	if !ok {
		op = fakeOp{"op", 0, 1}
	}
	if op.kind == "jsr" {
		return []byte{0x20, byte(op.arg), byte(op.arg >> 8)}[:n]
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = 0xEA
	}
	return out
}

func (f *fakeCPU) one() {
	op := cstepProgram[f.pc]
	switch op.kind {
	case "op":
		f.pc += op.length
	case "jsr":
		f.stack = append(f.stack, f.pc+3)
		f.sp -= 2
		f.pc = op.arg
	case "rts":
		f.pc = f.stack[len(f.stack)-1]
		f.stack = f.stack[:len(f.stack)-1]
		f.sp += 2
	default:
		f.pc = op.arg
	}
}

func (f *fakeCPU) Advance(over bool) bool {
	if f.hold {
		f.hold = false
		return true
	}
	if over && cstepProgram[f.pc].kind == "jsr" {
		depth := len(f.stack)
		f.one()
		for range 1000 { // VICE's "next": until the JSR returns, or a breakpoint
			if len(f.stack) <= depth || f.breakpoints[f.pc] {
				return true
			}
			f.one()
		}
		return false
	}
	f.one()
	return true
}

func stepOn(f *fakeCPU, mode StepMode, bps map[uint16]bool, max int) StepResult {
	r, err := Step(f, cstepTable(), mode, bps, max)
	if err != nil {
		panic(err)
	}
	return r
}

func TestCStepOverRunsACall(t *testing.T) {
	if r := stepOn(&fakeCPU{pc: 0x203, sp: 0xF0}, StepOver, nil, MaxLineSteps); r != (StepResult{StepStopped, 0x206, 1}) {
		t.Fatalf("%+v", r)
	}
	if r := stepOn(&fakeCPU{pc: 0x200, sp: 0xF0}, StepOver, nil, MaxLineSteps); r != (StepResult{StepStopped, 0x203, 2}) { // a line of two instructions
		t.Fatalf("%+v", r)
	}
}

func TestCStepIntoFollowsACallToCButNotTheLibrary(t *testing.T) {
	f := &fakeCPU{pc: 0x203, sp: 0xF0}
	if r := stepOn(f, StepInto, nil, MaxLineSteps); r.PC != 0x100 || f.sp != 0xEE {
		t.Fatalf("%+v sp %x", r, f.sp)
	}
	if r := stepOn(f, StepInto, nil, MaxLineSteps); r.PC != 0x103 {
		t.Fatalf("%+v", r)
	}
	if r := stepOn(f, StepInto, nil, MaxLineSteps); r.PC != 0x106 { // the library call ran as one step
		t.Fatalf("%+v", r)
	}
	if r := stepOn(f, StepInto, nil, MaxLineSteps); r.PC != 0x206 || f.sp != 0xF0 { // the RTS: back in main, the next line start
		t.Fatalf("%+v sp %x", r, f.sp)
	}
}

func TestCStepOutReturnsToTheCaller(t *testing.T) {
	f := &fakeCPU{pc: 0x103, sp: 0xEE, stack: []uint16{0x206}}
	if r := stepOn(f, StepOut, nil, MaxLineSteps); r != (StepResult{StepStopped, 0x206, 2}) || f.sp != 0xF0 {
		t.Fatalf("%+v sp %x", r, f.sp)
	}
	f = &fakeCPU{pc: 0x106, sp: 0xEE, stack: []uint16{0x206}} // over on the last line leaves the function
	if r := stepOn(f, StepOver, nil, MaxLineSteps); r.PC != 0x206 {
		t.Fatalf("%+v", r)
	}
}

func TestCStepABreakpointOnTheWayStopsTheStep(t *testing.T) {
	bps := map[uint16]bool{0x103: true}
	f := &fakeCPU{pc: 0x203, sp: 0xF0, breakpoints: bps}
	if r := stepOn(f, StepOver, bps, MaxLineSteps); r.PC != 0x103 {
		t.Fatalf("%+v", r)
	}
}

func TestCStepAOneLineLoopGoesRoundOnce(t *testing.T) {
	if r := stepOn(&fakeCPU{pc: 0x209, sp: 0xF0}, StepOver, nil, MaxLineSteps); r != (StepResult{StepStopped, 0x209, 2}) {
		t.Fatalf("%+v", r)
	}
}

func TestCStepTheFirstStepFromABreakpointMayStayInPlace(t *testing.T) {
	if r := stepOn(&fakeCPU{pc: 0x203, sp: 0xF0, hold: true}, StepOver, nil, MaxLineSteps); r != (StepResult{StepStopped, 0x206, 2}) {
		t.Fatalf("%+v", r)
	}
}

func TestCStepACallThatDoesNotReturnMeansRunning(t *testing.T) {
	if r := stepOn(&fakeCPU{pc: 0x20D, sp: 0xF0}, StepOver, nil, MaxLineSteps); r.Kind != StepRunning {
		t.Fatalf("%+v", r)
	}
	if r := stepOn(&fakeCPU{pc: 0x200, sp: 0xF0}, StepOver, nil, 1); r != (StepResult{StepRunning, 0x201, 1}) {
		t.Fatalf("%+v", r)
	}
}

func TestCStepCheckpointsForRunningOn(t *testing.T) {
	tab := cstepTable()
	want := slices.Clone(cstepStarts)
	slices.Sort(want)
	if got := tab.Checkpoints(StepOver, 0x203); !slices.Equal(got, want) {
		t.Fatalf("over: %x", got)
	}
	var outside []uint16
	for _, a := range want {
		if a >= 0x200 {
			outside = append(outside, a)
		}
	}
	if got := tab.Checkpoints(StepOut, 0x103); !slices.Equal(got, outside) {
		t.Fatalf("out: %x", got)
	}
	if f, ok := tab.FunctionAt(0x105); !ok || f != (FuncSpan{0x100, 0x107}) {
		t.Fatalf("%+v %v", f, ok)
	}
	if _, ok := tab.FunctionAt(0x400); ok {
		t.Fatal("a function at $0400")
	}
	if n, ok := tab.LineAt(0x20B); !ok || n != 6 {
		t.Fatalf("%d %v", n, ok)
	}
	if _, ok := tab.LineAt(0x300); ok {
		t.Fatal("a line at $0300")
	}
	_, err := Step(&fakeCPU{pc: 0x200}, tab, "sideways", nil, 10)
	if !errors.Is(err, ErrUnknownStep) || !strings.Contains(err.Error(), "unknown step") {
		t.Fatalf("%v", err)
	}
}

func TestLineTableSmallerRangeWinsAndLimits(t *testing.T) {
	tab := NewLineTable([]LineSpan{{0x100, 0x200, 1}, {0x120, 0x130, 2}, {0x140, 0x150, 3}, {0x140, 0x150, 4}}, nil, nil)
	for addr, want := range map[uint16]int{0x110: 1, 0x125: 2, 0x145: 3} {
		if n, ok := tab.LineAt(addr); !ok || n != want {
			t.Errorf("%x: %d %v, want %d", addr, n, ok, want)
		}
	}
	// Garbage is dropped, the table stays usable.
	tab = NewLineTable([]LineSpan{{5, 5, 1}, {0x20000, 0x20010, 1}, {0xFFF0, 0x20000, 9}, {1, 2, -1}}, []uint16{0xFFF0, 0xFFF0}, []FuncSpan{{9, 3}})
	if n, ok := tab.LineAt(0xFFFF); !ok || n != 9 {
		t.Fatalf("%d %v", n, ok)
	}
	if len(tab.Checkpoints(StepOver, 0)) != 1 {
		t.Fatal("duplicate starts kept")
	}
	if !NewLineTable(nil, nil, nil).Empty() {
		t.Fatal("empty table not empty")
	}
}

// ---- on the fake VICE ----

func lineSession(t *testing.T) (*Session, *fakeVICE, *events) {
	t.Helper()
	return attach(t, Options{LineTable: cstepTable()})
}

func lineStopAt(t *testing.T, s *Session, f *fakeVICE, pc uint16) *Stop {
	t.Helper()
	f.setReg(rSP, 0xF0)
	f.stopPlain(pc)
	waitFor(t, "a stop", func() bool { l := s.LastStop(); return s.State() == Stopped && l != nil && l.PC == pc })
	return s.LastStop()
}

func TestStepLineIsQuietUntilItStops(t *testing.T) {
	s, f, evs := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x200)
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	if !hasBody(f.requests()[len(f.requests())-1], []byte{1, 1, 0}) {
		t.Fatalf("not an over step: %x", f.requests()[len(f.requests())-1].body)
	}
	f.stopPlain(0x201) // the middle of a line: the session steps again, no stop is told
	waitFor(t, "the second step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 2 })
	f.stopPlain(0x203)
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonStep || st.PC != 0x203 {
		t.Fatalf("%+v %v", st, err)
	}
	time.Sleep(50 * time.Millisecond)
	var kinds []EventKind
	for len(evs.ch) > 0 {
		kinds = append(kinds, (<-evs.ch).Kind)
	}
	want := []EventKind{EventStopped, EventResumed, EventStopped} // the first stop, the step, its end
	if !slices.Equal(kinds, want) {
		t.Fatalf("events %v, want %v", kinds, want)
	}
}

func TestStepLineLetsTheProgramRun(t *testing.T) {
	old := lineStepLimit
	lineStepLimit = 1
	t.Cleanup(func() { lineStepLimit = old })
	s, f, _ := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x20D)
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	exits := f.count(binmon.CmdExit)
	f.stopPlain(0x20E) // not a line start, and the steps ran out
	// The program runs only after the temporary checkpoints are set and VICE
	// is told to go on; a hit before that cannot happen with a real VICE, and
	// the session has not noted the checkpoint numbers yet (the stop would be
	// taken for one nobody asked for).
	waitFor(t, "the resume", func() bool { return f.count(binmon.CmdExit) > exits })
	waitFor(t, "the checkpoints", func() bool {
		for _, a := range cstepStarts {
			if len(f.cpAt(a)) != 1 {
				return false
			}
		}
		return true
	})
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	f.hit(0x206, f.cpAt(0x206)[0])
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonStep || st.PC != 0x206 {
		t.Fatalf("%+v %v", st, err)
	}
	waitFor(t, "the temporary checkpoints to go", func() bool {
		for _, a := range cstepStarts {
			if len(f.cpAt(a)) != 0 {
				return false
			}
		}
		return true
	})
}

func TestStepLineABreakpointOnTheWayStops(t *testing.T) {
	s, f, _ := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x103}); err != nil {
		t.Fatal(err)
	}
	lineStopAt(t, s, f, 0x203)
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	f.stopPlain(0x103) // VICE's "next" ended inside the subroutine, on the breakpoint
	st, err := s.WaitStopped(ctx)
	if err != nil || st.PC != 0x103 {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestStepLineRejectsAnUnknownModeAndNeedsATable(t *testing.T) {
	s, f, _ := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x200)
	if err := s.StepLine(ctx, "sideways"); !errors.Is(err, ErrUnknownStep) {
		t.Fatalf("%v", err)
	}
	if f.count(binmon.CmdAdvanceInstructions) != 0 || s.State() != Stopped {
		t.Fatal("the program moved")
	}
	plain, pf, _ := attach(t, Options{})
	lineStopAt(t, plain, pf, 0x200)
	if err := plain.StepLine(ctx, StepOver); !errors.Is(err, ErrNoLines) || plain.CanStepLine() {
		t.Fatalf("%v", err)
	}
	if !s.CanStepLine() {
		t.Fatal("no line stepping on a line")
	}
	if err := s.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	lineStopAt(t, s, f, 0x300) // library code: no line
	if s.CanStepLine() {
		t.Fatal("line stepping off the lines")
	}
}

func TestStepLineIntoFollowsACallToAFunction(t *testing.T) {
	s, f, _ := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	f.poke(0x203, 0x20, 0x00, 0x01) // jsr $0100: a function of the table
	lineStopAt(t, s, f, 0x203)
	if err := s.StepLine(ctx, StepInto); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	if !hasBody(f.requests()[len(f.requests())-1], []byte{0, 1, 0}) {
		t.Fatalf("not an into step: %x", f.requests()[len(f.requests())-1].body)
	}
}

// TestReadVariables is test_state_reads_the_variables.
func TestReadVariables(t *testing.T) {
	s, f, _ := lineSession(t)
	f.poke(0x100, 0xEA, 0xEA)
	f.poke(0x203, 0x20, 0x00, 0x01)
	lineStopAt(t, s, f, 0x200)
	got, err := s.ReadVariables(ctxT(t, 10*time.Second), []VarSpec{{0x100, 2}, {0x203, 3}, {0x10, 9999}})
	if err != nil || len(got) != 3 {
		t.Fatalf("%v %v", got, err)
	}
	if string(got[0]) != "\xea\xea" || string(got[1]) != "\x20\x00\x01" {
		t.Fatalf("%x %x", got[0], got[1])
	}
	if len(got[2]) != MaxVariableBytes {
		t.Fatalf("%d bytes", len(got[2]))
	}
	many := make([]VarSpec, 100)
	for i := range many {
		many[i] = VarSpec{0x100, 1}
	}
	if got, _ := s.ReadVariables(ctxT(t, 10*time.Second), many); len(got) != MaxVariables {
		t.Fatalf("%d variables", len(got))
	}
}

// TestFormatValue is test_format_value.
func TestFormatValue(t *testing.T) {
	long20 := FormatValue(make([]byte, 20))
	for _, c := range []struct {
		in   []byte
		want string
	}{
		{[]byte{5}, "5 ($05)"},
		{[]byte{0xFF}, "255 ($FF), signed -1"},
		{[]byte{8, 0}, "8 ($0008)"},
		{[]byte{3, 0, 0, 0}, "03 00 00 00 (as a long: 3)"},
		{[]byte("HI\x00"), `48 49 00  "HI."`},
		{nil, ""},
		{[]byte{0xFE, 0xFF}, "65534 ($FFFE), signed -2"},
		{[]byte{0xFF, 0xFF, 0xFF, 0xFF}, "ff ff ff ff (as a long: -1)"},
	} {
		if got := FormatValue(c.in); got != c.want {
			t.Errorf("%x: %q, want %q", c.in, got, c.want)
		}
	}
	if got := strings.Count(long20, "00"); got != 16 {
		t.Errorf("%d bytes shown: %q", got, long20)
	}
	if got := FormatValueWords([]byte{0xFF}, "ze znakiem", "long"); got != "255 ($FF), ze znakiem -1" {
		t.Errorf("%q", got)
	}
}

// TestStepLineGoesOnAfterAPointIsEdited covers test_c_step_holds_the_backend
// and test_breakpoints_wait_for_a_c_step: a breakpoint added while a line step
// runs halts the CPU for a moment (the session's hold), and the step goes on
// afterwards, to the next line start, instead of the program running free.
func TestStepLineGoesOnAfterAPointIsEdited(t *testing.T) {
	s, f, evs := lineSession(t)
	ctx := ctxT(t, 10*time.Second)
	lineStopAt(t, s, f, 0x200)
	if err := s.StepLine(ctx, StepOver); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the step", func() bool { return f.count(binmon.CmdAdvanceInstructions) == 1 })
	done := make(chan error, 1)
	go func() {
		_, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x900})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the breakpoint was not set")
	}
	if len(f.cpAt(0x900)) != 1 {
		t.Fatal("no checkpoint for the breakpoint")
	}
	if s.State() != Running {
		t.Fatalf("state %v: the hold ended the step", s.State())
	}
	waitFor(t, "the line starts to be armed", func() bool {
		for _, a := range cstepStarts {
			if len(f.cpAt(a)) != 1 {
				return false
			}
		}
		return true
	})
	f.hit(0x203, f.cpAt(0x203)[0])
	st, err := s.WaitStopped(ctx)
	if err != nil || st.Reason != ReasonStep || st.PC != 0x203 {
		t.Fatalf("%+v %v", st, err)
	}
	waitFor(t, "the temporary checkpoints to go", func() bool { return len(f.cpAt(0x203)) == 0 && len(f.cpAt(0x100)) == 0 })
	if len(f.cpAt(0x900)) != 1 {
		t.Fatal("the breakpoint went with them")
	}
	time.Sleep(50 * time.Millisecond)
	for len(evs.ch) > 0 { // the hold is not a stop anyone sees
		if ev := <-evs.ch; ev.Kind == EventStopped && ev.Stop.PC != 0x200 && ev.Stop.PC != 0x203 {
			t.Fatalf("stop %+v", ev.Stop)
		}
	}
}
