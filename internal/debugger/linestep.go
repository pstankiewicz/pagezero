package debugger

// Stepping by source lines (C, Prog8 and any other language whose build gives
// a line map), on top of single 6502 steps. The algorithm follows
// c64_asm/dbg_backend/cstep.py of the C64 Studio plugin (MIT; see
// THIRD_PARTY_NOTICES.md).
//
// The line table has the address ranges of every line, the first address of
// each range (a line start) and the functions. A step runs instructions one at
// a time, a JSR as one step that runs the whole subroutine (VICE's "next"),
// except a step into a function of the table, until:
//
//   - over: the program is at a line start of another line (or back at the
//     start it began on after running something: a loop of one line goes round
//     once), with the stack pointer no deeper than at the start; or the
//     function returned (the stack pointer is higher) into a line;
//   - into: as over, but a JSR to a function of the table is followed; library
//     code (no lines) is run through;
//   - out: the current function returned into a line (the stack pointer is
//     higher than at the start).
//
// A user breakpoint reached on the way stops the step. After MaxLineSteps
// single steps (a long loop in one line, waiting for a key) the session sets
// temporary checkpoints on the line starts and lets the program run.

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"pagezero/internal/vice/binmon"
)

// MaxLineSteps is how many single steps a line step takes before the program
// is let run to the next line start.
const MaxLineSteps = 3000

// lineStepLimit is MaxLineSteps; the tests lower it.
var lineStepLimit = MaxLineSteps

// Limits of a line table; what is over them is ignored.
const (
	MaxLineSpans  = 1 << 17
	MaxLineStarts = 1 << 14 // also the most checkpoints one step sets
	MaxFuncSpans  = 1 << 14
	maxPaint      = 1 << 22 // addresses painted in all
)

const opJSR = 0x20

// StepMode says what a line step does.
type StepMode string

// Step modes.
const (
	StepOver StepMode = "over"
	StepInto StepMode = "into"
	StepOut  StepMode = "out"
)

// ErrUnknownStep is the error for a mode that is none of the three.
var ErrUnknownStep = errors.New("debugger: unknown step")

// ParseStepMode validates a mode name.
func ParseStepMode(s string) (StepMode, error) {
	switch m := StepMode(s); m {
	case StepOver, StepInto, StepOut:
		return m, nil
	}
	return "", fmt.Errorf("%w: %.20q", ErrUnknownStep, s)
}

// LineSpan says that the addresses [Start, End) belong to the line with this
// id (one id per file and line; the table does not look at what it means).
type LineSpan struct {
	Start, End uint32
	Line       int
}

// FuncSpan is a function: [Start, End).
type FuncSpan struct{ Start, End uint32 }

// LineTable is what stepping by lines needs. It is immutable.
type LineTable struct {
	line   []int32 // address -> line id + 1; 0 none
	starts [0x10000 / 64]uint64
	list   []uint16 // the starts, sorted
	funcs  []FuncSpan
}

// NewLineTable builds a table. Where ranges overlap the smaller one wins, the
// first of equal ones. Input over the limits is dropped.
func NewLineTable(spans []LineSpan, starts []uint16, funcs []FuncSpan) *LineTable {
	t := &LineTable{}
	if len(spans) > MaxLineSpans {
		spans = spans[:MaxLineSpans]
	}
	order := make([]int, 0, len(spans))
	for i, sp := range spans {
		if sp.Start < sp.End && sp.Start < 0x10000 && sp.Line >= 0 && sp.Line < 1<<30 {
			order = append(order, i)
		}
	}
	size := func(i int) uint32 { return min(spans[i].End, 0x10000) - spans[i].Start }
	// Paint the biggest first: the smaller (then earlier) ones end on top.
	sort.Slice(order, func(a, b int) bool {
		x, y := order[a], order[b]
		if sx, sy := size(x), size(y); sx != sy {
			return sx > sy
		}
		return x > y
	})
	if len(order) > 0 {
		t.line = make([]int32, 0x10000)
	}
	budget := maxPaint
	for _, i := range order {
		n := int(size(i))
		if n > budget {
			break
		}
		budget -= n
		for a := spans[i].Start; a < min(spans[i].End, 0x10000); a++ {
			t.line[a] = int32(spans[i].Line) + 1
		}
	}
	for _, a := range starts {
		if len(t.list) >= MaxLineStarts {
			break
		}
		if t.starts[a/64]&(1<<(a%64)) == 0 {
			t.starts[a/64] |= 1 << (a % 64)
			t.list = append(t.list, a)
		}
	}
	sort.Slice(t.list, func(i, j int) bool { return t.list[i] < t.list[j] })
	for _, f := range funcs {
		if len(t.funcs) >= MaxFuncSpans {
			break
		}
		if f.Start < f.End && f.Start < 0x10000 {
			t.funcs = append(t.funcs, FuncSpan{f.Start, min(f.End, 0x10000)})
		}
	}
	sort.Slice(t.funcs, func(i, j int) bool {
		a, b := t.funcs[i], t.funcs[j]
		return a.Start < b.Start || a.Start == b.Start && a.End < b.End
	})
	return t
}

// Empty reports whether the table maps no address.
func (t *LineTable) Empty() bool { return t == nil || t.line == nil }

// id is the line id of an address plus one, 0 for none.
func (t *LineTable) id(addr uint16) int32 {
	if t.line == nil {
		return 0
	}
	return t.line[addr]
}

// LineAt returns the id of the line that holds the address.
func (t *LineTable) LineAt(addr uint16) (int, bool) {
	if t == nil {
		return 0, false
	}
	if v := t.id(addr); v != 0 {
		return int(v) - 1, true
	}
	return 0, false
}

func (t *LineTable) isStart(addr uint16) bool {
	return t.starts[addr/64]&(1<<(addr%64)) != 0
}

// FunctionAt returns the function that holds the address.
func (t *LineTable) FunctionAt(addr uint16) (FuncSpan, bool) {
	if t == nil {
		return FuncSpan{}, false
	}
	a := uint32(addr)
	i := sort.Search(len(t.funcs), func(i int) bool { return t.funcs[i].Start > a }) - 1
	if i >= 0 && a < t.funcs[i].End {
		return t.funcs[i], true
	}
	return FuncSpan{}, false
}

// Checkpoints are the addresses for letting the program run instead of
// stepping: every line start, for StepOut those outside the current function.
func (t *LineTable) Checkpoints(mode StepMode, pc uint16) []uint16 {
	if mode == StepOut {
		if f, ok := t.FunctionAt(pc); ok {
			var out []uint16
			for _, a := range t.list {
				if uint32(a) < f.Start || uint32(a) >= f.End {
					out = append(out, a)
				}
			}
			return out
		}
	}
	return append([]uint16(nil), t.list...)
}

// lineStepper decides, after each single step, whether the line step is over.
type lineStepper struct {
	t       *LineTable
	mode    StepMode
	startPC uint16
	sp0     uint8
	current int32
	moved   bool // VICE answers the first step from a breakpoint's address in place
	n       int
	runOn   bool // checkpoints are set and the program runs
}

func newLineStepper(t *LineTable, mode StepMode, pc uint16, sp uint8) *lineStepper {
	return &lineStepper{t: t, mode: mode, startPC: pc, sp0: sp, current: t.id(pc)}
}

// over says whether the next step may run a JSR to its end. Only a step into
// follows a call, and only to a function of the table.
func (st *lineStepper) over(code []byte) bool {
	if st.mode == StepInto && len(code) == 3 && code[0] == opJSR {
		_, ok := st.t.FunctionAt(uint16(code[1]) | uint16(code[2])<<8)
		return !ok
	}
	return true
}

// observe is told where a single step ended; it reports whether the line step
// is over there.
func (st *lineStepper) observe(pc uint16, sp uint8, userBP bool) bool {
	st.n++
	st.moved = st.moved || pc != st.startPC
	if userBP && pc != st.startPC {
		return true
	}
	line := st.t.id(pc)
	if st.mode == StepOut || st.mode == StepOver && sp > st.sp0 {
		return sp > st.sp0 && line != 0
	}
	if st.mode == StepOver && sp < st.sp0 {
		return false // in an interrupt (or a deeper call): not this function's lines
	}
	return st.t.isStart(pc) && (line != st.current || pc == st.startPC && st.moved)
}

// Machine is what Step needs of a 6502.
type Machine interface {
	Regs() (pc uint16, sp uint8)
	Read(addr uint16, n int) []byte
	// Advance runs one instruction (over: a JSR to its return). False: the CPU
	// did not stop again in time (a subroutine that does not return yet).
	Advance(over bool) bool
}

// ResultKind is how a [Step] ended.
type ResultKind string

// Result kinds.
const (
	StepStopped ResultKind = "stopped"
	// StepRunning: the step needs the program to run (the steps ran out, or a
	// subroutine did not return in time).
	StepRunning ResultKind = "running"
)

// StepResult is the outcome of [Step].
type StepResult struct {
	Kind  ResultKind
	PC    uint16
	Steps int
}

// Step runs a line step on a machine, synchronously. The session does the
// same on VICE's events; this is the plain form, which the tests drive.
func Step(m Machine, t *LineTable, mode StepMode, breakpoints map[uint16]bool, maxSteps int) (StepResult, error) {
	if _, err := ParseStepMode(string(mode)); err != nil {
		return StepResult{}, err
	}
	pc, sp := m.Regs()
	st := newLineStepper(t, mode, pc, sp)
	for n := 1; n <= maxSteps; n++ {
		var code []byte
		if mode == StepInto {
			code = m.Read(pc, 3)
		}
		if !m.Advance(st.over(code)) {
			return StepResult{StepRunning, pc, n}, nil
		}
		pc, sp = m.Regs()
		if st.observe(pc, sp, breakpoints[pc]) {
			return StepResult{StepStopped, pc, n}, nil
		}
	}
	return StepResult{StepRunning, pc, maxSteps}, nil
}

// ---- the session ----

// CanStepLine reports whether the program is stopped on a line of the line
// table: only then do the step commands go by lines.
func (s *Session) CanStepLine() bool {
	if s.lineTable().Empty() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != Stopped || s.last == nil {
		return false
	}
	_, ok := s.lineTable().LineAt(s.last.PC)
	return ok
}

// StepLine steps by source lines (see the file comment). The stops on the way
// are not told: the session stays Running until the step ends, or a user
// breakpoint or something else stops it.
func (s *Session) StepLine(ctx context.Context, mode StepMode) error {
	if _, err := ParseStepMode(string(mode)); err != nil {
		return err
	}
	t := s.lineTable()
	if t.Empty() {
		return ErrNoLines
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	regs := st.Registers
	ls := newLineStepper(t, mode, regs.PC, regs.SP)
	var code []byte
	if mode == StepInto && int(regs.PC)+3 <= 0x10000 {
		cctx, cancel := s.callCtx(ctx)
		code, err = s.cachedSpan(cctx, c, regs.PC, 3)
		cancel()
		if err != nil {
			code = nil
		}
	}
	over := ls.over(code)
	op := &operation{kind: opLine, ls: ls, pc0: regs.PC, pcSet: true, over: over}
	return s.resumeWith(ctx, op, func(ctx context.Context, c *binmon.Client) error { return c.Advance(ctx, over, 1) })
}

// userBreakpointAt reports whether an enabled breakpoint without condition
// and ignore count sits at the address.
func (s *Session) userBreakpointAt(addr uint16) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.points {
		if p.Kind != PointBreak || !p.Enabled || p.Log != "" || p.Condition != "" || p.Ignore > 0 {
			continue
		}
		for _, a := range p.Addrs {
			if a == addr {
				return true
			}
		}
	}
	return false
}

// lineDecide is called on the event loop at a stop of a line step: true when
// the step is over.
func (s *Session) lineDecide(op *operation, regs Registers) bool {
	return op.ls.observe(regs.PC, regs.SP, s.userBreakpointAt(regs.PC))
}

// lineContinue sends the next command of a line step that goes on.
func (s *Session) lineContinue(ctx context.Context, c *binmon.Client, b *binding, op *operation, regs Registers) error {
	ls := op.ls
	s.mu.Lock()
	s.cache.invalidate()
	s.mu.Unlock()
	if ls.runOn {
		return c.Resume(ctx)
	}
	if ls.n >= lineStepLimit {
		ls.runOn = true
		if err := s.setLineCheckpoints(c, op, regs.PC); err != nil {
			return err
		}
		// The batch may have taken longer than the caller's deadline.
		rctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
		defer cancel()
		return c.Resume(rctx)
	}
	var code []byte
	if ls.mode == StepInto {
		if v, err := s.readCPU(ctx, c, b, regs.PC, 3); err == nil {
			code = v
		}
	}
	return c.Advance(ctx, ls.over(code), 1)
}

// lineArm makes a line step that was halted between two single steps go on
// by running: checkpoints on the line starts, where the step is decided again.
func (s *Session) lineArm(ctx context.Context, b *binding, op *operation) error {
	ls := op.ls
	if ls.runOn {
		return nil
	}
	regs, err := s.stopRegisters(ctx, b, nil)
	if err != nil {
		return err
	}
	ls.runOn, ls.moved = true, true
	return s.setLineCheckpoints(b.c, op, regs.PC)
}

// ErrLineStepHalted wraps the error of a line step that could not go on: the
// step ended where the CPU was, as a pause.
var ErrLineStepHalted = errors.New("debugger: the line step could not go on; the program is paused")

// setLineCheckpoints sets the temporary checkpoints on the line starts of a
// line step that runs on. A table can have thousands of starts, each one a
// round trip to VICE, so every command gets its own CallTimeout instead of
// sharing one deadline for the whole batch.
func (s *Session) setLineCheckpoints(c *binmon.Client, op *operation, pc uint16) error {
	for _, a := range op.ls.t.Checkpoints(op.ls.mode, pc) {
		ctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
		err := s.tempCheckpoint(ctx, c, op, a, a, "", tagTemp)
		cancel()
		if err != nil {
			return fmt.Errorf("line step: a checkpoint at $%04X: %w", a, err)
		}
	}
	return nil
}

// abandonLineStep ends a line step whose next command or checkpoints failed.
// The CPU is halted (VICE holds it while the monitor talks), so the step
// stops where it is, as a pause: the session must never stay Running with a
// halted CPU. regs are the registers at the halt, or nil to read them; when
// they cannot be read either, the program is let go instead.
func (s *Session) abandonLineStep(b *binding, op *operation, regs *Registers, cause error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*s.opt.CallTimeout)
	defer cancel()
	s.mu.Lock()
	if b != s.b || s.state != Running || s.op != op {
		s.mu.Unlock()
		s.report(cause)
		return
	}
	s.cpuHalted = true
	s.mu.Unlock()
	if regs == nil {
		r, err := s.stopRegisters(ctx, b, nil)
		if err != nil {
			s.mu.Lock()
			s.cpuHalted = false
			s.mu.Unlock()
			s.report(cause)
			if err := b.c.Resume(ctx); err != nil {
				s.report(err)
			}
			return
		}
		regs = &r
	}
	s.cleanupTemps(ctx, b.c, op)
	stop := s.buildStop(ctx, b, *regs, decision{reason: ReasonPause})
	s.rwRecord(ctx, b.c, b, RewindStop, stop, *regs, false)
	s.mu.Lock()
	if b != s.b || s.state != Running || !s.cpuHalted {
		s.mu.Unlock()
		s.report(cause)
		return
	}
	s.seq++
	stop.Seq = s.seq
	s.finalizeStopLocked(stop, *regs)
	s.state, s.op, s.wantHold = Stopped, nil, false
	s.closeWakeLocked()
	s.emit(Event{Kind: EventStopped, State: Stopped, Stop: stop})
	s.mu.Unlock()
	s.broadcast()
	// The error comes after the stop, so that the stop does not hide it.
	s.report(fmt.Errorf("%w: %w", ErrLineStepHalted, cause))
}
