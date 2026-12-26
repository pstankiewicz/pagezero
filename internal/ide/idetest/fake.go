// Package idetest has a fake debugger session for the tests of packages ide
// and ui: it records what it is asked and lets a test make the program stop.
package idetest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"pagezero/internal/debugger"
	"pagezero/internal/profiler"
	"pagezero/internal/vice/binmon"
	"pagezero/internal/vicline"
)

// Session implements ide.DebugSession without a VICE.
type Session struct {
	mu     sync.Mutex
	calls  []string
	events chan debugger.Event
	state  debugger.State
	last   *debugger.Stop
	regs   debugger.Registers
	points []debugger.Point
	nextID int
	seq    uint64
	closed bool

	snaps map[string][0x10000]byte
	// Mem is the memory every read serves (all banks).
	Mem [0x10000]byte
	// ReadGate, when set, makes every ReadMemory block until it is closed.
	ReadGate chan struct{}
	// Fail, when set, is returned by the commands that talk to VICE.
	Fail error
	// WriteFailAt, when not 0, makes a memory write at that address fail
	// with WriteErr; RegFail, when set, is what SetRegister fails with. Set
	// them only while no job runs.
	WriteFailAt uint16
	WriteErr    error
	RegFail     error
	// Hist is the execution history History serves, oldest first; HistErr,
	// when set, is returned instead.
	Hist    []debugger.HistoryEntry
	HistErr error
	// MeasureRes and MeasureErr are what MeasureFunction returns. When
	// MeasureBlock is set it waits for that channel to close (or for its
	// context) first, so a test can cancel a measurement under way.
	MeasureRes   debugger.MeasureResult
	MeasureErr   error
	MeasureBlock chan struct{}
	// Prof is what ProfileCollect returns and ProfErr what the profiler
	// commands fail with (debugger.ErrUnsupported makes the IDE fall back to
	// sampling the CPU history). Capture is what CaptureHistory returns
	// (the same value every time) and CaptureErr what it fails with.
	Prof       *profiler.Profile
	ProfErr    error
	Capture    debugger.HistoryCapture
	CaptureErr error
	// VIC is what CaptureVICFrame returns (its Initial, Writes and Timing
	// are used) and VICErr what it fails with.
	VIC    *vicline.Capture
	VICErr error
	// The exact write count: WCErr is what StartWriteCount fails with,
	// WCCounts what the watchpoints counted (the test sets it), WCActive and
	// WCRange the watchpoints that are set.
	WCErr    error
	WCCounts []uint64
	WCActive bool
	WCStart  uint16
	WCEnd    uint16
	// LineStep makes CanStepLine true: the program is on a line of a language
	// with a line map.
	LineStep bool
	// Display is what Screen returns (a different picture each time when
	// ScreenFn is set) and ScreenErr what it fails with; Screens counts the
	// grabs.
	Display   binmon.Display
	ScreenFn  func(n int) binmon.Display
	ScreenErr error
	Screens   int
	// HaltPC is the PC WithHalted reports while the program runs (a stopped
	// program reports the PC of its stop).
	HaltPC uint16
}

// New returns a running session.
func New() *Session {
	return &Session{events: make(chan debugger.Event, 256), nextID: 1}
}

func (s *Session) record(format string, a ...any) {
	s.mu.Lock()
	s.calls = append(s.calls, fmt.Sprintf(format, a...))
	s.mu.Unlock()
}

// Calls returns what was asked so far, oldest first.
func (s *Session) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

// Count returns how many recorded calls start with prefix.
func (s *Session) Count(prefix string) int {
	n := 0
	for _, c := range s.Calls() {
		if len(c) >= len(prefix) && c[:len(prefix)] == prefix {
			n++
		}
	}
	return n
}

// StopAt makes the program stop, as VICE would report it.
func (s *Session) StopAt(pc uint16, reason debugger.Reason, file string, line int) {
	s.mu.Lock()
	s.seq++
	s.regs.PC = pc
	st := &debugger.Stop{Seq: s.seq, Reason: reason, PC: pc, Registers: s.regs, File: file, Line: line, HasLine: file != ""}
	s.last, s.state = st, debugger.Stopped
	s.sendLocked(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: st})
	s.mu.Unlock()
}

// StopCycles makes the program stop at pc with a cycle count: cycles is the
// stopwatch and since the cycles since the previous stop (0: no delta).
func (s *Session) StopCycles(pc uint16, cycles, since uint64) {
	s.mu.Lock()
	s.seq++
	s.regs.PC = pc
	st := &debugger.Stop{
		Seq: s.seq, Reason: debugger.ReasonBreakpoint, PC: pc, Registers: s.regs,
		Cycles: cycles, HasCycles: true, CyclesSince: since, HasSince: since != 0,
	}
	s.last, s.state = st, debugger.Stopped
	s.sendLocked(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: st})
	s.mu.Unlock()
}

// Log makes the session report a logpoint line, as VICE would.
func (s *Session) Log(message string) {
	s.mu.Lock()
	s.sendLocked(debugger.Event{Kind: debugger.EventLog, Message: message})
	s.mu.Unlock()
}

// SetRegs sets the registers served at the next stop.
func (s *Session) SetRegs(r debugger.Registers) {
	s.mu.Lock()
	s.regs = r
	s.mu.Unlock()
}

func (s *Session) resumeLocked() {
	s.state = debugger.Running
	s.sendLocked(debugger.Event{Kind: debugger.EventResumed, State: debugger.Running})
}

// sendLocked queues an event in the order of the state changes. The caller
// holds s.mu, which Close also takes, so an event is never sent on the closed
// channel; after Close it is dropped. The channel is large enough that a
// test cannot fill it, and a full one drops rather than block with the lock.
func (s *Session) sendLocked(ev debugger.Event) {
	if s.closed {
		return
	}
	select {
	case s.events <- ev:
	default:
	}
}

// Events implements ide.DebugSession.
func (s *Session) Events() <-chan debugger.Event { return s.events }

// State implements ide.DebugSession.
func (s *Session) State() debugger.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// LastStop implements ide.DebugSession.
func (s *Session) LastStop() *debugger.Stop {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Close implements ide.DebugSession.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.events)
	}
}

func (s *Session) cmd(name string, resume bool) error {
	// Recording the call and queueing the resume are one step: a test that
	// waits for the call and then stops the program must not see its stop
	// queued before the resume of the same command.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name)
	if s.Fail != nil {
		return s.Fail
	}
	if resume {
		s.resumeLocked()
	}
	return nil
}

// The commands.
func (s *Session) Continue(context.Context) error { return s.cmd("Continue", true) }
func (s *Session) Pause(context.Context) error    { return s.cmd("Pause", false) }
func (s *Session) StepInto(context.Context) error { return s.cmd("StepInto", true) }
func (s *Session) StepOver(context.Context) error { return s.cmd("StepOver", true) }
func (s *Session) StepOut(context.Context) error  { return s.cmd("StepOut", true) }
func (s *Session) StepLine(_ context.Context, mode debugger.StepMode) error {
	return s.cmd("StepLine "+string(mode), true)
}

// StopOnInterrupts implements ide.DebugSession.
func (s *Session) StopOnInterrupts(_ context.Context, want debugger.InterruptStops) error {
	return s.cmd(fmt.Sprintf("StopOnInterrupts brk=%t irq=%t nmi=%t", want.BRK, want.IRQ, want.NMI), false)
}

// RunToRaster implements ide.DebugSession.
func (s *Session) RunToRaster(_ context.Context, line int) error {
	return s.cmd(fmt.Sprintf("RunToRaster %d", line), true)
}

// StepFrame implements ide.DebugSession.
func (s *Session) StepFrame(context.Context) error { return s.cmd("StepFrame", true) }

// CanStepLine implements ide.DebugSession.
func (s *Session) CanStepLine() bool { return s.LineStep }

// ReadVariables implements ide.DebugSession: the bytes of Mem.
func (s *Session) ReadVariables(_ context.Context, specs []debugger.VarSpec) ([][]byte, error) {
	s.record("ReadVariables %d", len(specs))
	if s.Fail != nil {
		return nil, s.Fail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out [][]byte
	for _, v := range specs[:min(len(specs), debugger.MaxVariables)] {
		n := max(1, min(min(v.Size, debugger.MaxVariableBytes), 0x10000-int(v.Addr)))
		out = append(out, append([]byte(nil), s.Mem[v.Addr:int(v.Addr)+n]...))
	}
	return out, nil
}

func (s *Session) BasicStep(context.Context) error { return s.cmd("BasicStep", true) }
func (s *Session) RunTo(_ context.Context, addr uint16) error {
	return s.cmd(fmt.Sprintf("RunTo %04x", addr), true)
}
func (s *Session) RunToLine(_ context.Context, file string, line int) error {
	return s.cmd(fmt.Sprintf("RunToLine %s:%d", file, line), true)
}
func (s *Session) Autostart(_ context.Context, path string, opt debugger.AutostartOptions) error {
	// The preload goes in first, as with VICE.
	s.mu.Lock()
	for _, b := range opt.Preload {
		copy(s.Mem[b.Addr:], b.Data)
	}
	s.mu.Unlock()
	// A PRG is put into Mem at its load address, as VICE injects it.
	if strings.EqualFold(filepath.Ext(path), ".prg") {
		if data, err := os.ReadFile(path); err == nil && len(data) > 2 {
			load := int(data[0]) | int(data[1])<<8
			s.mu.Lock()
			copy(s.Mem[load:], data[2:])
			s.mu.Unlock()
		}
	}
	return s.cmd("Autostart", false)
}

// KeyboardFeed records the text typed into the machine.
func (s *Session) KeyboardFeed(_ context.Context, text string) error {
	return s.cmd(fmt.Sprintf("KeyboardFeed %q", text), false)
}

func (s *Session) Reset(_ context.Context, hard bool) error {
	return s.cmd(fmt.Sprintf("Reset hard=%v", hard), false)
}
func (s *Session) StopOnBasicError(_ context.Context, on bool) error {
	return s.cmd(fmt.Sprintf("StopOnBasicError %v", on), false)
}

// Registers implements ide.DebugSession.
func (s *Session) Registers() (debugger.Registers, debugger.RegChanged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != debugger.Stopped {
		return debugger.Registers{}, debugger.RegChanged{}, debugger.ErrNotStopped
	}
	return s.regs, debugger.RegChanged{A: true}, nil
}

// SetRegister implements ide.DebugSession.
func (s *Session) SetRegister(_ context.Context, name string, value uint16) error {
	s.record("SetRegister %s %d", name, value)
	if s.RegFail != nil {
		return s.RegFail
	}
	return s.Fail
}

// ReadMemory implements ide.DebugSession.
func (s *Session) ReadMemory(_ context.Context, bank string, addr uint16, n int) (debugger.MemoryView, error) {
	s.record("ReadMemory %s %04x %d", bank, addr, n)
	if g := s.ReadGate; g != nil {
		<-g // a slow monitor: ignores the context until released
	}
	if s.Fail != nil {
		return debugger.MemoryView{}, s.Fail
	}
	if n <= 0 || int(addr)+n > 0x10000 {
		return debugger.MemoryView{}, fmt.Errorf("idetest: bad read %04x+%d", addr, n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data := append([]byte(nil), s.Mem[addr:int(addr)+n]...)
	return debugger.MemoryView{Bank: bank, Addr: addr, Data: data, Changed: make([]bool, n)}, nil
}

// WriteMemory implements ide.DebugSession.
func (s *Session) WriteMemory(_ context.Context, bank string, addr uint16, data []byte) error {
	s.record("WriteMemory %s %04x % x", bank, addr, data)
	if s.Fail != nil {
		return s.Fail
	}
	if s.WriteFailAt != 0 && s.WriteFailAt == addr {
		return s.WriteErr
	}
	s.mu.Lock()
	copy(s.Mem[addr:], data)
	s.mu.Unlock()
	return nil
}

// WithHalted implements ide.DebugSession: the job reads and writes Mem; its
// writes are recorded like WriteMemory's.
func (s *Session) WithHalted(_ context.Context, f func(debugger.Halted) error) error {
	s.record("WithHalted")
	if s.Fail != nil {
		return s.Fail
	}
	return f(held{s})
}

type held struct{ s *Session }

func (h held) PC() (uint16, error) {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	if h.s.state == debugger.Stopped && h.s.last != nil {
		return h.s.last.PC, nil
	}
	return h.s.HaltPC, nil
}

func (h held) Read(bank string, addr uint16, n int) ([]byte, error) {
	v, err := h.s.ReadMemory(context.Background(), bank, addr, n)
	return v.Data, err
}

func (h held) Write(bank string, addr uint16, data []byte) error {
	return h.s.WriteMemory(context.Background(), bank, addr, data)
}

// SetDebugInfo implements ide.DebugSession.
func (s *Session) SetDebugInfo(lines, basic debugger.Lines, _ *debugger.LineTable) {
	s.record("SetDebugInfo lines=%t basic=%t", lines != nil, basic != nil)
}

// SaveSnapshot implements ide.DebugSession: it writes a small file, so that
// the snapshot store has something to list, and keeps a copy of Mem under
// the path for LoadSnapshot.
func (s *Session) SaveSnapshot(_ context.Context, path string) error {
	s.record("SaveSnapshot %s", filepath.Base(path))
	if s.Fail != nil {
		return s.Fail
	}
	if len(path) > binmon.MaxFileName {
		return binmon.ErrFileName // what the real monitor says
	}
	s.mu.Lock()
	mem := s.Mem
	if s.snaps == nil {
		s.snaps = map[string][0x10000]byte{}
	}
	// The file names the memory it holds, so that a moved or copied file
	// restores it too.
	key := fmt.Sprintf("VICE Snapshot File\x1a%d", len(s.snaps))
	s.snaps[key] = mem
	s.mu.Unlock()
	return os.WriteFile(path, []byte(key), 0o600)
}

// LoadSnapshot implements ide.DebugSession: Mem is what it was when the
// snapshot was saved.
func (s *Session) LoadSnapshot(_ context.Context, path string) error {
	s.record("LoadSnapshot %s", filepath.Base(path))
	if s.Fail != nil {
		return s.Fail
	}
	if len(path) > binmon.MaxFileName {
		return binmon.ErrFileName
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if m, ok := s.snaps[string(b)]; ok {
		s.Mem = m
	}
	s.mu.Unlock()
	return nil
}

// CallStack implements ide.DebugSession.
func (s *Session) CallStack(context.Context) ([]debugger.Frame, error) {
	s.record("CallStack")
	return nil, s.Fail
}

// History implements ide.DebugSession. It serves Hist (the last n entries)
// at the current stop, or HistErr.
func (s *Session) History(_ context.Context, n int) (debugger.History, error) {
	s.record("History %d", n)
	if s.Fail != nil {
		return debugger.History{}, s.Fail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.HistErr != nil {
		return debugger.History{}, s.HistErr
	}
	h := s.Hist
	if len(h) > n {
		h = h[len(h)-n:]
	}
	var seq uint64
	if s.last != nil {
		seq = s.last.Seq
	}
	return debugger.History{Seq: seq, Entries: append([]debugger.HistoryEntry(nil), h...)}, nil
}

// ResetStopwatch implements ide.DebugSession.
func (s *Session) ResetStopwatch(context.Context) error { return s.cmd("ResetStopwatch", false) }

// MeasureFunction implements ide.DebugSession.
func (s *Session) MeasureFunction(ctx context.Context, spec debugger.MeasureSpec) (debugger.MeasureResult, error) {
	s.record("MeasureFunction %04x size=%d calls=%d", spec.Entry, spec.Size, spec.Calls)
	s.mu.Lock()
	block, res, err := s.MeasureBlock, s.MeasureRes, s.MeasureErr
	s.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return debugger.MeasureResult{}, ctx.Err()
		}
	}
	return res, err
}

// StartWriteCount implements ide.DebugSession.
func (s *Session) StartWriteCount(_ context.Context, start, end uint16) error {
	s.record("StartWriteCount %04x-%04x", start, end)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.WCErr != nil {
		return s.WCErr
	}
	s.WCActive, s.WCStart, s.WCEnd = true, start, end
	s.WCCounts = make([]uint64, int(end)-int(start)+1)
	return nil
}

// SetWriteCounts sets what the watchpoints have counted.
func (s *Session) SetWriteCounts(c ...uint64) {
	s.mu.Lock()
	s.WCCounts = c
	s.mu.Unlock()
}

// MemBytes returns a copy of n bytes of Mem at addr, read under the lock.
func (s *Session) MemBytes(addr uint16, n int) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.Mem[int(addr):min(int(addr)+n, len(s.Mem))]...)
}

// DropWriteCount forgets the count as the debugger does when a new emulator
// refuses its watchpoints: WriteCounts then returns nil.
func (s *Session) DropWriteCount() {
	s.mu.Lock()
	s.WCActive = false
	s.mu.Unlock()
}

// WriteCountActive reports whether the watchpoints are set.
func (s *Session) WriteCountActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.WCActive
}

// WriteCountStart is the first address of the watched range.
func (s *Session) WriteCountStart() uint16 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.WCStart
}

func (s *Session) wcLocked() *debugger.WriteCounts {
	if !s.WCActive {
		return nil
	}
	return &debugger.WriteCounts{Start: s.WCStart, Counts: append([]uint64(nil), s.WCCounts...)}
}

// WriteCounts implements ide.DebugSession.
func (s *Session) WriteCounts(context.Context) (*debugger.WriteCounts, error) {
	s.record("WriteCounts")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wcLocked(), nil
}

// StopWriteCount implements ide.DebugSession.
func (s *Session) StopWriteCount(context.Context) (*debugger.WriteCounts, error) {
	s.record("StopWriteCount")
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.wcLocked()
	s.WCActive = false
	return out, nil
}

// ProfileStart implements ide.DebugSession.
func (s *Session) ProfileStart(context.Context) error {
	s.record("ProfileStart")
	return s.ProfErr
}

// ProfileCollect implements ide.DebugSession.
func (s *Session) ProfileCollect(_ context.Context, stop bool) (*profiler.Profile, error) {
	s.record("ProfileCollect stop=%v", stop)
	if s.ProfErr != nil {
		return nil, s.ProfErr
	}
	return s.Prof, nil
}

// CoverageCollect implements ide.DebugSession.
func (s *Session) CoverageCollect(context.Context) (*profiler.Profile, error) {
	s.record("CoverageCollect")
	if s.ProfErr != nil {
		return nil, s.ProfErr
	}
	return s.Prof, nil
}

// PrepareHistory implements ide.DebugSession.
func (s *Session) PrepareHistory(_ context.Context, want int) (int, error) {
	s.record("PrepareHistory %d", want)
	return want, nil
}

// CaptureHistory implements ide.DebugSession.
func (s *Session) CaptureHistory(_ context.Context, n int) (debugger.HistoryCapture, error) {
	s.record("CaptureHistory %d", n)
	if s.CaptureErr != nil {
		return debugger.HistoryCapture{}, s.CaptureErr
	}
	return s.Capture, nil
}

// CaptureVICFrame implements ide.DebugSession: it serves VIC (a copy, as the
// IDE annotates what it gets), or VICErr.
func (s *Session) CaptureVICFrame(_ context.Context, opt vicline.Options) (*vicline.Capture, error) {
	s.record("CaptureVICFrame %dx%d", opt.Timing.Lines, opt.Timing.CyclesPerLine)
	if s.VICErr != nil {
		return nil, s.VICErr
	}
	if s.VIC == nil {
		return nil, nil
	}
	c := *s.VIC
	c.Writes = append([]vicline.Write(nil), s.VIC.Writes...)
	vicline.Build(&c)
	return &c, nil
}

// AddBreakpoint implements ide.DebugSession.
func (s *Session) AddBreakpoint(_ context.Context, spec debugger.BreakpointSpec) (debugger.Point, error) {
	s.record("AddBreakpoint %s:%d basic=%v cond=%q ignore=%d log=%q off=%v addr=$%04X", spec.File, spec.Line, spec.Basic, spec.Condition, spec.Ignore, spec.Log, spec.Disabled, spec.Addr)
	if spec.Space != 0 {
		s.record("AddBreakpoint space=%d", spec.Space)
	}
	if s.Fail != nil {
		return debugger.Point{}, s.Fail
	}
	if _, err := binmon.ValidateCondition(spec.Condition); err != nil { // as the real session
		return debugger.Point{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := debugger.Point{ID: s.nextID, File: spec.File, Line: spec.Line, Condition: spec.Condition, Ignore: spec.Ignore, Log: spec.Log, Enabled: !spec.Disabled}
	s.nextID++
	s.points = append(s.points, p)
	return p, nil
}

// AddWatchpoint implements ide.DebugSession.
func (s *Session) AddWatchpoint(_ context.Context, spec debugger.WatchSpec) (debugger.Point, error) {
	s.record("AddWatchpoint %04x+%d mode=%d", spec.Addr, spec.Len, spec.Mode)
	if s.Fail != nil {
		return debugger.Point{}, s.Fail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := debugger.Point{ID: s.nextID, Kind: debugger.PointWatch, Start: spec.Addr, End: spec.Addr + uint16(max(spec.Len, 1)-1), Mode: spec.Mode, Enabled: true}
	s.nextID++
	s.points = append(s.points, p)
	return p, nil
}

// AddBasicVarWatch implements ide.DebugSession.
func (s *Session) AddBasicVarWatch(_ context.Context, spec debugger.BasicVarSpec) (debugger.Point, error) {
	s.record("AddBasicVarWatch %s", spec.Var)
	if s.Fail != nil {
		return debugger.Point{}, s.Fail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := debugger.Point{ID: s.nextID, Kind: debugger.PointBasicVar, Var: spec.Var, Enabled: true}
	s.nextID++
	s.points = append(s.points, p)
	return p, nil
}

func (s *Session) edit(id int, f func(p *debugger.Point)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.points {
		if s.points[i].ID == id {
			f(&s.points[i])
			return nil
		}
	}
	return debugger.ErrNoSuchPoint
}

// RemovePoint implements ide.DebugSession.
func (s *Session) RemovePoint(_ context.Context, id int) error {
	s.record("RemovePoint %d", id)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.points {
		if s.points[i].ID == id {
			s.points = append(s.points[:i], s.points[i+1:]...)
			return nil
		}
	}
	return debugger.ErrNoSuchPoint
}

// SetPointEnabled implements ide.DebugSession.
func (s *Session) SetPointEnabled(_ context.Context, id int, on bool) error {
	s.record("SetPointEnabled %d %v", id, on)
	return s.edit(id, func(p *debugger.Point) { p.Enabled = on })
}

// SetPointCondition implements ide.DebugSession.
func (s *Session) SetPointCondition(_ context.Context, id int, cond string) error {
	s.record("SetPointCondition %d %q", id, cond)
	if _, err := binmon.ValidateCondition(cond); err != nil { // as the real session
		return err
	}
	return s.edit(id, func(p *debugger.Point) { p.Condition = cond })
}

// SetPointIgnore implements ide.DebugSession.
func (s *Session) SetPointIgnore(id, n int) error {
	s.record("SetPointIgnore %d %d", id, n)
	return s.edit(id, func(p *debugger.Point) { p.Ignore = n })
}

// SetPointLog implements ide.DebugSession.
func (s *Session) SetPointLog(id int, template string) error {
	s.record("SetPointLog %d %q", id, template)
	if template != "" {
		if err := debugger.ValidateLogTemplate(template); err != nil { // as the real session
			return err
		}
	}
	return s.edit(id, func(p *debugger.Point) { p.Log = template })
}

// Points implements ide.DebugSession.
func (s *Session) Points() []debugger.Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]debugger.Point(nil), s.points...)
}

// Screen grabs the screen: Display, or what ScreenFn makes for the n-th grab.
func (s *Session) Screen(ctx context.Context) (binmon.Display, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ScreenErr != nil {
		return binmon.Display{}, s.ScreenErr
	}
	s.Screens++
	if s.ScreenFn != nil {
		return s.ScreenFn(s.Screens), nil
	}
	return s.Display, nil
}
