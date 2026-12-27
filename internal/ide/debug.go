package ide

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/machine"
	"pagezero/internal/profiler"
	"pagezero/internal/vicline"
	"pagezero/internal/xmega65"
)

// DebugSession is what the IDE needs from a debugger session;
// *debugger.Session implements it and tests supply a fake.
type DebugSession interface {
	Events() <-chan debugger.Event
	State() debugger.State
	LastStop() *debugger.Stop
	Close()

	Continue(ctx context.Context) error
	Pause(ctx context.Context) error
	StepInto(ctx context.Context) error
	StepOver(ctx context.Context) error
	StepOut(ctx context.Context) error
	StepLine(ctx context.Context, mode debugger.StepMode) error
	CanStepLine() bool
	ReadVariables(ctx context.Context, specs []debugger.VarSpec) ([][]byte, error)
	BasicStep(ctx context.Context) error
	RunTo(ctx context.Context, addr uint16) error
	RunToLine(ctx context.Context, file string, line int) error
	Autostart(ctx context.Context, path string, opt debugger.AutostartOptions) error
	// Reset resets the machine; a cartridge debug session starts its
	// program this way, after the breakpoints are set.
	Reset(ctx context.Context, hard bool) error
	StopOnBasicError(ctx context.Context, on bool) error
	// StopOnInterrupts picks the interrupt entries (BRK, IRQ, NMI) that stop
	// the program; RunToRaster runs until the raster reaches a line and
	// StepFrame until the next frame.
	StopOnInterrupts(ctx context.Context, want debugger.InterruptStops) error
	RunToRaster(ctx context.Context, line int) error
	StepFrame(ctx context.Context) error

	Registers() (debugger.Registers, debugger.RegChanged, error)
	SetRegister(ctx context.Context, name string, value uint16) error
	ReadMemory(ctx context.Context, bank string, addr uint16, n int) (debugger.MemoryView, error)
	WriteMemory(ctx context.Context, bank string, addr uint16, data []byte) error
	// WithHalted runs a short job while the CPU is held (Apply Changes reads the
	// PC and memory and writes the changes in one pause).
	WithHalted(ctx context.Context, f func(debugger.Halted) error) error
	// SetDebugInfo replaces the source information after Apply Changes.
	SetDebugInfo(lines, basic debugger.Lines, table *debugger.LineTable)
	// SaveSnapshot and LoadSnapshot save and restore the state of VICE in a
	// file at an absolute path.
	SaveSnapshot(ctx context.Context, path string) error
	LoadSnapshot(ctx context.Context, path string) error
	CallStack(ctx context.Context) ([]debugger.Frame, error)
	History(ctx context.Context, n int) (debugger.History, error)
	ResetStopwatch(ctx context.Context) error
	MeasureFunction(ctx context.Context, spec debugger.MeasureSpec) (debugger.MeasureResult, error)
	// StartWriteCount counts the stores to a small range exactly with
	// non-stopping watchpoints; WriteCounts reads the counts and
	// StopWriteCount removes the watchpoints and returns the counts.
	StartWriteCount(ctx context.Context, start, end uint16) error
	WriteCounts(ctx context.Context) (*debugger.WriteCounts, error)
	StopWriteCount(ctx context.Context) (*debugger.WriteCounts, error)
	ProfileStart(ctx context.Context) error
	ProfileCollect(ctx context.Context, stop bool) (*profiler.Profile, error)
	CoverageCollect(ctx context.Context) (*profiler.Profile, error)
	PrepareHistory(ctx context.Context, want int) (int, error)
	// CaptureVICFrame records one frame of VIC-II register writes.
	CaptureVICFrame(ctx context.Context, opt vicline.Options) (*vicline.Capture, error)
	CaptureHistory(ctx context.Context, n int) (debugger.HistoryCapture, error)

	AddBreakpoint(ctx context.Context, spec debugger.BreakpointSpec) (debugger.Point, error)
	AddWatchpoint(ctx context.Context, spec debugger.WatchSpec) (debugger.Point, error)
	AddBasicVarWatch(ctx context.Context, spec debugger.BasicVarSpec) (debugger.Point, error)
	RemovePoint(ctx context.Context, id int) error
	SetPointEnabled(ctx context.Context, id int, enabled bool) error
	SetPointCondition(ctx context.Context, id int, cond string) error
	SetPointIgnore(id, n int) error
	SetPointLog(id int, template string) error
	Points() []debugger.Point
}

var (
	_ DebugSession = (*debugger.Session)(nil)
	_ DebugSession = (*xmega65.Session)(nil)
)

// Timeouts of the debugger calls made for the UI. They are above the
// debugger's own per-command limit, so a stuck VICE ends in an error message.
const (
	callTimeout  = 15 * time.Second
	maxLogLines  = 200
	maxLogLength = 300
)

// DebugStatus is a snapshot of the debug session, part of [Status].
type DebugStatus struct {
	Active bool // a session exists
	State  debugger.State
	Stop   *debugger.Stop // the last stop; nil before the first
	// Gen grows when what the panels show must be read again: at every stop
	// and after the user changed a register or memory.
	Gen uint64
	// Restarts counts the restarts of the program inside this session: what
	// the user did to the old run (memory edits) does not carry over.
	Restarts uint64
	Basic    bool // a BASIC program: stepping goes by BASIC line
	// Builtin: the session debugs the built-in emulator's machine, which
	// lacks the VICE-only tools (rewind, snapshots, the profiler...).
	Builtin bool
	Err     string // the last problem a command ran into, raw (clipped), for a tooltip and MCP
	// ErrKey is the id of the translated sentence for Err (debugErrKey);
	// ErrCause is the error itself. Both are empty with Err.
	ErrKey   string
	ErrCause error
	Logs     int // number of logpoint lines so far
	// Stops are the interrupt entries the program stops at.
	Stops debugger.InterruptStops
	// Timing is the video timing the cycle counts are converted with.
	Timing machine.Timing
	// Measure is the function measurement: running, or the last result.
	Measure MeasureState
	// Profile and Timeline are the profiler and the raster timeline.
	Profile  ProfileState
	Timeline TimelineState
	// Coverage is the code coverage run.
	Coverage CoverageState
	// VIC is the VIC-II frame view.
	VIC VICState
	// RewindErr is why the last rewind command failed (see Debug.StepBack).
	RewindErr error
}

// Stopped reports whether the program is stopped and can be inspected.
func (s DebugStatus) Stopped() bool { return s.Active && s.State == debugger.Stopped }

// Debug is one debugging session as the UI sees it: the commands, the state
// as of the last event, and what the panels read at a stop. All its methods
// that talk to VICE run in the background and are safe to call from the UI
// goroutine; none blocks.
type Debug struct {
	sess   DebugSession
	bps    *Breakpoints
	gate   syncGate                       // breakpoint syncs before run commands (syncgate.go)
	runs   syncGate                       // run commands asked for and not yet sent (doRun)
	infoP  atomic.Pointer[debuginfo.Info] // see dinfo; replaced by Apply Changes
	basic  bool
	notify func() // the controller publishes the new status

	wmu     sync.Mutex // the memory writes wait here, in the order they were asked for
	wqueue  memQueue
	wactive bool
	// regmu guards regLast: the done channel of the latest register write,
	// so register writes reach the machine in the order they were made.
	regmu   sync.Mutex
	regLast chan struct{}

	mu         sync.Mutex
	state      debugger.State
	stop       *debugger.Stop
	gen        uint64
	restarts   uint64 // the program was started again inside this session (restartDebug)
	err        string
	errKey     string
	errCause   error
	logs       []string
	logTotal   uint64 // logpoint lines ever written (logs keeps the newest)
	closed     bool
	charROM    []byte
	histN      int          // instructions of history to read; 0: the default
	hist       historyCache // the history read for the current stop
	stops      debugger.InterruptStops
	stopMu     sync.Mutex // serialises ToggleStopOn
	temp       int        // id of the one-shot breakpoint of a BASIC run to cursor, or 0
	timing     machine.Timing
	mach       machine.Profile // the project's machine: its I/O chips for the I/O panel
	guest      bool            // a guest language: no drive debugging
	builtin    bool            // the built-in emulator's machine, not VICE
	meas       MeasureState
	measN      int
	measCancel context.CancelFunc
	prof       profState
	tline      timelineState
	cov        covState
	vic        vicDebugState
	rwErr      error      // why the last rewind command failed; cleared when the CPU runs
	watches    *Watches   // the project's watch expressions, or nil
	marks      *DataMarks // the project's data marks, or nil
	memo       watchMemo
	heat       heatState

	syncMu  sync.Mutex
	applied map[int]*applied // store id → what the session holds

	wg sync.WaitGroup
}

type applied struct {
	point    int
	cond     string
	ignore   int
	log      string
	disabled bool
	unit     int // the drive the point is in, 0 for the computer
}

// newDebug wraps an attached session; call start to read its events.
func newDebug(sess DebugSession, bps *Breakpoints, info *debuginfo.Info, basic bool, notify func()) *Debug {
	if notify == nil {
		notify = func() {}
	}
	d := &Debug{sess: sess, bps: bps, basic: basic, notify: notify, state: sess.State(), applied: map[int]*applied{}, timing: machine.Default().PAL, mach: machine.Default()}
	d.infoP.Store(info)
	d.stop = sess.LastStop()
	if b, ok := sess.(builtinSession); ok {
		d.builtin = b.Builtin()
	}
	return d
}

// start begins reading the session's events. It is separate from newDebug so
// that the notify function can refer to the finished Debug.
func (d *Debug) start() {
	d.wg.Add(1)
	go d.events()
}

// Status returns the current snapshot.
func (d *Debug) Status() DebugStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	ds := DebugStatus{
		Active: !d.closed, State: d.state, Stop: d.stop, Gen: d.gen, Restarts: d.restarts, Basic: d.basic, Builtin: d.builtin, Err: d.err, ErrKey: d.errKey, ErrCause: d.errCause, Logs: len(d.logs), Stops: d.stops,
		Timing: d.timing, Measure: d.meas,
		Profile: d.profileStateLocked(), Timeline: d.timelineStateLocked(), Coverage: d.coverageStateLocked(), VIC: d.vicStateLocked(),
		RewindErr: d.rwErr,
	}
	// A result is fresh while the stop it ended at is the current one.
	ds.Measure.Fresh = ds.Measure.Done && d.stop != nil && d.stop.Seq == ds.Measure.Seq
	return ds
}

// Logs returns the logpoint output so far, oldest first.
func (d *Debug) Logs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.logs...)
}

// LogsSince returns the logpoint lines written after the first n ever
// written (those the window of Logs still holds) and the number written so
// far; pass that number to the next call. A reader that polls often sees
// every line once.
func (d *Debug) LogsSince(n uint64) ([]string, uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	first := d.logTotal - uint64(len(d.logs))
	if n < first {
		n = first
	}
	if n >= d.logTotal {
		return nil, d.logTotal
	}
	return append([]string(nil), d.logs[n-first:]...), d.logTotal
}

// Info is the debug information of the build being debugged; nil for none.
func (d *Debug) Info() *debuginfo.Info { return d.dinfo() }

func (d *Debug) dinfo() *debuginfo.Info { return d.infoP.Load() }

// Builtin reports whether the session debugs the built-in emulator's
// machine (not VICE).
func (d *Debug) Builtin() bool { return d.builtin }

// Basic reports whether the program is a BASIC program.
func (d *Debug) Basic() bool { return d.basic }

// MachineID is the id of the project's machine ("c64").
func (d *Debug) MachineID() string { return d.mach.ID }

func (d *Debug) events() {
	defer d.wg.Done()
	defer func() { _ = recover() }() // a bug in event handling must not take the IDE down
	for ev := range d.sess.Events() {
		d.mu.Lock()
		switch ev.Kind {
		case debugger.EventStopped:
			d.state, d.stop = ev.State, ev.Stop
			d.gen++
		case debugger.EventResumed:
			d.state = debugger.Running
			d.setErrLocked(nil)
			d.rwErr = nil
		case debugger.EventExited:
			d.state = debugger.Exited
			d.gen++
		case debugger.EventLog:
			d.logs = append(d.logs, clip(ev.Message))
			d.logTotal++
			if n := len(d.logs); n > maxLogLines {
				d.logs = append([]string(nil), d.logs[n-maxLogLines:]...)
			}
		case debugger.EventError:
			if ev.Err != nil {
				d.setErrLocked(ev.Err)
			}
		}
		temp := d.temp
		stopped := ev.Kind == debugger.EventStopped
		d.mu.Unlock()
		if stopped && temp != 0 {
			go d.dropTemp(temp)
		}
		d.notify()
	}
}

// clip caps a message at maxLogLength bytes. A cut one ends with an ellipsis
// and is cut on a character boundary, so no broken UTF-8 byte is left.
func clip(s string) string {
	if len(s) <= maxLogLength {
		return s
	}
	const ellipsis = "…"
	n := maxLogLength - len(ellipsis)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + ellipsis
}

func (d *Debug) dropTemp(id int) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	_ = d.sess.RemovePoint(ctx, id)
	d.mu.Lock()
	if d.temp == id {
		d.temp = 0
	}
	d.mu.Unlock()
}

// Close ends the debugger session (not the emulator).
func (d *Debug) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	d.mu.Unlock()
	d.CancelMeasure()
	d.CancelVIC()
	d.cancelProfiling()
	d.WatchChanges(false)
	d.stopWrites() // the watchpoints must not outlive the session
	d.sess.Close()
	d.wg.Wait()
}

func (d *Debug) fail(err error) {
	if err == nil || errors.Is(err, debugger.ErrNotStopped) || errors.Is(err, debugger.ErrNotRunning) {
		return
	}
	d.mu.Lock()
	d.setErrLocked(err)
	d.mu.Unlock()
	d.notify()
}

// setErrLocked records the problem for the status: the raw text, clipped,
// and the sentence it maps to; nil clears it. The caller holds d.mu.
func (d *Debug) setErrLocked(err error) {
	if err == nil {
		d.err, d.errKey, d.errCause = "", "", nil
		return
	}
	d.err, d.errKey, d.errCause = clip(err.Error()), debugErrKey(err), err
}

// lastErr is the error the status shows, or nil.
func (d *Debug) lastErr() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.errCause
}

// do runs f in the background with a timeout; a failure goes to the status.
func (d *Debug) do(f func(ctx context.Context) error) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				d.fail(fmt.Errorf("internal error: %v", r))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		d.fail(f(ctx))
	}()
}

// writeOrdered queues a memory write; one goroutine takes the writes one
// after the other, so they reach the machine in the order they were made.
// Waiting writes to the same bytes are merged (the last values win); a write
// that does not fit in the queue is refused and the status says so.
func (d *Debug) writeOrdered(addr uint16, data []byte) {
	d.wmu.Lock()
	if err := d.wqueue.add(addr, data); err != nil {
		d.wmu.Unlock()
		d.fail(err)
		return
	}
	start := !d.wactive
	d.wactive = true
	d.wmu.Unlock()
	if !start {
		return
	}
	go func() {
		for {
			d.wmu.Lock()
			job, ok := d.wqueue.next()
			if !ok {
				d.wactive = false
				d.wmu.Unlock()
				return
			}
			d.wmu.Unlock()
			func() {
				defer func() {
					if r := recover(); r != nil {
						d.fail(fmt.Errorf("internal error: %v", r))
					}
				}()
				ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
				defer cancel()
				d.fail(d.writeJob(ctx, job))
			}()
		}
	}()
}

// ---- running ----

// Continue lets the program run.
func (d *Debug) Continue() {
	if ds, ok := d.onDrive(); ok {
		d.doRun(ds.DriveContinue)
		return
	}
	d.doRun(d.sess.Continue)
}

// Pause stops the running program; during a measurement it cancels it. A
// run command outstanding when the pause goroutine looks (Continue, a step;
// also one asked for just after Pause) reaches the session first: otherwise the pause could find the program still stopped, do
// nothing, and the program would run on once that command arrived.
func (d *Debug) Pause() {
	if d.CancelMeasure() {
		return
	}
	d.do(func(ctx context.Context) error {
		d.runs.wait(ctx)
		pctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		return d.sess.Pause(pctx)
	})
}

// StepOver runs one instruction (a JSR as a whole), one BASIC line, or, on a
// line of a language with a line map (C, Prog8), one source line.
func (d *Debug) StepOver() {
	if d.driveStep(debugger.StepOver) {
		return
	}
	switch {
	case d.basic:
		d.doRun(d.sess.BasicStep)
	case d.sess.CanStepLine():
		d.stepLine(debugger.StepOver)
	default:
		d.doRun(d.sess.StepOver)
	}
}

// StepInto runs one instruction, one BASIC line, or one source line (into a
// function of the program, not into library code).
func (d *Debug) StepInto() {
	if d.driveStep(debugger.StepInto) {
		return
	}
	switch {
	case d.basic:
		d.doRun(d.sess.BasicStep)
	case d.sess.CanStepLine():
		d.stepLine(debugger.StepInto)
	default:
		d.doRun(d.sess.StepInto)
	}
}

// StepOut runs until the current subroutine returns (on a source line: into
// the caller's line); in BASIC, one line.
func (d *Debug) StepOut() {
	if d.driveStep(debugger.StepOut) {
		return
	}
	switch {
	case d.basic:
		d.doRun(d.sess.BasicStep)
	case d.sess.CanStepLine():
		d.stepLine(debugger.StepOut)
	default:
		d.doRun(d.sess.StepOut)
	}
}

// StepInstruction runs exactly one instruction, into a call or over it (a JSR
// as a whole), even where Step Over and Step Into would go by source line.
// In a BASIC program it is the same as the line steps. The debug adapter uses
// it for the instruction granularity of a step.
func (d *Debug) StepInstruction(over bool) {
	mode := debugger.StepInto
	if over {
		mode = debugger.StepOver
	}
	if d.driveStep(mode) {
		return
	}
	switch {
	case d.basic:
		d.doRun(d.sess.BasicStep)
	case over:
		d.doRun(d.sess.StepOver)
	default:
		d.doRun(d.sess.StepInto)
	}
}

func (d *Debug) stepLine(mode debugger.StepMode) {
	d.doRun(func(ctx context.Context) error { return d.sess.StepLine(ctx, mode) })
}

// RunToLine runs until the line is reached (run to cursor).
func (d *Debug) RunToLine(file string, line int) {
	if ds, ok := d.driveSess(); ok && !d.basic && d.bps != nil && d.bps.lineUnitOf(file) != 0 {
		// A line of drive code: run the drive to it.
		d.doRun(func(ctx context.Context) error { return ds.DriveRunToLine(ctx, file, line) })
		return
	}
	if !d.basic {
		d.doRun(func(ctx context.Context) error { return d.sess.RunToLine(ctx, file, line) })
		return
	}
	// BASIC: a one-shot breakpoint on the line, removed at the next stop.
	d.doRun(func(ctx context.Context) error {
		p, err := d.sess.AddBreakpoint(ctx, debugger.BreakpointSpec{File: file, Line: line, Basic: true})
		if err != nil {
			return err
		}
		d.mu.Lock()
		d.temp = p.ID
		d.mu.Unlock()
		return d.sess.Continue(ctx)
	})
}

// StepFrame runs the program until the next frame (the raster comes round to
// its line again) and stops there.
func (d *Debug) StepFrame() { d.doRun(d.sess.StepFrame) }

// RunToRaster runs until the raster beam reaches a line (0 to 511).
func (d *Debug) RunToRaster(line int) {
	d.doRun(func(ctx context.Context) error { return d.sess.RunToRaster(ctx, line) })
}

// InterruptKind names an interrupt entry the program can stop at.
type InterruptKind int

// The interrupt entries.
const (
	InterruptBRK InterruptKind = iota
	InterruptIRQ
	InterruptNMI
)

// ToggleStopOn turns the stop at an interrupt entry on or off. The setting
// changes only when the debugger took it.
func (d *Debug) ToggleStopOn(k InterruptKind) {
	d.do(func(ctx context.Context) error {
		d.stopMu.Lock() // one change at a time: each starts from the last one
		defer d.stopMu.Unlock()
		d.mu.Lock()
		want := d.stops
		d.mu.Unlock()
		switch k {
		case InterruptBRK:
			want.BRK = !want.BRK
		case InterruptIRQ:
			want.IRQ = !want.IRQ
		case InterruptNMI:
			want.NMI = !want.NMI
		}
		if err := d.sess.StopOnInterrupts(ctx, want); err != nil {
			return err
		}
		d.mu.Lock()
		d.stops = want
		d.mu.Unlock()
		d.notify()
		return nil
	})
}

// RunToAddr runs until the CPU reaches addr.
func (d *Debug) RunToAddr(addr uint16) {
	if ds, ok := d.onDrive(); ok {
		d.doRun(func(ctx context.Context) error { return ds.DriveRunTo(ctx, addr) })
		return
	}
	d.doRun(func(ctx context.Context) error { return d.sess.RunTo(ctx, addr) })
}

// ---- editing what the panels show ----

// SetRegister changes a register of the stopped CPU (A, X, Y, SP, PC, P).
func (d *Debug) SetRegister(name string, value uint16) {
	done := make(chan struct{})
	d.regmu.Lock()
	prev := d.regLast
	d.regLast = done
	d.regmu.Unlock()
	d.do(func(ctx context.Context) error {
		defer close(done)
		if prev != nil {
			select {
			case <-prev:
			case <-ctx.Done():
			}
		}
		return d.sess.SetRegister(ctx, name, value)
	})
}

// WriteMemory writes bytes at addr in the CPU's view of memory.
func (d *Debug) WriteMemory(addr uint16, data []byte) {
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return
	}
	d.writeOrdered(addr, data)
}

func (d *Debug) writeJob(ctx context.Context, job memJob) error {
	err := d.sess.WriteMemory(ctx, debugger.BankCPU, job.addr, job.data)
	d.mu.Lock()
	d.gen++ // the panels read again, also after a failure: they show what is there
	d.mu.Unlock()
	d.notify()
	if err != nil {
		return fmt.Errorf("write $%04X: %w", job.addr, err)
	}
	return nil
}

// ---- breakpoints ----

// SyncBreakpoints brings the session's points in line with the store: it adds
// the breakpoints the store has and the session lacks, updates the ones whose
// condition, ignore count, log message or enabled state changed, and removes
// the ones the store dropped. Call it after every change of the store.
func (d *Debug) SyncBreakpoints() {
	d.gate.begin() // now: a run command asked for after this waits for it
	d.do(func(ctx context.Context) error {
		defer d.gate.end()
		d.syncMu.Lock()
		defer d.syncMu.Unlock()
		defer d.notify()
		return d.syncLocked(ctx)
	})
}

func (d *Debug) syncLocked(ctx context.Context) error {
	var first error
	keep := func(err error) {
		if first == nil {
			first = err
		}
	}
	// refuse records a refused edit of a point that works in VICE: the old
	// setting must not stay live, so the point is taken out and the
	// breakpoint ends unverified, with the reason.
	refuse := func(b Breakpoint, a *applied, err error) {
		msg := clip(err.Error())
		d.bps.UpdateID(b.ID, func(x *Breakpoint) { x.Err = msg })
		if rerr := d.sess.RemovePoint(ctx, a.point); rerr != nil && !errors.Is(rerr, debugger.ErrNoSuchPoint) {
			keep(rerr)
		}
		delete(d.applied, b.ID)
	}
	list := d.bps.List()
	seen := map[int]bool{}
	for _, b := range list {
		seen[b.ID] = true
		a := d.applied[b.ID]
		if a != nil && a.unit != b.Unit {
			// The project's drive code changed: the point is in the other
			// CPU's memory now.
			if err := d.sess.RemovePoint(ctx, a.point); err != nil && !errors.Is(err, debugger.ErrNoSuchPoint) {
				keep(err)
			}
			delete(d.applied, b.ID)
			a = nil
		}
		if a == nil {
			if !b.Resolved || b.Err != "" {
				continue
			}
			spec := debugger.BreakpointSpec{
				File: b.File, Line: b.Line, Basic: d.basic,
				Condition: b.Condition, Ignore: b.Ignore, Log: b.Log, Disabled: b.Disabled,
			}
			if b.ByAddr { // an instruction address: no file, no line
				spec = debugger.BreakpointSpec{Addr: uint16(b.Line), Condition: b.Condition, Ignore: b.Ignore, Log: b.Log, Disabled: b.Disabled}
			}
			if b.Unit != 0 {
				if d.basic {
					continue // no drive code in a BASIC program
				}
				spec.Space = debugger.DriveSpace(b.Unit)
			}
			p, err := d.sess.AddBreakpoint(ctx, spec)
			if err != nil {
				msg := clip(err.Error())
				d.bps.UpdateID(b.ID, func(x *Breakpoint) { x.Err = msg })
				continue
			}
			d.applied[b.ID] = &applied{point: p.ID, cond: p.Condition, ignore: b.Ignore, log: b.Log, disabled: b.Disabled, unit: b.Unit}
			continue
		}
		if b.Condition != a.cond {
			if err := d.sess.SetPointCondition(ctx, a.point, b.Condition); err != nil {
				refuse(b, a, err)
				continue
			}
			a.cond = b.Condition
			d.bps.UpdateID(b.ID, func(x *Breakpoint) { x.Err = "" })
		}
		if b.Ignore != a.ignore {
			if err := d.sess.SetPointIgnore(a.point, b.Ignore); err != nil {
				keep(err)
			} else {
				a.ignore = b.Ignore
			}
		}
		if b.Log != a.log {
			if err := d.sess.SetPointLog(a.point, b.Log); err != nil {
				refuse(b, a, err)
				continue
			}
			a.log = b.Log
		}
		if b.Disabled != a.disabled {
			if err := d.sess.SetPointEnabled(ctx, a.point, !b.Disabled); err != nil {
				keep(err)
			} else {
				a.disabled = b.Disabled
			}
		}
	}
	for id, a := range d.applied {
		if !seen[id] {
			if err := d.sess.RemovePoint(ctx, a.point); err != nil && !errors.Is(err, debugger.ErrNoSuchPoint) {
				keep(err)
			}
			delete(d.applied, id)
		}
	}
	return first
}

// AddWatch adds a watchpoint described by text, see [ParseWatch].
func (d *Debug) AddWatch(text string) error {
	if name, ok := basicVarText(text, d.basic); ok {
		ref, err := basicvars.ParseRef(name)
		if err != nil {
			return msgErr("watch_basicvar", fmt.Sprintf("%q is not a BASIC variable", name), name)
		}
		d.do(func(ctx context.Context) error {
			_, err := d.sess.AddBasicVarWatch(ctx, debugger.BasicVarSpec{Var: ref.String()})
			d.bump()
			return err
		})
		return nil
	}
	spec, err := ParseWatch(d.dinfo(), text)
	if err != nil {
		return err
	}
	d.do(func(ctx context.Context) error {
		_, err := d.sess.AddWatchpoint(ctx, spec)
		d.mu.Lock()
		d.gen++
		d.mu.Unlock()
		d.notify()
		return err
	})
	return nil
}

// basicVarText says whether the text of a watchpoint names a BASIC variable
// and returns the name: "var A$" anywhere, and a bare name ("A$", "N%(2)",
// "COUNT") in a BASIC program, when it is not an address.
func basicVarText(text string, basic bool) (string, bool) {
	t := strings.TrimSpace(text)
	if len(t) > 4 && strings.EqualFold(t[:4], "var ") {
		return strings.TrimSpace(t[4:]), true
	}
	if !basic || t == "" {
		return "", false
	}
	if c := t[0]; !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
		return "", false
	}
	if f := strings.Fields(t); len(f) > 1 && len(f[0]) <= 3 && strings.Trim(strings.ToLower(f[0]), "rwx") == "" {
		return "", false // an access letter before an address
	}
	return t, true
}

// RemovePoint deletes a point by its session id.
func (d *Debug) RemovePoint(id int) {
	d.do(func(ctx context.Context) error {
		err := d.sess.RemovePoint(ctx, id)
		d.bump()
		return err
	})
}

// SetPointEnabled enables or disables a point by its session id.
func (d *Debug) SetPointEnabled(id int, on bool) {
	d.do(func(ctx context.Context) error {
		err := d.sess.SetPointEnabled(ctx, id, on)
		d.bump()
		return err
	})
}

// SetWatchCondition sets the condition of a watchpoint.
func (d *Debug) SetWatchCondition(id int, cond string) {
	d.do(func(ctx context.Context) error {
		err := d.sess.SetPointCondition(ctx, id, cond)
		d.bump()
		return err
	})
}

// SetWatchIgnore sets the ignore count of a watchpoint.
func (d *Debug) SetWatchIgnore(id, n int) {
	d.do(func(ctx context.Context) error {
		err := d.sess.SetPointIgnore(id, n)
		d.bump()
		return err
	})
}

func (d *Debug) bump() {
	d.mu.Lock()
	d.gen++
	d.mu.Unlock()
	d.notify()
}

// PointOf returns the session id of the point for a store breakpoint, or 0.
func (d *Debug) PointOf(storeID int) int {
	d.syncMu.Lock()
	defer d.syncMu.Unlock()
	if a := d.applied[storeID]; a != nil {
		return a.point
	}
	return 0
}
