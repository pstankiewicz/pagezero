package xmega65

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/m6502"
	"pagezero/internal/profiler"
	"pagezero/internal/vicline"
)

// The debugger session on xmega65's monitor: what the IDE's debugger needs,
// as far as Xemu's uartmon allows (docs/mega65-debug.md).
//
// Xemu has one breakpoint register ("b"), and it stops one instruction
// late: when PC reaches the breakpoint it prints the registers, runs the
// instruction there and only then pauses. To stop before the instruction,
// the session puts a BRA ($80) on the breakpoint's first byte while the
// program runs, after checking that the byte there is the program's (from
// the PRG file). The BRA changes no register and no memory; when it ran,
// the byte is put back and PC is set to the breakpoint again ("g"). An
// interrupt taken just before the instruction leaves the BRA in place and
// the program goes on until it comes back. A breakpoint outside the loaded
// program (ROM, code copied elsewhere) gets no BRA and stops one
// instruction late, at the real PC. The BRA is taken out at every stop and
// when the session ends.

// Errors of the MEGA65 debugger. They wrap debugger.ErrUnsupported where a
// feature does not exist, so the IDE treats them like VICE's.
var (
	// ErrOneBreakpoint: Xemu stops at one address at a time.
	ErrOneBreakpoint = errors.New("Xemu (MEGA65) stops at one breakpoint at a time: disable or remove the other one first")
	// ErrManyAddrs: the line has code at more than one address.
	ErrManyAddrs = errors.New("this line has code at several addresses and Xemu (MEGA65) stops at one")
	// ErrNoConditions: Xemu's monitor has no conditions.
	ErrNoConditions = fmt.Errorf("%w: breakpoint conditions (Xemu has none)", errMEGA65)
	// ErrNoLogpoints: a logpoint would stop and go on at every hit, through
	// the one breakpoint; not offered.
	ErrNoLogpoints = fmt.Errorf("%w: logpoints", errMEGA65)
	// ErrOnlyPC: the monitor sets PC only.
	ErrOnlyPC = fmt.Errorf("%w: Xemu's monitor can set only PC", errMEGA65)
)

// errMEGA65 is the base of what the MEGA65 debugger cannot do.
var errMEGA65 = &unsupported{}

type unsupported struct{}

func (*unsupported) Error() string { return "not available on the MEGA65 (Xemu's monitor)" }
func (*unsupported) Is(target error) bool {
	return target == debugger.ErrUnsupported
}

func notHere(what string) error { return fmt.Errorf("%w: %s", errMEGA65, what) }

// Options configure a session.
type Options struct {
	// Lines maps source lines to addresses; optional.
	Lines debugger.Lines
	// PRG is the program file (load address and data). Breakpoints get the
	// BRA only where memory holds the program's byte. Optional.
	PRG []byte
	// StartAddr is where the program begins (its SYS); with it, a
	// breakpoint set before the program is in memory first waits there.
	StartAddr uint16
	HasStart  bool
	// Hold pauses the CPU at once (the program is not loaded yet): the
	// breakpoints are put in and Autostart lets it go.
	Hold bool
	// CallTimeout bounds each monitor command; default 5 s.
	CallTimeout time.Duration
}

type goalKind int

const (
	goalUser     goalKind = iota // the user's breakpoint
	goalRunTo                    // run to cursor
	goalStepOver                 // the return of a JSR or BSR
)

type goal struct {
	kind goalKind
	addr uint16
	sp   uint16 // goalStepOver: the stack pointer of the call
}

// trap is the address Xemu's breakpoint guards during a run.
type trap struct {
	addr    uint16
	patched bool   // the BRA is in place
	orig    byte   // the program's byte under the BRA
	target  uint16 // where the BRA goes (it never runs there)
	start   bool   // the program's start, waited for before it is loaded
}

type mpoint struct {
	id       int
	addr     uint16
	file     string
	line     int
	enabled  bool
	ignore   int
	hits     int
	byAddr   bool
	resolved bool
}

// parkAddr is where Xemu's breakpoint goes when nothing is to be guarded:
// it cannot be cleared. No program runs an instruction at $FFFF.
const parkAddr = 0xFFFF

// maxStepPrefix bounds the trace steps one prefixed instruction takes.
const maxStepPrefix = 3

// Session is a debugging session on one xmega65.
type Session struct {
	mon *Monitor
	opt Options

	opMu sync.Mutex // serialises what talks to the monitor

	mu       sync.Mutex
	lines    debugger.Lines
	state    debugger.State
	paused   bool // Xemu holds the CPU (trace mode)
	regs     Regs // registers at the last stop or hold
	last     *debugger.Stop
	prevRegs *debugger.Registers
	seq      uint64
	points   map[int]*mpoint
	nextID   int
	goal     goal
	armed    *trap
	bpAddr   int // Xemu's breakpoint register; -1 while never set
	loaded   bool
	cache    map[uint32][]byte
	prevMem  map[uint32][]byte
	closed   bool
	userStop bool // Close was called

	events *pump
	done   chan struct{}
	lost   chan struct{} // closed when the connection ends without Close
	wg     sync.WaitGroup
}

// Attach starts a session on a connected monitor. The program runs (or is
// held, with opt.Hold, until Autostart).
func Attach(ctx context.Context, mon *Monitor, opt Options) (*Session, error) {
	if mon == nil {
		return nil, errors.New("xmega65: no monitor")
	}
	if opt.CallTimeout <= 0 {
		opt.CallTimeout = 5 * time.Second
	}
	s := &Session{mon: mon, opt: opt, lines: opt.Lines, state: debugger.Running, points: map[int]*mpoint{},
		nextID: 1, bpAddr: -1, events: newPump(), done: make(chan struct{}), lost: make(chan struct{})}
	if opt.Hold {
		if _, err := s.cmd(ctx, "t1"); err != nil {
			s.events.close()
			return nil, err
		}
		s.paused = true
	}
	s.wg.Add(1)
	go s.loop()
	return s, nil
}

// loop handles the hits and the end of the connection.
func (s *Session) loop() {
	defer s.wg.Done()
	for {
		select {
		case <-s.mon.Hits():
			s.onHit()
		case <-s.mon.Done():
			s.mu.Lock()
			s.state = debugger.Exited
			byUs := s.userStop
			s.mu.Unlock()
			var err error
			if !byUs && !errors.Is(s.mon.Err(), ErrClosed) {
				err = s.mon.Err()
			}
			if !byUs {
				close(s.lost)
			}
			s.events.push(debugger.Event{Kind: debugger.EventExited, State: debugger.Exited, Err: err})
			s.events.close()
			return
		case <-s.done:
			return
		}
	}
}

func (s *Session) callCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, s.opt.CallTimeout)
}

func (s *Session) cmd(ctx context.Context, c string) ([]string, error) {
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return s.mon.Command(cctx, c)
}

// readRegs asks for the registers ("r").
func (s *Session) readRegs(ctx context.Context) (Regs, error) {
	lines, err := s.cmd(ctx, "r")
	if err != nil {
		return Regs{}, err
	}
	r, err := lastRegs(lines)
	if err == nil {
		s.mu.Lock()
		s.regs = r
		s.mu.Unlock()
	}
	return r, err
}

// onHit handles a breakpoint hit that came while the program ran.
func (s *Session) onHit() {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	running := s.state == debugger.Running && !s.paused
	s.mu.Unlock()
	if !running || !s.mon.HasHit() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*s.opt.CallTimeout)
	defer cancel()
	// Xemu paused itself after the instruction at the breakpoint.
	s.mu.Lock()
	s.paused = true
	s.mu.Unlock()
	if err := s.afterHold(ctx, debugger.ReasonOther, false); err != nil {
		s.events.push(debugger.Event{Kind: debugger.EventError, Err: err})
	}
}

// afterHold decides what a held CPU means: with a hit pending it is
// resolved (a stop, or the program goes on); without one, stop stops it with
// reason (pause), or it stays held for the caller. It reports whether the
// program is stopped now.
func (s *Session) afterHold(ctx context.Context, reason debugger.Reason, stop bool) error {
	r, err := s.readRegs(ctx)
	if err != nil {
		return err
	}
	hit := -1
	if h, ok := s.mon.TakeHit(); ok {
		hit = int(h.Regs.PC)
	}
	s.mu.Lock()
	t := s.armed
	s.regs = r
	s.mu.Unlock()
	if hit >= 0 && t != nil && uint16(hit) == t.addr {
		switch {
		case t.patched && r.PC == t.target:
			// The BRA ran: back to the breakpoint, before its instruction.
			if err := s.disarm(ctx); err != nil {
				return err
			}
			if _, err := s.cmd(ctx, fmt.Sprintf("g%04X", t.addr)); err != nil {
				return err
			}
			if r, err = s.readRegs(ctx); err != nil {
				return err
			}
		case t.patched && r.PC != t.addr && !stop:
			// An interrupt came first: the BRA is still there and the
			// program comes back to it.
			return s.release(ctx)
		case t.patched && r.PC != t.addr:
			if err := s.disarm(ctx); err != nil {
				return err
			}
			s.publishStop(r, reason, nil)
			return nil
		}
		return s.reached(ctx, t, r, stop, reason)
	}
	if hit >= 0 && !stop {
		// The parked breakpoint, or one of an earlier run: go on.
		return s.release(ctx)
	}
	if !stop {
		return nil
	}
	if err := s.disarm(ctx); err != nil {
		return err
	}
	s.publishStop(r, reason, nil)
	return nil
}

// reached handles the CPU at the guarded address.
func (s *Session) reached(ctx context.Context, t *trap, r Regs, forced bool, reason debugger.Reason) error {
	if err := s.disarm(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	g := s.goal
	s.mu.Unlock()
	if t.start {
		// Only the program counts: before it is loaded other code can run
		// at its start (Hyppo runs the onboarding utility at $080D).
		loaded := true
		if _, in := s.prgByte(t.addr); in {
			mem, err := s.readCPUDirect(ctx, t.addr, 8)
			if err != nil {
				return err
			}
			loaded = s.holdsProgram(t.addr, mem)
		}
		s.mu.Lock()
		s.loaded = loaded
		s.mu.Unlock()
		if forced {
			s.publishStop(r, reason, nil)
			return nil
		}
		// The start was guarded one instruction late: a breakpoint on the
		// instruction the CPU stands on now is reached, before it runs.
		if nt, ok := s.target(); ok && loaded && nt.addr == r.PC {
			return s.reached(ctx, &nt, r, false, reason)
		}
		return s.release(ctx)
	}
	switch g.kind {
	case goalStepOver:
		if r.SP < g.sp && !forced { // deeper: a recursive call reached the address
			return s.release(ctx)
		}
		s.setGoal(goal{kind: goalUser})
		s.publishStop(r, debugger.ReasonStep, nil)
		return nil
	case goalRunTo:
		s.setGoal(goal{kind: goalUser})
		s.publishStop(r, debugger.ReasonRunTo, nil)
		return nil
	}
	s.mu.Lock()
	var ids []int
	skip := false
	for _, p := range s.points {
		if p.enabled && p.resolved && p.addr == t.addr {
			p.hits++
			if p.hits <= p.ignore {
				skip = true
			}
			ids = append(ids, p.id)
		}
	}
	s.mu.Unlock()
	if skip && !forced {
		return s.release(ctx)
	}
	if len(ids) == 0 && !forced {
		return s.release(ctx)
	}
	if len(ids) == 0 {
		s.publishStop(r, reason, nil)
		return nil
	}
	s.publishStop(r, debugger.ReasonBreakpoint, ids)
	return nil
}

func (s *Session) setGoal(g goal) {
	s.mu.Lock()
	s.goal = g
	s.mu.Unlock()
}

// prgByte is the program's byte at a CPU address.
func (s *Session) prgByte(addr uint16) (byte, bool) {
	p := s.opt.PRG
	if len(p) < 3 {
		return 0, false
	}
	load := uint16(p[0]) | uint16(p[1])<<8
	i := int(addr) - int(load)
	if i < 0 || i >= len(p)-2 {
		return 0, false
	}
	return p[2+i], true
}

// holdsProgram reports whether mem, read at addr, holds the program's bytes
// (as far as the program goes, up to 8).
func (s *Session) holdsProgram(addr uint16, mem []byte) bool {
	n := 0
	for i, m := range mem {
		want, ok := s.prgByte(addr + uint16(i))
		if !ok {
			break
		}
		if want != m {
			return false
		}
		n++
	}
	return n > 0
}

// target is the address the next run guards, if any.
func (s *Session) target() (trap, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.goal.kind {
	case goalRunTo, goalStepOver:
		return trap{addr: s.goal.addr}, true
	}
	var on *mpoint
	for _, p := range s.points {
		if p.enabled && p.resolved {
			on = p
			break
		}
	}
	if on == nil {
		return trap{}, false
	}
	return trap{addr: on.addr}, true
}

// arm guards t for the run that follows: the BRA where the program's byte
// is in memory, and Xemu's breakpoint.
func (s *Session) arm(ctx context.Context, t trap) error {
	_, inPRG := s.prgByte(t.addr)
	if inPRG && t.addr < 0xFFF0 {
		mem, err := s.readCPUDirect(ctx, t.addr, 8)
		if err != nil {
			return err
		}
		if s.holdsProgram(t.addr, mem) {
			if _, err := s.cmd(ctx, fmt.Sprintf("s0777%04X 80", t.addr)); err != nil {
				return err
			}
			back, err := s.readCPUDirect(ctx, t.addr, 1)
			if err != nil {
				return err
			}
			if back[0] == 0x80 {
				t.patched, t.orig = true, mem[0]
				t.target = t.addr + 2 + uint16(int16(int8(mem[1])))
			}
			s.mu.Lock()
			s.loaded = true
			s.mu.Unlock()
		} else {
			s.mu.Lock()
			wait := !s.loaded && s.opt.HasStart && t.addr != s.opt.StartAddr
			s.mu.Unlock()
			if wait {
				// The program is not in memory yet: wait at its start
				// (one instruction late there), then put the BRA in.
				t = trap{addr: s.opt.StartAddr, start: true}
			}
		}
	}
	if err := s.setBP(ctx, int(t.addr)); err != nil {
		return err
	}
	s.mu.Lock()
	s.armed = &t
	s.mu.Unlock()
	return nil
}

func (s *Session) setBP(ctx context.Context, addr int) error {
	s.mu.Lock()
	cur := s.bpAddr
	s.mu.Unlock()
	if cur == addr {
		return nil
	}
	if _, err := s.cmd(ctx, fmt.Sprintf("b%04X", addr)); err != nil {
		return err
	}
	s.mu.Lock()
	s.bpAddr = addr
	s.mu.Unlock()
	return nil
}

// disarm takes the BRA out, if the program has not overwritten it.
func (s *Session) disarm(ctx context.Context) error {
	s.mu.Lock()
	t := s.armed
	s.armed = nil
	s.mu.Unlock()
	if t == nil || !t.patched {
		return nil
	}
	mem, err := s.readCPUDirect(ctx, t.addr, 1)
	if err != nil {
		return err
	}
	if mem[0] != 0x80 {
		return nil
	}
	_, err = s.cmd(ctx, fmt.Sprintf("s0777%04X %02X", t.addr, t.orig))
	return err
}

// release lets a held CPU run: a CPU on the guarded address steps over it
// first, then the guard is set and trace mode ends.
func (s *Session) release(ctx context.Context) error {
	t, ok := s.target()
	s.mu.Lock()
	pc := s.regs.PC
	s.mu.Unlock()
	if ok && pc == t.addr {
		if _, err := s.step(ctx); err != nil {
			return err
		}
	}
	if ok {
		if err := s.arm(ctx, t); err != nil {
			return err
		}
	} else {
		s.mu.Lock()
		set := s.bpAddr >= 0
		s.mu.Unlock()
		if set {
			if err := s.setBP(ctx, parkAddr); err != nil {
				return err
			}
		}
	}
	if _, err := s.cmd(ctx, "t0"); err != nil {
		return err
	}
	s.mu.Lock()
	wasStopped := s.state == debugger.Stopped
	s.paused = false
	s.state = debugger.Running
	s.prevMemLocked()
	s.mu.Unlock()
	if wasStopped {
		s.events.push(debugger.Event{Kind: debugger.EventResumed, State: debugger.Running})
	}
	return nil
}

// prevMemLocked keeps the memory read at this stop for the Changed marks of
// the next.
func (s *Session) prevMemLocked() {
	if len(s.cache) > 0 {
		s.prevMem = s.cache
	}
	s.cache = nil
}

// step runs one instruction of a held CPU ("t"), a prefixed 45GS02
// instruction as one, and returns the registers after it.
func (s *Session) step(ctx context.Context) (Regs, error) {
	s.mu.Lock()
	from := s.regs.PC
	s.mu.Unlock()
	code, err := s.readCPUDirect(ctx, from, 4)
	if err != nil {
		return Regs{}, err
	}
	prefix := 0
	if op, ok := m6502.DecodeCPU(m6502.M45GS02, code); ok && op.Prefix != m6502.PrefixNone {
		prefix = len(m6502.PrefixBytes(op.Prefix))
	}
	var r Regs
	for i := 0; i < maxStepPrefix; i++ {
		lines, err := s.cmd(ctx, "t")
		if err != nil {
			return Regs{}, err
		}
		if r, err = lastRegs(lines); err != nil {
			return Regs{}, err
		}
		if prefix == 0 || r.PC <= from || int(r.PC) > int(from)+prefix {
			break
		}
	}
	s.mu.Lock()
	s.regs = r
	s.cache = nil
	s.mu.Unlock()
	return r, nil
}

// publishStop records a stop and sends it.
func (s *Session) publishStop(r Regs, reason debugger.Reason, ids []int) {
	regs := toRegisters(r)
	s.mu.Lock()
	s.paused = true
	s.state = debugger.Stopped
	s.regs = r
	s.seq++
	st := &debugger.Stop{Seq: s.seq, Reason: reason, PC: r.PC, Registers: regs, Points: ids}
	if s.prevRegs != nil {
		st.Changed = changed(*s.prevRegs, regs)
	}
	p := regs
	s.prevRegs = &p
	if s.lines != nil {
		if f, l, ok := s.lines.LineAt(r.PC); ok {
			st.File, st.Line, st.HasLine = f, l, true
		}
	}
	s.last = st
	s.prevMemLocked()
	s.mu.Unlock()
	s.events.push(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: st})
}

func toRegisters(r Regs) debugger.Registers {
	return debugger.Registers{A: r.A, X: r.X, Y: r.Y, SP: uint8(r.SP), PC: r.PC, P: r.P,
		Z: r.Z, B: r.B, SPH: uint8(r.SP >> 8), Has45GS02: true}
}

func changed(a, b debugger.Registers) debugger.RegChanged {
	return debugger.RegChanged{A: a.A != b.A, X: a.X != b.X, Y: a.Y != b.Y, SP: a.SP != b.SP || a.SPH != b.SPH,
		PC: a.PC != b.PC, Flags: a.P ^ b.P, Z: a.Z != b.Z, B: a.B != b.B}
}

// ---- state ----

// Events delivers what happens; closed when the session ends.
func (s *Session) Events() <-chan debugger.Event { return s.events.out }

// State is the state as of the last event.
func (s *Session) State() debugger.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// LastStop is the last stop, nil before the first.
func (s *Session) LastStop() *debugger.Stop {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Lost is closed when the connection to the monitor ends without Close
// (Xemu exited, or its monitor dropped the connection). The BRA of a
// breakpoint cannot be taken out then, so the caller stops Xemu: the
// patched memory must not run on unguarded.
func (s *Session) Lost() <-chan struct{} { return s.lost }

// Close ends the session: the BRA is taken out and the CPU goes on if the
// emulator still answers, then the connection is closed.
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.userStop = true
	s.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.opMu.Lock()
		defer s.opMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.disarm(ctx)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	_ = s.mon.Close()
	close(s.done)
	s.wg.Wait()
	s.events.close()
}

func (s *Session) needStopped() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.state {
	case debugger.Exited:
		return debugger.ErrExited
	case debugger.Running:
		return debugger.ErrNotStopped
	}
	return nil
}

// ---- run control ----

// Continue lets a stopped program run to the breakpoint.
func (s *Session) Continue(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if err := s.needStopped(); err != nil {
		if errors.Is(err, debugger.ErrNotStopped) {
			return nil
		}
		return err
	}
	s.setGoal(goal{kind: goalUser})
	return s.release(ctx)
}

// Pause stops a running program.
func (s *Session) Pause(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	st, held := s.state, s.paused
	s.mu.Unlock()
	if st != debugger.Running {
		return nil
	}
	if !held {
		if _, err := s.cmd(ctx, "t1"); err != nil {
			return err
		}
		s.mu.Lock()
		s.paused = true
		s.mu.Unlock()
	}
	s.setGoal(goal{kind: goalUser})
	return s.afterHold(ctx, debugger.ReasonPause, true)
}

// StepInto runs one instruction.
func (s *Session) StepInto(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if err := s.needStopped(); err != nil {
		return err
	}
	s.events.push(debugger.Event{Kind: debugger.EventResumed, State: debugger.Running})
	r, err := s.step(ctx)
	if err != nil {
		return err
	}
	s.publishStop(r, debugger.ReasonStep, nil)
	return nil
}

// StepOver runs one instruction, a JSR or BSR with its subroutine (the one
// breakpoint guards the return; the user's does not stop meanwhile).
func (s *Session) StepOver(ctx context.Context) error {
	s.opMu.Lock()
	if err := s.needStopped(); err != nil {
		s.opMu.Unlock()
		return err
	}
	s.mu.Lock()
	pc, sp := s.regs.PC, s.regs.SP
	s.mu.Unlock()
	code, err := s.readCPUDirect(ctx, pc, 4)
	if err != nil {
		s.opMu.Unlock()
		return err
	}
	op, _ := m6502.DecodeCPU(m6502.M45GS02, code)
	if op.Mnemonic != "JSR" && op.Mnemonic != "BSR" {
		s.opMu.Unlock()
		return s.StepInto(ctx)
	}
	defer s.opMu.Unlock()
	s.setGoal(goal{kind: goalStepOver, addr: pc + uint16(op.Size), sp: sp})
	return s.release(ctx)
}

// StepOut is not offered: the return address is not known reliably.
func (s *Session) StepOut(context.Context) error { return notHere("Step Out") }

// StepLine is not offered: a line step needs breakpoints on many lines.
func (s *Session) StepLine(context.Context, debugger.StepMode) error {
	return notHere("stepping by source lines")
}

// CanStepLine is false: the IDE steps by instructions.
func (s *Session) CanStepLine() bool { return false }

// RunTo runs until PC reaches addr.
func (s *Session) RunTo(ctx context.Context, addr uint16) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if err := s.needStopped(); err != nil {
		return err
	}
	s.setGoal(goal{kind: goalRunTo, addr: addr})
	return s.release(ctx)
}

// RunToLine runs to the first address of a source line.
func (s *Session) RunToLine(ctx context.Context, file string, line int) error {
	s.mu.Lock()
	lines := s.lines
	s.mu.Unlock()
	if lines == nil {
		return debugger.ErrNoLines
	}
	as := lines.AddrsOf(file, line)
	if len(as) == 0 {
		return debugger.ErrNoCode
	}
	return s.RunTo(ctx, as[0])
}

// Autostart lets a held CPU go: Xemu loads and starts the program itself
// (-prg), so only the breakpoints are put in.
func (s *Session) Autostart(ctx context.Context, _ string, _ debugger.AutostartOptions) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	held := s.paused && s.state == debugger.Running
	s.mu.Unlock()
	if !held {
		return nil
	}
	r, err := s.readRegs(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.regs = r
	s.mu.Unlock()
	return s.release(ctx)
}

// Reset is not offered: Xemu's reset loses the program.
func (s *Session) Reset(context.Context, bool) error { return notHere("reset") }

// StopOnBasicError is not offered (no BASIC debugging on the MEGA65).
func (s *Session) StopOnBasicError(_ context.Context, on bool) error {
	if !on {
		return nil
	}
	return notHere("BASIC debugging")
}

// StopOnInterrupts is not offered.
func (s *Session) StopOnInterrupts(_ context.Context, want debugger.InterruptStops) error {
	if !want.IRQ && !want.NMI && !want.BRK {
		return nil
	}
	return notHere("stops at interrupts")
}

// RunToRaster is not offered.
func (s *Session) RunToRaster(context.Context, int) error { return notHere("raster lines") }

// StepFrame is not offered.
func (s *Session) StepFrame(context.Context) error { return notHere("frame steps") }

// BasicStep is not offered.
func (s *Session) BasicStep(context.Context) error { return notHere("BASIC debugging") }

// ReadVariables is not offered (no C locals).
func (s *Session) ReadVariables(context.Context, []debugger.VarSpec) ([][]byte, error) {
	return nil, notHere("C variables")
}

// ---- registers and memory ----

// Registers are those of the last stop.
func (s *Session) Registers() (debugger.Registers, debugger.RegChanged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != debugger.Stopped || s.last == nil {
		return debugger.Registers{}, debugger.RegChanged{}, debugger.ErrNotStopped
	}
	return s.last.Registers, s.last.Changed, nil
}

// SetRegister sets PC ("g"); Xemu's monitor sets no other register.
func (s *Session) SetRegister(ctx context.Context, name string, value uint16) error {
	if !strings.EqualFold(name, "PC") {
		return ErrOnlyPC
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if err := s.needStopped(); err != nil {
		return err
	}
	if _, err := s.cmd(ctx, fmt.Sprintf("g%04X", value)); err != nil {
		return err
	}
	r, err := s.readRegs(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.regs = r
	if s.last != nil {
		st := *s.last
		st.PC = r.PC
		st.Registers = toRegisters(r)
		st.HasLine = false
		if s.lines != nil {
			st.File, st.Line, st.HasLine = "", 0, false
			if f, l, ok := s.lines.LineAt(r.PC); ok {
				st.File, st.Line, st.HasLine = f, l, true
			}
		}
		s.last = &st
	}
	s.mu.Unlock()
	return nil
}

// bankBase is the 28-bit base of a bank name: the CPU's view, or bank 0 of
// the chip RAM.
func bankBase(bank string) (uint32, error) {
	switch bank {
	case "", debugger.BankCPU, debugger.BankIO:
		return 0x7770000, nil
	case debugger.BankRAM:
		return 0, nil
	}
	return 0, fmt.Errorf("xmega65: no memory bank %q", bank)
}

// maxRead caps one read (256 commands of 256 bytes).
const maxRead = 0x10000

// ReadMemory reads n bytes of a bank. A stopped program's memory is read in
// pages that are kept until it runs; a running program's is read as it is
// (Xemu answers while it runs), with the BRA shown as the program's byte.
func (s *Session) ReadMemory(ctx context.Context, bank string, addr uint16, n int) (debugger.MemoryView, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return debugger.MemoryView{}, fmt.Errorf("xmega65: bad memory range $%04x+%d", addr, n)
	}
	base, err := bankBase(bank)
	if err != nil {
		return debugger.MemoryView{}, err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	data, ch, err := s.readCached(ctx, base+uint32(addr), n)
	if err != nil {
		return debugger.MemoryView{}, err
	}
	return debugger.MemoryView{Bank: bank, Addr: addr, Data: data, Changed: ch}, nil
}

// ReadLinear reads n bytes (at most 64 KiB) of the 28-bit address space.
func (s *Session) ReadLinear(ctx context.Context, addr uint32, n int) ([]byte, error) {
	if n <= 0 || n > maxRead || addr > 0xFFFFFFF || uint64(addr)+uint64(n) > 0x10000000 {
		return nil, fmt.Errorf("xmega65: bad memory range $%07x+%d", addr, n)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	data, _, err := s.readCached(ctx, addr, n)
	return data, err
}

func (s *Session) readCPUDirect(ctx context.Context, addr uint16, n int) ([]byte, error) {
	if int(addr)+n > 0x10000 {
		n = 0x10000 - int(addr)
	}
	return s.readRaw(ctx, 0x7770000+uint32(addr), n)
}

// readRaw reads with "m" (16 bytes) or "M" (256 bytes), checking every
// line's address.
func (s *Session) readRaw(ctx context.Context, addr uint32, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for len(out) < n {
		a := addr + uint32(len(out))
		big := n-len(out) > 16
		c := fmt.Sprintf("m%07X", a)
		if big {
			c = fmt.Sprintf("M%07X", a)
		}
		lines, err := s.cmd(ctx, c)
		if err != nil {
			return nil, err
		}
		got := 0
		for _, l := range lines {
			if !strings.HasPrefix(l, ":") {
				continue
			}
			la, data, err := ParseMemLine(l)
			if err != nil {
				return nil, err
			}
			if la != (a+uint32(got))&0xFFFFFFF {
				return nil, fmt.Errorf("xmega65: memory line for $%07x, wanted $%07x", la, a+uint32(got))
			}
			got += 16
			out = append(out, data[:]...)
			if len(out) >= n {
				break
			}
		}
		if got == 0 {
			return nil, errors.New("xmega65: no memory in the reply")
		}
	}
	return out[:n], nil
}

const pageSize = 256

// readCached serves a stopped program from the page cache.
func (s *Session) readCached(ctx context.Context, addr uint32, n int) ([]byte, []bool, error) {
	s.mu.Lock()
	stopped := s.state == debugger.Stopped
	s.mu.Unlock()
	if !stopped {
		data, err := s.readRaw(ctx, addr, n)
		if err != nil {
			return nil, nil, err
		}
		s.overlay(addr, data)
		return data, nil, nil
	}
	out := make([]byte, n)
	ch := make([]bool, n)
	for i := 0; i < n; {
		a := addr + uint32(i)
		pg := a / pageSize
		s.mu.Lock()
		page := s.cache[pg]
		s.mu.Unlock()
		if page == nil {
			var err error
			page, err = s.readRaw(ctx, pg*pageSize, pageSize)
			if err != nil {
				return nil, nil, err
			}
			s.mu.Lock()
			if s.cache == nil {
				s.cache = map[uint32][]byte{}
			}
			if len(s.cache) < 512 {
				s.cache[pg] = page
			}
			s.mu.Unlock()
		}
		s.mu.Lock()
		prev := s.prevMem[pg]
		s.mu.Unlock()
		off := int(a % pageSize)
		k := copy(out[i:], page[off:])
		if prev != nil {
			for j := 0; j < k; j++ {
				ch[i+j] = prev[off+j] != page[off+j]
			}
		}
		i += k
	}
	return out, ch, nil
}

// overlay shows the program's byte where the BRA is.
func (s *Session) overlay(addr uint32, data []byte) {
	s.mu.Lock()
	t := s.armed
	s.mu.Unlock()
	if t == nil || !t.patched {
		return
	}
	for _, at := range []uint32{0x7770000 + uint32(t.addr), uint32(t.addr)} {
		if at >= addr && at < addr+uint32(len(data)) && data[at-addr] == 0x80 {
			data[at-addr] = t.orig
		}
	}
}

// WriteMemory writes data to a bank ("s", 16 bytes per command). On a
// running program a byte written where the BRA is becomes the program's
// byte under it.
func (s *Session) WriteMemory(ctx context.Context, bank string, addr uint16, data []byte) error {
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return fmt.Errorf("xmega65: bad memory range $%04x+%d", addr, len(data))
	}
	base, err := bankBase(bank)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	return s.write(ctx, base+uint32(addr), data)
}

func (s *Session) write(ctx context.Context, addr uint32, data []byte) error {
	data = append([]byte(nil), data...)
	s.mu.Lock()
	t := s.armed
	if t != nil && t.patched {
		for _, at := range []uint32{0x7770000 + uint32(t.addr), uint32(t.addr)} {
			if at >= addr && at < addr+uint32(len(data)) {
				t.orig = data[at-addr]
				data[at-addr] = 0x80
			}
		}
	}
	s.mu.Unlock()
	for i := 0; i < len(data); i += 16 {
		end := min(i+16, len(data))
		var sb strings.Builder
		fmt.Fprintf(&sb, "s%07X", addr+uint32(i))
		for _, b := range data[i:end] {
			fmt.Fprintf(&sb, " %02X", b)
		}
		if _, err := s.cmd(ctx, sb.String()); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
	return nil
}

// WithHalted runs f with the CPU held: a running program is held for it and
// goes on afterwards (unless it reached its breakpoint meanwhile).
func (s *Session) WithHalted(ctx context.Context, f func(debugger.Halted) error) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	st, held := s.state, s.paused
	s.mu.Unlock()
	if st == debugger.Exited {
		return debugger.ErrExited
	}
	resume := false
	if st == debugger.Running && !held {
		if _, err := s.cmd(ctx, "t1"); err != nil {
			return err
		}
		s.mu.Lock()
		s.paused = true
		s.mu.Unlock()
		if s.mon.HasHit() {
			if err := s.afterHold(ctx, debugger.ReasonOther, false); err != nil {
				return err
			}
		} else {
			r, err := s.readRegs(ctx)
			if err != nil {
				return err
			}
			s.mu.Lock()
			s.regs = r
			s.mu.Unlock()
		}
		s.mu.Lock()
		resume = s.state == debugger.Running && s.paused
		s.mu.Unlock()
		if resume {
			if err := s.disarm(ctx); err != nil {
				return err
			}
		}
	}
	err := f(&held45{s: s, ctx: ctx})
	if resume {
		if rerr := s.release(ctx); err == nil {
			err = rerr
		}
	}
	return err
}

type held45 struct {
	s   *Session
	ctx context.Context
}

func (h *held45) PC() (uint16, error) {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	return h.s.regs.PC, nil
}

func (h *held45) Read(bank string, addr uint16, n int) ([]byte, error) {
	base, err := bankBase(bank)
	if err != nil {
		return nil, err
	}
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("xmega65: bad memory range $%04x+%d", addr, n)
	}
	return h.s.readRaw(h.ctx, base+uint32(addr), n)
}

func (h *held45) Write(bank string, addr uint16, data []byte) error {
	base, err := bankBase(bank)
	if err != nil {
		return err
	}
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return fmt.Errorf("xmega65: bad memory range $%04x+%d", addr, len(data))
	}
	return h.s.write(h.ctx, base+uint32(addr), data)
}

// SetDebugInfo replaces the source lines after Apply Changes.
func (s *Session) SetDebugInfo(lines, _ debugger.Lines, _ *debugger.LineTable) {
	s.mu.Lock()
	s.lines = lines
	s.mu.Unlock()
}

// CallStack is the current frame only (no stack walk on the MEGA65).
func (s *Session) CallStack(context.Context) ([]debugger.Frame, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != debugger.Stopped || s.last == nil {
		return nil, debugger.ErrNotStopped
	}
	st := s.last
	return []debugger.Frame{{PC: st.PC, File: st.File, Line: st.Line, HasLine: st.HasLine}}, nil
}

// ---- breakpoints ----

// AddBreakpoint adds a breakpoint. Only one can be enabled at a time.
func (s *Session) AddBreakpoint(ctx context.Context, spec debugger.BreakpointSpec) (debugger.Point, error) {
	switch {
	case spec.Basic:
		return debugger.Point{}, notHere("BASIC breakpoints")
	case spec.Space != 0:
		return debugger.Point{}, notHere("drive code")
	case spec.Condition != "":
		return debugger.Point{}, ErrNoConditions
	case spec.Log != "":
		return debugger.Point{}, ErrNoLogpoints
	}
	p := &mpoint{addr: spec.Addr, enabled: !spec.Disabled, ignore: max(spec.Ignore, 0), byAddr: spec.File == "", resolved: true}
	if spec.File != "" {
		s.mu.Lock()
		lines := s.lines
		s.mu.Unlock()
		if lines == nil {
			return debugger.Point{}, debugger.ErrNoLines
		}
		as := lines.AddrsOf(spec.File, spec.Line)
		switch {
		case len(as) == 0:
			return debugger.Point{}, debugger.ErrNoCode
		case len(as) > 1:
			return debugger.Point{}, ErrManyAddrs
		}
		p.addr, p.file, p.line = as[0], spec.File, spec.Line
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	if p.enabled && s.enabledOtherLocked(0) {
		s.mu.Unlock()
		return debugger.Point{}, ErrOneBreakpoint
	}
	p.id = s.nextID
	s.nextID++
	s.points[p.id] = p
	out := s.pointLocked(p)
	s.mu.Unlock()
	if p.enabled {
		if err := s.rearm(ctx); err != nil {
			return out, err
		}
	}
	s.events.push(debugger.Event{Kind: debugger.EventPointsChanged})
	return out, nil
}

func (s *Session) enabledOtherLocked(id int) bool {
	for _, q := range s.points {
		if q.id != id && q.enabled {
			return true
		}
	}
	return false
}

func (s *Session) pointLocked(p *mpoint) debugger.Point {
	return debugger.Point{ID: p.id, Kind: debugger.PointBreak, Addrs: []uint16{p.addr}, File: p.file, Line: p.line,
		Ignore: p.ignore, Enabled: p.enabled, Hits: p.hits}
}

// rearm puts the guard of a running program right: it is held, the BRA
// taken out and the new guard set.
func (s *Session) rearm(ctx context.Context) error {
	s.mu.Lock()
	st, held := s.state, s.paused
	s.mu.Unlock()
	if st != debugger.Running || held {
		return nil // set when the program runs again
	}
	if _, err := s.cmd(ctx, "t1"); err != nil {
		return err
	}
	s.mu.Lock()
	s.paused = true
	s.mu.Unlock()
	if s.mon.HasHit() {
		return s.afterHold(ctx, debugger.ReasonOther, false)
	}
	r, err := s.readRegs(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.regs = r
	s.mu.Unlock()
	if err := s.disarm(ctx); err != nil {
		return err
	}
	return s.release(ctx)
}

// AddWatchpoint is not offered: Xemu's watchpoint sees only a change of
// one byte's value, one instruction late.
func (s *Session) AddWatchpoint(context.Context, debugger.WatchSpec) (debugger.Point, error) {
	return debugger.Point{}, notHere("watchpoints")
}

// AddBasicVarWatch is not offered.
func (s *Session) AddBasicVarWatch(context.Context, debugger.BasicVarSpec) (debugger.Point, error) {
	return debugger.Point{}, notHere("BASIC variables")
}

// RemovePoint removes a breakpoint.
func (s *Session) RemovePoint(ctx context.Context, id int) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	p, ok := s.points[id]
	if ok {
		delete(s.points, id)
	}
	s.mu.Unlock()
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	var err error
	if p.enabled {
		err = s.rearm(ctx)
	}
	s.events.push(debugger.Event{Kind: debugger.EventPointsChanged})
	return err
}

// SetPointEnabled turns a breakpoint on or off; on only while no other is.
func (s *Session) SetPointEnabled(ctx context.Context, id int, enabled bool) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	p, ok := s.points[id]
	switch {
	case !ok:
		s.mu.Unlock()
		return debugger.ErrNoSuchPoint
	case p.enabled == enabled:
		s.mu.Unlock()
		return nil
	case enabled && s.enabledOtherLocked(id):
		s.mu.Unlock()
		return ErrOneBreakpoint
	}
	p.enabled = enabled
	s.mu.Unlock()
	err := s.rearm(ctx)
	s.events.push(debugger.Event{Kind: debugger.EventPointsChanged})
	return err
}

// SetPointCondition accepts no condition but the empty one.
func (s *Session) SetPointCondition(_ context.Context, id int, cond string) error {
	s.mu.Lock()
	_, ok := s.points[id]
	s.mu.Unlock()
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	if strings.TrimSpace(cond) != "" {
		return ErrNoConditions
	}
	return nil
}

// SetPointIgnore sets how many hits go by before one stops.
func (s *Session) SetPointIgnore(id, n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.points[id]
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	p.ignore, p.hits = max(n, 0), 0
	return nil
}

// SetPointLog accepts no template but the empty one.
func (s *Session) SetPointLog(id int, template string) error {
	s.mu.Lock()
	_, ok := s.points[id]
	s.mu.Unlock()
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	if template != "" {
		return ErrNoLogpoints
	}
	return nil
}

// Points lists the breakpoints by id.
func (s *Session) Points() []debugger.Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]debugger.Point, 0, len(s.points))
	for _, p := range s.points {
		out = append(out, s.pointLocked(p))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---- what Xemu's monitor cannot do ----

// SaveSnapshot is not offered.
func (s *Session) SaveSnapshot(context.Context, string) error { return notHere("snapshots") }

// LoadSnapshot is not offered.
func (s *Session) LoadSnapshot(context.Context, string) error { return notHere("snapshots") }

// History is not offered.
func (s *Session) History(context.Context, int) (debugger.History, error) {
	return debugger.History{}, notHere("execution history")
}

// ResetStopwatch is not offered (no cycle counter).
func (s *Session) ResetStopwatch(context.Context) error { return notHere("the stopwatch") }

// MeasureFunction is not offered.
func (s *Session) MeasureFunction(context.Context, debugger.MeasureSpec) (debugger.MeasureResult, error) {
	return debugger.MeasureResult{}, notHere("function timing")
}

// StartWriteCount is not offered.
func (s *Session) StartWriteCount(context.Context, uint16, uint16) error {
	return notHere("write counts")
}

// WriteCounts is not offered.
func (s *Session) WriteCounts(context.Context) (*debugger.WriteCounts, error) {
	return nil, notHere("write counts")
}

// StopWriteCount is not offered.
func (s *Session) StopWriteCount(context.Context) (*debugger.WriteCounts, error) {
	return nil, notHere("write counts")
}

// ProfileStart is not offered.
func (s *Session) ProfileStart(context.Context) error { return notHere("the profiler") }

// ProfileCollect is not offered.
func (s *Session) ProfileCollect(context.Context, bool) (*profiler.Profile, error) {
	return nil, notHere("the profiler")
}

// CoverageCollect is not offered.
func (s *Session) CoverageCollect(context.Context) (*profiler.Profile, error) {
	return nil, notHere("code coverage")
}

// PrepareHistory is not offered.
func (s *Session) PrepareHistory(context.Context, int) (int, error) {
	return 0, notHere("execution history")
}

// CaptureVICFrame is not offered (the VIC-IV is not a VIC-II).
func (s *Session) CaptureVICFrame(context.Context, vicline.Options) (*vicline.Capture, error) {
	return nil, notHere("VIC frame capture")
}

// CaptureHistory is not offered.
func (s *Session) CaptureHistory(context.Context, int) (debugger.HistoryCapture, error) {
	return debugger.HistoryCapture{}, notHere("execution history")
}

// ---- events ----

// pump delivers events in order without blocking the session.
type pump struct {
	mu     sync.Mutex
	cond   *sync.Cond
	q      []debugger.Event
	closed bool
	out    chan debugger.Event
}

const maxQueued = 1024

func newPump() *pump {
	p := &pump{out: make(chan debugger.Event, 16)}
	p.cond = sync.NewCond(&p.mu)
	go p.run()
	return p
}

func (p *pump) push(ev debugger.Event) {
	p.mu.Lock()
	if !p.closed {
		if len(p.q) >= maxQueued {
			p.q = p.q[1:]
		}
		p.q = append(p.q, ev)
		p.cond.Signal()
	}
	p.mu.Unlock()
}

func (p *pump) close() {
	p.mu.Lock()
	p.closed = true
	p.cond.Broadcast()
	p.mu.Unlock()
}

func (p *pump) run() {
	for {
		p.mu.Lock()
		for len(p.q) == 0 && !p.closed {
			p.cond.Wait()
		}
		if len(p.q) == 0 {
			p.mu.Unlock()
			close(p.out)
			return
		}
		ev := p.q[0]
		p.q = p.q[1:]
		p.mu.Unlock()
		p.out <- ev
	}
}

// ---- the start of a fresh Xemu ----

// ProgramLoaded reports whether memory holds the program's first bytes
// (true when the session has no program to compare with).
func (s *Session) ProgramLoaded(ctx context.Context) (bool, error) {
	if len(s.opt.PRG) < 3 {
		return true, nil
	}
	load := uint16(s.opt.PRG[0]) | uint16(s.opt.PRG[1])<<8
	n := min(8, len(s.opt.PRG)-2, 0x10000-int(load))
	s.opMu.Lock()
	defer s.opMu.Unlock()
	mem, err := s.readCPUDirect(ctx, load, n)
	if err != nil {
		return false, err
	}
	s.overlay(0x7770000+uint32(load), mem)
	return s.holdsProgram(load, mem), nil
}

// onboardingText is "ONBOARDING" in screen codes: Xemu's first boot shows
// the MEGA65's onboarding utility, which waits for a key.
var onboardingText = []byte{15, 14, 2, 15, 1, 18, 4, 9, 14, 7}

// Onboarding reports whether the screen at $0400 shows the MEGA65's
// onboarding utility.
func (s *Session) Onboarding(ctx context.Context) (bool, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	scr, err := s.readCPUDirect(ctx, 0x0400, 80*25)
	if err != nil {
		return false, err
	}
	return bytes.Contains(scr, onboardingText), nil
}
