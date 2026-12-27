// Package debugger is a UI-independent debugger session on top of the VICE
// binary monitor (internal/vice/binmon).
//
// The session is a state machine fed by VICE's own events; nothing polls
// while the program runs. The CPU is either Running, Stopped (VICE's monitor
// holds it and the inspection calls work), or the emulator has Exited. Every
// stop carries the reason, the registers, which of them changed since the
// previous stop, the source line of PC and, if a text monitor is configured,
// the cycles since the previous stop.
//
// All methods are safe for concurrent use; those that talk to VICE are
// serialised, and the ones that need the CPU halted (adding a breakpoint
// while the program runs, reading memory of a running program) pause it for
// the duration of the command and let it go again: VICE's monitor cannot
// answer a command without stopping the CPU. That costs a blip of emulation
// time per call, so a UI should prefer to inspect a stopped program.
//
// Facts about VICE 3.10 that shaped the design (measured, see the tests):
//   - any command sent while the CPU runs stops it (a stopped event follows);
//   - a checkpoint hit arrives as checkpoint info, registers, stopped, in
//     that order; VICE stops after a load/store watched address and before an
//     executed one;
//   - the binary monitor has no ignore counts and its "temporary" checkpoints
//     did not stop reliably, so ignore counts are counted here and one-shot
//     checkpoints are deleted here;
//   - a condition joined with && needs parentheses around each comparison.
//
// The mapping of source lines to addresses is not in this package: callers
// supply a [Lines].
//
// Parts of the design (the BASIC hook at $A7D8 and the error hook at $A437,
// client-side ignore counts, watchpoints waiting for the program start,
// reading the cycle counter from the text monitor) follow the debugger of the
// C64 Studio plugin, which is MIT licensed; see THIRD_PARTY_NOTICES.md. The
// tests ported from the plugin say so in their header.
package debugger

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/preload"
	"pagezero/internal/vice/binmon"
)

// ClockReading is two readings of the cycle counter taken one right after
// the other; the CPU did not run between them when they are equal.
type ClockReading struct{ Before, After uint64 }

// Clock reads the machine's cycle counter. VICE's binary monitor has no total
// cycle count, only the raster position, so the counter comes from the text
// monitor: [TextMonitor] is the implementation. It shares the one connection
// of the history reader (closing a connection releases VICE's stop, so there
// is exactly one for the session and no code reconnects per read).
//
// The session reads the clock only while the program is stopped, and trusts a
// reading only when the two values are equal and the registers read back
// through the binary monitor are those of the stop; otherwise the stop has no
// cycle count.
type Clock interface {
	ReadClock(ctx context.Context) (ClockReading, error)
	// ResetClock zeroes the counter and returns what it reads afterwards.
	ResetClock(ctx context.Context) (uint64, error)
}

// Options configure a session. The zero value works.
type Options struct {
	// Lines maps source lines to addresses. Optional: without it breakpoints
	// are set by address and stops carry no source position.
	Lines Lines
	// BasicLines maps source lines to BASIC line numbers (and back) for a
	// BASIC program, with numbers where Lines has addresses. Optional.
	BasicLines Lines
	// LineTable makes the step commands go by source lines where it has them
	// (see [Session.StepLine]). Optional.
	LineTable *LineTable
	// Decoder gives instruction lengths for step over. Default: [DefaultDecoder].
	Decoder Decoder
	// Clock supplies the cycle counter at every stop; optional. The session
	// closes it, like History, when it is also an io.Closer (once, when it is
	// the same object as History).
	Clock Clock
	// History reads the CPU history while stopped (see [Session.History]);
	// optional. The session closes it when it is closed.
	History HistorySource
	// Text sends the profiler's commands to the text monitor (see
	// [Session.ProfileStart]); optional. It is not closed by the session: it
	// is normally the same [TextMonitor] as History, which is.
	Text TextCommander
	// RasterLine is the line "step one frame" runs to; default 0.
	RasterLine int
	// CallTimeout bounds each command to VICE; default 5 s.
	CallTimeout time.Duration
	// Halted says the monitor holds the CPU already when the session is
	// attached; the session starts Stopped.
	Halted bool
	// DriveLines maps the source lines of drive code (code assembled for a
	// disk drive's CPU) to the drive's addresses and back; Lines must not
	// have those lines. Optional.
	DriveLines Lines
	// Drive reads and runs a drive's CPU without the binary monitor (see
	// drive.go); optional, normally the same [TextMonitor] as History.
	// Without it the target is always the computer.
	Drive DriveMonitor
	// BasicByCurLin finds BASIC lines and errors without the addresses of the
	// BASIC V2 ROM, for a program in a BASIC dialect (Simons' BASIC, TSB):
	// the extension's cartridge can hide the ROM at $A000 and replace the
	// interpreter loop. A line starts when the interpreter stores the high
	// byte of CURLIN ($3A), and an error is the call of the standard error
	// routine in the KERNAL ROM ($E38B). With the BASIC V2 ROM visible the
	// default hooks are used, which are exact (see basicLineHook).
	BasicByCurLin bool
	// Rewind records the timeline that the reverse commands (StepBack,
	// StepBackOver, RunBack, RewindTo) go back in; off by default.
	Rewind RewindOptions
}

// Session is a debugging session on one VICE instance.
type Session struct {
	opt Options
	// dset is the source information: Options.Lines, BasicLines and
	// LineTable at first, replaced by SetDebugInfo after Apply Changes.
	dset atomic.Pointer[debugSet]

	opMu sync.Mutex // serialises operations that talk to VICE

	mu         sync.Mutex
	b          *binding
	state      State
	cpuHalted  bool // the monitor holds the CPU (a public stop, or an internal hold)
	wantHold   bool
	startStop  bool // stop when the program reaches its start
	staleTemps []uint32
	haltWake   chan struct{} // closed when the CPU halts
	changed    chan struct{} // closed on every state change
	last       *Stop
	prevRegs   *Registers
	baseRegs   *Registers // registers of the stop before the last
	prevCycles uint64
	havePrev   bool
	measuring  atomic.Bool
	clockSkip  int  // stops to go without the clock after it failed
	clockReset bool // the stopwatch was reset: the absolute values of the history differ
	seq        uint64
	op         *operation
	points     map[int]*point
	nextID     int
	cps        map[uint32]cpOwner
	irq        interruptState
	basicErr   *basicErrState
	startAddr  uint16
	startCP    uint32
	startWait  bool   // watchpoints wait for the program start
	preloadCP  uint32 // the checkpoint at BASIC's RUN that writes preload (0: none)
	preload    []preload.Block
	wc         *writeCount // the exact write count, or nil
	cache      memCache
	exitErr    error
	// Drive debugging (drive.go): the CPU the user debugs, the one VICE's
	// monitor has as its default device, the target drive's registers at
	// the stop before, and the checkpoints in a drive's memory space.
	target    binmon.MemSpace
	vmSpace   binmon.MemSpace
	prevDrive *Registers
	driveCPs  map[uint32]bool
	parked    map[uint32]bool // drive checkpoints disabled at a stop in drive code (parkDriveCPs)

	rw     *rwState                   // the rewind timeline; nil when off
	replay atomic.Pointer[replayWait] // set while a rewind drives the CPU

	events *pump
	done   chan struct{}
	closed bool
}

// binding is the connection to one VICE.
type binding struct {
	c      *binmon.Client
	regs   regMap
	banks  map[string]uint16
	ver    binmon.Version
	loopCh chan struct{} // closed when its event loop has ended
	detach atomic.Bool   // the loop must not report the end of the connection

	// owned by the event loop
	pendingHits []binmon.Checkpoint
	pendingRegs []binmon.RegisterValue
	inStop      bool // a stopped event came and no resumed one since
}

// Attach starts a session on a connected monitor. The emulator is assumed to
// run (the launcher lets it go), unless opt.Halted. Events that VICE sent
// before the call (the stops and resumes of its start-up) are discarded.
func Attach(ctx context.Context, c *binmon.Client, opt Options) (*Session, error) {
	if c == nil {
		return nil, errors.New("debugger: nil client")
	}
	if opt.Decoder == nil {
		opt.Decoder = DefaultDecoder{}
	}
	if opt.CallTimeout <= 0 {
		opt.CallTimeout = 5 * time.Second
	}
	s := &Session{
		opt:      opt,
		points:   map[int]*point{},
		cps:      map[uint32]cpOwner{},
		driveCPs: map[uint32]bool{},
		parked:   map[uint32]bool{},
		haltWake: make(chan struct{}),
		changed:  make(chan struct{}),
		done:     make(chan struct{}),
		events:   newPump(),
		nextID:   1,
		cache:    memCache{pages: map[cacheKey][]byte{}},
	}
	s.dset.Store(&debugSet{lines: opt.Lines, basic: opt.BasicLines, table: opt.LineTable, drive: opt.DriveLines})
	if opt.Rewind.Enabled {
		s.rw = newRWState(opt.Rewind)
	}
	b, err := s.bind(ctx, c, opt.Halted)
	if b != nil {
		b.inStop = opt.Halted
	}
	if err != nil {
		return nil, err
	}
	s.b = b
	if opt.Halted {
		s.cpuHalted = true
		s.state = Stopped
		if err := s.publishInitialStop(ctx); err != nil {
			return nil, err
		}
	}
	go s.loop(b)
	if s.rw != nil {
		every := opt.Rewind.Every
		if every == 0 {
			every = DefaultRewindEvery
		}
		if every > 0 {
			go s.rwTicker(every)
		}
	}
	return s, nil
}

// bind queries what the session needs to know about VICE. The first command
// halts a running CPU, so unless the CPU was meant to stay halted it is let
// go again, and the stops and resumes this caused are discarded.
func (s *Session) bind(ctx context.Context, c *binmon.Client, halted bool) (*binding, error) {
	b := &binding{c: c, loopCh: make(chan struct{})}
	ctx, cancel := context.WithTimeout(ctx, 3*s.opt.CallTimeout)
	defer cancel()
	meta, err := c.RegistersAvailable(ctx, binmon.MemMain)
	if err != nil {
		return nil, fmt.Errorf("debugger: registers: %w", err)
	}
	if b.regs, err = newRegMap(meta); err != nil {
		return nil, err
	}
	banks, err := c.BanksAvailable(ctx)
	if err != nil {
		return nil, fmt.Errorf("debugger: banks: %w", err)
	}
	b.banks = map[string]uint16{}
	for _, bk := range banks {
		if _, dup := b.banks[bk.Name]; !dup {
			b.banks[bk.Name] = bk.ID
		}
	}
	if v, err := c.ViceInfo(ctx); err == nil { // informational only
		b.ver = v
	}
	if !halted {
		if err := c.Resume(ctx); err != nil {
			return nil, fmt.Errorf("debugger: resuming: %w", err)
		}
	}
	drain(c)
	return b, nil
}

// drain discards queued events.
func drain(c *binmon.Client) {
	for {
		select {
		case _, ok := <-c.Events():
			if !ok {
				return
			}
		default:
			return
		}
	}
}

// Events delivers state changes, logpoint output and non-fatal errors in
// order. The channel is closed by [Session.Close]; an EventExited does not
// close it, because [Session.Rebind] can attach the session to a new VICE.
// If the consumer lags by more than 4096 events the oldest are dropped.
func (s *Session) Events() <-chan Event { return s.events.out }

// Done is closed by Close.
func (s *Session) Done() <-chan struct{} { return s.done }

// State is the current state.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// LastStop returns the most recent stop (nil before the first), also while
// the program runs again.
func (s *Session) LastStop() *Stop {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Version is the VICE version, when it answered.
func (s *Session) Version() binmon.Version {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.ver
}

// Close ends the session; the emulator keeps running and the connection stays
// open (they belong to the launcher).
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	hasWC := s.wc != nil
	s.mu.Unlock()
	if hasWC {
		// The emulator keeps running: leave none of the write count behind.
		ctx, cancel := context.WithTimeout(context.Background(), 3*s.opt.CallTimeout)
		_, _ = s.StopWriteCount(ctx)
		cancel()
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	b := s.b
	if s.state != Exited {
		s.state = Exited
	}
	s.mu.Unlock()
	b.detach.Store(true)
	s.finish()
	s.events.abort()
	s.rwClose()
	if s.opt.History != nil {
		closeSource(s.opt.History)
	}
	if clk := s.opt.Clock; clk != nil && !sameObject(clk, s.opt.History) {
		if c, ok := clk.(io.Closer); ok {
			_ = c.Close()
		}
	}
}

// sameObject reports whether two interface values hold the same comparable
// value (a monitor shared as clock and history source).
func sameObject(a, b any) (same bool) {
	defer func() {
		if recover() != nil {
			same = false // not comparable, so not the same pointer
		}
	}()
	return a == b
}

func (s *Session) finish() {
	select {
	case <-s.done:
		return
	default:
		close(s.done)
	}
	s.events.close()
	s.broadcast()
}

// broadcast wakes everything that waits for a change of state.
func (s *Session) broadcast() {
	s.mu.Lock()
	close(s.changed)
	s.changed = make(chan struct{})
	s.mu.Unlock()
}

// WaitStopped blocks until the program is stopped and returns the stop. It
// returns at once when it is stopped already.
func (s *Session) WaitStopped(ctx context.Context) (*Stop, error) {
	for {
		s.mu.Lock()
		st, ch, last := s.state, s.changed, s.last
		err := s.exitErr
		s.mu.Unlock()
		switch st {
		case Stopped:
			return last, nil
		case Exited:
			if err == nil {
				err = ErrExited
			}
			return nil, err
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (s *Session) emit(ev Event) { s.events.push(ev) }

func (s *Session) report(err error) {
	s.emit(Event{Kind: EventError, State: s.State(), Err: err})
}

func (s *Session) callCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, s.opt.CallTimeout)
}

func (s *Session) client() *binmon.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.c
}

// ---- holding the CPU ----

// hold makes sure the monitor holds the CPU and returns the function that
// lets it go again (a no-op when the program was stopped already, or when a
// real stop happened meanwhile). The caller holds opMu.
func (s *Session) hold(ctx context.Context) (release func(), err error) {
	noop := func() {}
	for attempt := 0; ; attempt++ {
		s.mu.Lock()
		switch {
		case s.state == Exited:
			s.mu.Unlock()
			return noop, ErrExited
		case s.cpuHalted:
			wasStopped := s.state == Stopped
			s.mu.Unlock()
			if wasStopped {
				return noop, nil
			}
			return s.releaseFunc(), nil
		}
		if attempt >= 20 {
			s.wantHold = false
			s.mu.Unlock()
			return noop, ErrNoHalt
		}
		s.wantHold = true
		wake := s.haltWake
		c := s.b.c
		s.mu.Unlock()

		cctx, cancel := s.callCtx(ctx)
		err := c.Ping(cctx) // any command halts a running CPU
		cancel()
		if err != nil {
			s.clearWant()
			return noop, err
		}
		select {
		case <-wake:
		case <-time.After(250 * time.Millisecond):
			continue // the stop may have raced the ping: ask again
		case <-ctx.Done():
			s.clearWant()
			return noop, ctx.Err()
		}
		s.mu.Lock()
		s.wantHold = false
		halted, wasStopped := s.cpuHalted, s.state == Stopped
		s.mu.Unlock()
		if !halted {
			continue
		}
		if wasStopped {
			return noop, nil
		}
		return s.releaseFunc(), nil
	}
}

func (s *Session) clearWant() {
	s.mu.Lock()
	s.wantHold = false
	s.mu.Unlock()
}

// releaseFunc lets the CPU go after an internal hold, unless a public stop
// has happened since.
func (s *Session) releaseFunc() func() {
	return func() {
		s.mu.Lock()
		if s.state != Running || !s.cpuHalted {
			s.mu.Unlock()
			return
		}
		s.cpuHalted = false
		c, b, op := s.b.c, s.b, s.op
		s.mu.Unlock()
		if op != nil && op.kind == opLine {
			// A line step was under way: let the program run to the next
			// line start instead of free, where the step goes on. When the
			// checkpoints cannot be set, the step stops here instead of
			// running free past them.
			actx, acancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
			err := s.lineArm(actx, b, op)
			acancel()
			if err != nil {
				s.abandonLineStep(b, op, nil, err)
				return
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
		defer cancel()
		s.unparkDriveCPs(ctx)
		if err := c.Resume(ctx); err != nil {
			s.report(err)
		}
	}
}

// halted returns a client for a command that needs the CPU halted, pausing a
// running program for the command's duration. The caller holds opMu and must
// call release when done.
func (s *Session) halted(ctx context.Context) (c *binmon.Client, release func(), err error) {
	release, err = s.hold(ctx)
	if err != nil {
		return nil, release, err
	}
	return s.client(), release, nil
}

// ---- the event loop ----

// loop handles the events of one binding. It ends when the connection ends
// or the session is closed (the launcher may keep the connection open long
// after Close).
func (s *Session) loop(b *binding) {
	defer close(b.loopCh)
	events := b.c.Events()
	for {
		var m binmon.Message
		select {
		case <-s.done:
			return
		case got, ok := <-events:
			if !ok {
				s.loopEnded(b)
				return
			}
			m = got
		}
		ev, err := binmon.DecodeEvent(m)
		if err != nil {
			s.report(err)
			continue
		}
		if s.routeReplay(b, ev) {
			continue // a rewind drives the CPU: its stops are its own
		}
		switch e := ev.(type) {
		case binmon.CheckpointHit:
			if e.Checkpoint.Hit && IsDrive(e.Checkpoint.MemSpace) && b.inStop {
				// A drive catching up while the monitor is open passes its
				// checkpoints without stopping (see drive.go): no hit. A
				// real hit comes between a resume and its stop.
				continue
			}
			if e.Checkpoint.Hit {
				b.pendingHits = append(b.pendingHits, e.Checkpoint)
				if len(b.pendingHits) > 1024 {
					b.pendingHits = b.pendingHits[1:]
				}
			}
		case binmon.RegistersEvent:
			b.pendingRegs = e.Registers
		case binmon.Jam:
			b.inStop = true
			s.onStopped(b, e.PC, true)
		case binmon.Stopped:
			b.inStop = true
			s.onStopped(b, e.PC, false)
		case binmon.Resumed:
			b.inStop = false
			s.onResumed(b)
		}
	}
}

// loopEnded reports the end of a binding's connection, unless the binding was
// replaced or the session closed meanwhile.
func (s *Session) loopEnded(b *binding) {
	if b.detach.Load() {
		return
	}
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return
	}
	err := b.c.Err()
	s.mu.Lock()
	if b != s.b {
		s.mu.Unlock()
		return
	}
	s.state = Exited
	s.cpuHalted = false
	s.op = nil
	s.exitErr = err
	s.closeWakeLocked()
	s.mu.Unlock()
	s.broadcast()
	// The session stays usable for Rebind; the event channel closes on Close.
	s.emit(Event{Kind: EventExited, State: Exited, Err: err})
}

func (s *Session) onResumed(b *binding) {
	s.mu.Lock()
	if b != s.b || s.state == Exited || !s.cpuHalted {
		s.mu.Unlock()
		return
	}
	s.cpuHalted = false
	external := s.state == Stopped
	if external { // something outside the session resumed the CPU
		s.rwBeforeRun()
		s.state = Running
		s.cache.invalidate()
		s.op = nil
	}
	s.mu.Unlock()
	if external {
		s.broadcast()
		s.emit(Event{Kind: EventResumed, State: Running})
	}
}

// ---- the event pump ----

type pump struct {
	mu      sync.Mutex
	cond    *sync.Cond
	q       []Event
	closed  bool
	out     chan Event
	stopped chan struct{}
	once    sync.Once
	dropped uint64 // events discarded or coalesced, under mu
}

const maxQueued = 4096

func newPump() *pump {
	p := &pump{out: make(chan Event, 64), stopped: make(chan struct{})}
	p.cond = sync.NewCond(&p.mu)
	go p.run()
	return p
}

// push queues an event without ever blocking. Memory stays bounded: when the
// consumer falls maxQueued events behind, log lines and errors are dropped,
// while state events (stopped, which includes a JAM, resumed, exited, points
// changed) still get in; see compactLocked.
func (p *pump) push(ev Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if len(p.q) >= maxQueued {
		if !isStateEvent(ev) {
			p.dropped++
			return
		}
		p.compactLocked()
	}
	p.q = append(p.q, ev)
	p.cond.Signal()
}

// isStateEvent reports whether the consumer's picture of the session depends
// on the event: it must never be dropped, only coalesced.
func isStateEvent(ev Event) bool {
	switch ev.Kind {
	case EventStopped, EventResumed, EventExited, EventPointsChanged:
		return true
	}
	return false
}

// compactLocked makes room in a full queue for one state event, the way the
// binmon client does (binmon.Client.compactEvents): the informational events
// go, a run of "points changed" becomes its last one, and if state events
// alone still fill the queue only the last resume and what follows it are
// kept. A consumer that thinks the CPU stopped sees that resume and then the
// final stop; one that thinks it runs ignores the resume. Either way it ends
// in the state of the session.
func (p *pump) compactLocked() {
	n := len(p.q)
	lastPoints := -1
	for i, ev := range p.q {
		if ev.Kind == EventPointsChanged {
			lastPoints = i
		}
	}
	kept := p.q[:0]
	for i, ev := range p.q {
		if !isStateEvent(ev) || (ev.Kind == EventPointsChanged && i != lastPoints) {
			continue
		}
		kept = append(kept, ev)
	}
	if len(kept) >= maxQueued {
		last, points := -1, false
		for i, ev := range kept {
			if ev.Kind == EventResumed {
				last = i
			}
		}
		if last > 0 {
			for _, ev := range kept[:last] {
				points = points || ev.Kind == EventPointsChanged
			}
			kept = append(kept[:0], kept[last:]...)
			if points {
				kept = append(kept, Event{Kind: EventPointsChanged, State: kept[len(kept)-1].State})
			}
		}
	}
	if m := len(kept) - (maxQueued - 1); m > 0 {
		kept = append(kept[:0], kept[m:]...) // no resume to start from: the newest win
	}
	clear(p.q[len(kept):n])
	p.dropped += uint64(n - len(kept))
	p.q = kept
}

func (p *pump) close() {
	p.mu.Lock()
	p.closed = true
	p.cond.Broadcast()
	p.mu.Unlock()
}

// abort stops delivering: a consumer that has gone away must not keep the
// goroutine alive.
func (p *pump) abort() {
	p.close()
	p.once.Do(func() { close(p.stopped) })
}

func (p *pump) run() {
	defer close(p.out)
	for {
		p.mu.Lock()
		for len(p.q) == 0 && !p.closed {
			p.cond.Wait()
		}
		if len(p.q) == 0 {
			p.mu.Unlock()
			return
		}
		ev := p.q[0]
		p.q = p.q[1:]
		p.mu.Unlock()
		select {
		case p.out <- ev:
		case <-p.stopped:
			return
		}
	}
}

// debugSet is the source information of the program being debugged.
type debugSet struct {
	lines, basic Lines
	table        *LineTable
	drive        Lines // drive code, see Options.DriveLines
}

func (s *Session) srcLines() Lines       { return s.dset.Load().lines }
func (s *Session) basicSrcLines() Lines  { return s.dset.Load().basic }
func (s *Session) lineTable() *LineTable { return s.dset.Load().table }

// SetDebugInfo replaces the source information (see Options.Lines,
// Options.BasicLines and Options.LineTable) after the program in memory was
// replaced by Apply Changes. Points keep the addresses they have: the caller
// removes and adds again the ones whose line moved.
func (s *Session) SetDebugInfo(lines, basic Lines, table *LineTable) {
	s.dset.Store(&debugSet{lines: lines, basic: basic, table: table, drive: s.dset.Load().drive})
}
