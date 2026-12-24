package debugger

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"pagezero/internal/vice/binmon"
)

// The session side of reverse debugging: recording, the VICE adapter of the
// replay, and the public commands. See rewind.go and rewindplay.go.

// replaySpeed is the Speed resource (percent) of VICE during a replay: as
// fast as the host allows (measured: about 12 times real time).
const replaySpeed = 100000

// rwTimeout bounds one rewind command: a replay runs at full speed, a search
// at most a few seconds.
const rwTimeout = 60 * time.Second

// replayWait receives the stops of the emulator while a replay drives it;
// the event loop hands them over instead of handling them.
type replayWait struct {
	b     *binding
	stops chan uint16
	hit   chan struct{}
}

func newReplayWait(b *binding) *replayWait {
	return &replayWait{b: b, stops: make(chan uint16, 16), hit: make(chan struct{}, 1)}
}

func (r *replayWait) drain() {
	for {
		select {
		case <-r.stops:
		case <-r.hit:
		default:
			return
		}
	}
}

// routeReplay hands an event to a running replay; it reports whether it did.
func (s *Session) routeReplay(b *binding, ev binmon.Event) bool {
	rp := s.replay.Load()
	if rp == nil || rp.b != b {
		return false
	}
	switch e := ev.(type) {
	case binmon.CheckpointHit:
		if e.Checkpoint.Hit {
			select {
			case rp.hit <- struct{}{}:
			default:
			}
		}
	case binmon.Stopped:
		select {
		case rp.stops <- e.PC:
		default:
		}
	case binmon.Jam:
		select {
		case rp.stops <- e.PC:
		default:
		}
	}
	return true
}

// viceMachine is the replay's view of VICE.
type viceMachine struct {
	c   *binmon.Client
	b   *binding
	rp  *replayWait
	cps []uint32 // checkpoints of a Run Back search
}

func (m *viceMachine) dump(ctx context.Context, path string) error {
	return m.c.Dump(ctx, path, false, false)
}

func (m *viceMachine) undump(ctx context.Context, path string) error {
	m.rp.drain()
	return m.c.Undump(ctx, path)
}

func (m *viceMachine) advance(ctx context.Context, n int) (bool, error) {
	if n < 1 || n > maxAdvance {
		return false, fmt.Errorf("debugger: advance of %d instructions", n)
	}
	m.rp.drain()
	if err := m.c.Advance(ctx, false, uint16(n)); err != nil {
		return false, err
	}
	select {
	case <-m.rp.stops:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	select {
	case <-m.rp.hit:
		return true, nil
	default:
		return false, nil
	}
}

func (m *viceMachine) history(ctx context.Context, n int) ([]rwHist, error) {
	items, err := m.c.CPUHistoryLoose(ctx, binmon.MemMain, min(max(n, 1), binmon.MaxHistoryItems))
	if err != nil {
		return nil, historyErr(err)
	}
	return convertHistory(items, m.b.regs), nil
}

func convertHistory(items []binmon.HistoryItem, rm regMap) []rwHist {
	out := make([]rwHist, len(items))
	for i, it := range items {
		h := rwHist{Clock: it.Clock, Blank: it.Blank}
		reg := func(id uint8) uint16 { v, _ := it.Register(id); return v }
		h.PC = reg(rm.pc)
		h.A, h.X, h.Y, h.SP, h.P = uint8(reg(rm.a)), uint8(reg(rm.x)), uint8(reg(rm.y)), uint8(reg(rm.sp)), uint8(reg(rm.fl))
		if len(it.Bytes) > 0 {
			h.Op = it.Bytes[0]
		}
		out[i] = h
	}
	return out
}

func (m *viceMachine) registers(ctx context.Context) (Registers, error) {
	vals, err := m.c.Registers(ctx, binmon.MemMain)
	if err != nil {
		return Registers{}, err
	}
	return m.b.regs.convert(vals)
}

func (m *viceMachine) search(ctx context.Context, on bool) error {
	for _, n := range m.cps {
		if err := m.c.CheckpointToggle(ctx, n, on); err != nil {
			return err
		}
	}
	return nil
}

// trustedRaw cuts a loose history read to its trusted part (see
// trustedSuffix).
func (s *Session) trustedRaw(items []binmon.HistoryItem, rm regMap) []binmon.HistoryItem {
	var m marker
	ran := false
	if s.rw != nil {
		s.rw.mu.Lock()
		m, ran = s.rw.mark, s.rw.ran
		s.rw.mu.Unlock()
	}
	h := convertHistory(items, rm)
	tr, _ := trustedSuffix(h, m, ran)
	return items[len(items)-len(tr):]
}

// ---- recording ----

// RewindEnabled reports whether the session records a timeline.
func (s *Session) RewindEnabled() bool { return s.rw != nil }

// Rewind returns the recorded timeline.
func (s *Session) Rewind() RewindInfo {
	if s.rw == nil {
		return RewindInfo{}
	}
	return s.rw.info(s.State() == Stopped)
}

// rwHereK reads the K of the halted machine.
func (s *Session) rwHereK(ctx context.Context, c *binmon.Client, b *binding) (uint64, bool) {
	items, err := c.CPUHistoryLoose(ctx, binmon.MemMain, 1)
	if err != nil {
		return 0, false
	}
	h := convertHistory(items, b.regs)
	s.rw.mu.Lock()
	defer s.rw.mu.Unlock()
	k, ok, _ := kOf(h, s.rw.mark, s.rw.baseK, s.rw.base, s.rw.ran)
	return k, ok
}

// rwRecord writes a snapshot of the halted machine into the timeline. A
// public stop (st set) becomes the current position. An entry that exists
// at the same K is kept unless replace is set (the machine was changed).
func (s *Session) rwRecord(ctx context.Context, c *binmon.Client, b *binding, kind RewindKind, st *Stop, regs Registers, replace bool) {
	if s.rw == nil {
		return
	}
	k, ok := s.rwHereK(ctx, c, b)
	if !ok {
		if st != nil {
			s.rw.mu.Lock()
			s.rw.cur = false
			s.rw.mu.Unlock()
		}
		return
	}
	s.rw.mu.Lock()
	if st != nil {
		s.rw.curK, s.rw.cur = k, true
	}
	if old := s.rw.tl.at(k); old != nil && !replace {
		if st != nil && old.Kind == RewindPeriodic {
			old.Kind, old.Reason = kind, st.Reason
			old.File, old.Line, old.HasLine, old.BasicLine = st.File, st.Line, st.HasLine, st.BasicLine
		}
		s.rw.mu.Unlock()
		return
	}
	if last := s.rw.tl.after(k); last != nil && st != nil && kind == RewindStop {
		// A stop before recorded points without a rewind in between: the
		// clock went back (another program, a snapshot loaded in VICE).
		s.rw.tl.truncateAfter(k)
	}
	id, path, err := s.rw.tl.newPath()
	s.rw.mu.Unlock()
	if err != nil {
		s.report(err)
		return
	}
	if err := c.Dump(ctx, path, false, false); err != nil {
		_ = os.Remove(path)
		s.report(fmt.Errorf("debugger: rewind snapshot: %w", err))
		return
	}
	fi, err := os.Stat(path)
	if err != nil {
		s.report(fmt.Errorf("debugger: rewind snapshot: %w", err))
		return
	}
	e := &RewindEntry{ID: id, K: k, Kind: kind, PC: regs.PC, Registers: regs, BasicLine: -1, Size: fi.Size(), path: path}
	if st != nil {
		e.Reason, e.File, e.Line, e.HasLine, e.BasicLine = st.Reason, st.File, st.Line, st.HasLine, st.BasicLine
	}
	s.rw.mu.Lock()
	keep := k
	if s.rw.cur {
		keep = s.rw.curK
	}
	s.rw.tl.add(e, keep)
	s.rw.mu.Unlock()
}

// rwBeforeRun drops the recorded future: the program runs forward from the
// current position and may take another path.
func (s *Session) rwBeforeRun() {
	if s.rw == nil {
		return
	}
	s.rw.mu.Lock()
	if s.rw.cur {
		s.rw.tl.truncateAfter(s.rw.curK)
	}
	s.rw.cur, s.rw.ran = false, true
	s.rw.mu.Unlock()
}

// rwClear forgets the timeline: the machine was reset, started another
// program or loaded a snapshot. The newest history item now is the marker.
func (s *Session) rwClear(ctx context.Context, c *binmon.Client) {
	if s.rw == nil {
		return
	}
	var h []rwHist
	if items, err := c.CPUHistoryLoose(ctx, binmon.MemMain, 1); err == nil {
		h = convertHistory(items, s.bindingForRead().regs)
	}
	s.rw.mu.Lock()
	s.rw.tl.clear()
	s.rw.cur, s.rw.base, s.rw.ran = false, false, true
	s.rw.mark = marker{}
	if len(h) == 1 && !h[0].Blank {
		s.rw.mark = marker{valid: true, clock: h[0].Clock, pc: h[0].PC}
	}
	s.rw.mu.Unlock()
}

// rwModified records the machine after the debugger changed it (a register,
// memory, typed keys): a replay must not cross the change. The CPU is held.
func (s *Session) rwModified(ctx context.Context, c *binmon.Client) {
	if s.rw == nil {
		return
	}
	s.mu.Lock()
	b := s.b
	stopped := s.state == Stopped
	last := s.last
	s.mu.Unlock()
	k, ok := s.rwHereK(ctx, c, b)
	if !ok {
		return
	}
	s.rw.mu.Lock()
	s.rw.tl.truncateAfter(k)
	s.rw.mu.Unlock()
	regs, err := s.stopRegisters(ctx, b, nil)
	if err != nil {
		return
	}
	kind := RewindEdit
	var st *Stop
	if stopped && last != nil {
		st = last
		kind = RewindStop
	}
	s.rwRecord(ctx, c, b, kind, st, regs, true)
}

// rwHistoryReset notes that the history was resized (its items may be
// shuffled): the newest item is a marker, like after a restore, for the
// position the machine is at.
func (s *Session) rwHistoryReset(ctx context.Context, c *binmon.Client) {
	if s.rw == nil {
		return
	}
	items, err := c.CPUHistoryLoose(ctx, binmon.MemMain, 1)
	if err != nil {
		return
	}
	h := convertHistory(items, s.bindingForRead().regs)
	s.rw.mu.Lock()
	defer s.rw.mu.Unlock()
	s.rw.mark = marker{}
	if len(h) == 1 && !h[0].Blank {
		s.rw.mark = marker{valid: true, clock: h[0].Clock, pc: h[0].PC}
	}
	s.rw.baseK, s.rw.base, s.rw.ran = s.rw.curK, s.rw.cur, false
}

// rwTicker records the running program every RewindOptions.Every.
func (s *Session) rwTicker(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			s.rwTick()
		}
	}
}

func (s *Session) rwTick() {
	s.mu.Lock()
	op := s.op
	ok := s.state == Running && !s.closed && s.replay.Load() == nil &&
		(op == nil || op.kind == opRun || op.kind == opRunTo || op.kind == opOver || op.kind == opOut || op.kind == opRaster || op.kind == opBasicStep)
	s.mu.Unlock()
	if !ok || s.measuring.Load() {
		return
	}
	if !s.opMu.TryLock() {
		return // a command is under way: next time
	}
	defer s.opMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
	defer cancel()
	release, err := s.hold(ctx)
	defer release()
	if err != nil {
		return
	}
	s.mu.Lock()
	internal := s.state == Running && s.cpuHalted
	b := s.b
	s.mu.Unlock()
	if !internal {
		return // a real stop came first; it was recorded as a stop
	}
	regs, err := s.stopRegisters(ctx, b, nil)
	if err != nil {
		return
	}
	s.rwRecord(ctx, b.c, b, RewindPeriodic, nil, regs, false)
}

// rwClose removes the files of the timeline.
func (s *Session) rwClose() {
	if s.rw == nil {
		return
	}
	// A replay under way ends at its next command (the session is done);
	// wait a little for it so that its files are not pulled away mid-way.
	deadline := time.Now().Add(3 * time.Second)
	locked := false
	for time.Now().Before(deadline) {
		if s.opMu.TryLock() {
			locked = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.rw.mu.Lock()
	s.rw.tl.close()
	s.rw.mu.Unlock()
	if locked {
		s.opMu.Unlock()
	}
}

// ---- the commands ----

// StepBack goes back one instruction (see docs/reverse-debugging.md). With
// basic set it goes back to the start of the previous BASIC line instead.
func (s *Session) StepBack(ctx context.Context, basic bool) error {
	if basic {
		return s.runBackTo(ctx, searchSpec{basic: true})
	}
	return s.rewindOp(ctx, func(ctx context.Context, p *player, _ *viceMachine) error { return p.stepBack(ctx) })
}

// StepBackOver goes back to the previous instruction at the same stack
// depth: over a subroutine (or an interrupt) that has just returned.
func (s *Session) StepBackOver(ctx context.Context) error {
	st, err := s.stoppedStop()
	if err != nil {
		return err
	}
	var search *errOverSearch
	err = s.rewindOp(ctx, func(ctx context.Context, p *player, _ *viceMachine) error {
		err := p.stepBackOver(ctx, st.Registers.SP, st.Registers.PC)
		var os errOverSearch
		if errors.As(err, &os) {
			search = &os
			return nil
		}
		return err
	})
	if err != nil || search == nil {
		return err
	}
	return s.runBackTo(ctx, searchSpec{addrs: []uint16{search.jsr}, sp: search.sp, hasSP: true})
}

// RunBack goes back to the newest earlier point where the CPU was about to
// run one of addrs (the caret's line; may be empty) or hit an enabled
// breakpoint or watchpoint.
func (s *Session) RunBack(ctx context.Context, addrs []uint16) error {
	if len(addrs) > 16 {
		addrs = addrs[:16]
	}
	return s.runBackTo(ctx, searchSpec{addrs: addrs})
}

// searchSpec is what a Run Back search stops on: addresses (with the stack
// pointer for Step Back Over), the user's stopping points (unless hasSP), or
// the BASIC interpreter's line start.
type searchSpec struct {
	addrs []uint16
	sp    uint8
	hasSP bool
	basic bool
}

func (s *Session) runBackTo(ctx context.Context, spec searchSpec) error {
	return s.rewindOp(ctx, func(ctx context.Context, p *player, m *viceMachine) error {
		var temps []uint32
		defer func() {
			dctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
			for _, n := range temps {
				_ = m.c.CheckpointDelete(dctx, n)
			}
			cancel()
		}()
		set := func(cs binmon.CheckpointSpec, cond string) error {
			cp, err := m.c.CheckpointSet(ctx, cs)
			if err != nil {
				return err
			}
			temps = append(temps, cp.Number)
			if cond != "" {
				if err := m.c.ConditionSet(ctx, cp.Number, cond); err != nil {
					return err
				}
			}
			m.cps = append(m.cps, cp.Number)
			return nil
		}
		addrSet := map[uint16]bool{}
		for _, a := range spec.addrs {
			addrSet[a] = true
		}
		p.entryHit = func(e *RewindEntry) bool {
			switch {
			case spec.basic:
				return e.Reason == ReasonBasicLine
			case spec.hasSP:
				return addrSet[e.PC] && e.Registers.SP == spec.sp
			}
			return addrSet[e.PC] || e.Reason == ReasonBreakpoint || e.Reason == ReasonWatchpoint
		}
		if ranges, ok := s.scanRanges(spec); ok {
			if len(ranges) == 0 {
				return ErrRewindNotFound
			}
			p.match = func(h rwHist) bool {
				if spec.hasSP && h.SP != spec.sp {
					return false
				}
				for _, r := range ranges {
					if h.PC >= r[0] && h.PC <= r[1] {
						return true
					}
				}
				return false
			}
			return p.runBack(ctx)
		}

		// The fallback: stop at every hit of checkpoints.
		cond := ""
		if spec.hasSP {
			cond = fmt.Sprintf("SP == $%02x", spec.sp)
		}
		for _, a := range spec.addrs {
			if err := set(binmon.CheckpointSpec{Start: a, End: a, Op: binmon.OpExec, Stop: true}, cond); err != nil {
				return err
			}
		}
		switch {
		case spec.basic && s.opt.BasicByCurLin:
			if err := set(binmon.CheckpointSpec{Start: basicCurLinHi, End: basicCurLinHi, Op: binmon.OpStore, Stop: true}, "A != $ff"); err != nil {
				return err
			}
		case spec.basic:
			if err := set(binmon.CheckpointSpec{Start: basicLineHook, End: basicLineHook, Op: binmon.OpExec, Stop: true}, ""); err != nil {
				return err
			}
		case !spec.hasSP:
			m.cps = append(m.cps, s.userCheckpointNums()...)
		}
		if len(m.cps) == 0 {
			return ErrRewindNotFound
		}
		err := p.runBack(ctx)
		dctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
		_ = m.search(dctx, false)
		cancel()
		return err
	})
}

// userCheckpointNums are the checkpoints of the computer's stopping points:
// what the checkpoint replay of Run Back stops at. A drive's points are not
// among them (the timeline is the computer's).
func (s *Session) userCheckpointNums() []uint32 {
	var nums []uint32
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pt := range s.points {
		if pt.Enabled && pt.installed && !IsDrive(pt.Space) && pt.Log == "" && (pt.Kind == PointBreak || pt.Kind == PointWatch || pt.Kind == PointBasicLine) {
			nums = append(nums, pt.nums...)
		}
	}
	return nums
}

// scanRanges returns the address ranges a Run Back search can find in the
// CPU history (instructions that start there), and false when something
// of the search shows only at a checkpoint: a memory access, a condition,
// the BASIC line through CURLIN or a BASIC line point.
func (s *Session) scanRanges(spec searchSpec) ([][2]uint16, bool) {
	var ranges [][2]uint16
	for _, a := range spec.addrs {
		ranges = append(ranges, [2]uint16{a, a})
	}
	switch {
	case spec.basic && s.opt.BasicByCurLin:
		return nil, false
	case spec.basic:
		ranges = append(ranges, [2]uint16{basicLineHook, basicLineHook})
	case !spec.hasSP:
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, pt := range s.points {
			// The timeline is the computer's: a drive's points are not on it.
			if !pt.Enabled || !pt.installed || pt.Log != "" || IsDrive(pt.Space) {
				continue
			}
			switch {
			case pt.Kind != PointBreak && pt.Kind != PointWatch && pt.Kind != PointBasicLine:
				continue
			case pt.Condition != "":
				return nil, false
			case pt.Kind == PointBreak:
				for _, a := range pt.Addrs {
					ranges = append(ranges, [2]uint16{a, a})
				}
			case pt.Kind == PointWatch && pt.Mode == binmon.OpExec && pt.Start <= pt.End:
				ranges = append(ranges, [2]uint16{pt.Start, pt.End})
			default:
				return nil, false
			}
		}
	}
	return ranges, true
}

// RewindTo restores a recorded point (exact: the whole machine).
func (s *Session) RewindTo(ctx context.Context, id uint64) error {
	return s.rewindOp(ctx, func(ctx context.Context, p *player, _ *viceMachine) error {
		s.rw.mu.Lock()
		e := s.rw.tl.byID(id)
		s.rw.mu.Unlock()
		if e == nil {
			return ErrRewindNoEntry
		}
		if err := p.restore(ctx, e); err != nil {
			return err
		}
		return p.verify(ctx, rewindTarget{K: e.K, Regs: e.Registers, HasRegs: true})
	})
}

// rewindOp runs a rewind command: it takes the stopped session into a
// replay (checkpoints off, VICE at full speed, events to the replay), runs
// f, and publishes the stop where it arrived. When f fails the machine goes
// back to where it was (an exact restore) and the old stop stays.
func (s *Session) rewindOp(ctx context.Context, f func(ctx context.Context, p *player, m *viceMachine) error) error {
	if s.rw == nil {
		return ErrRewindOff
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.rw.mu.Lock()
	startK, startKnown := s.rw.curK, s.rw.cur
	s.rw.mu.Unlock()
	if !startKnown {
		return ErrRewindUnknown
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, rwTimeout)
		defer cancel()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { // the end of the session ends the replay
		select {
		case <-s.done:
			cancel()
		case <-ctx.Done():
		}
	}()

	s.mu.Lock()
	b := s.b
	rp := newReplayWait(b)
	s.replay.Store(rp)
	s.state, s.op = Running, &operation{kind: opRewind}
	s.cache.invalidate()
	s.emit(Event{Kind: EventResumed, State: Running})
	s.mu.Unlock()
	s.broadcast()

	m := &viceMachine{c: c, b: b, rp: rp}
	histCap := 8192
	if n, err := c.ResourceInt(ctx, "MonitorChisLines"); err == nil && n > 1 {
		histCap = min(n, binmon.MaxHistoryItems)
	}
	p := &player{m: m, rw: s.rw, histCap: histCap}

	// Every checkpoint off; VICE as fast as it goes.
	var off []uint32
	if cps, err := c.CheckpointList(ctx); err == nil {
		for _, cp := range cps {
			if cp.Enabled && c.CheckpointToggle(ctx, cp.Number, false) == nil {
				off = append(off, cp.Number)
			}
		}
	}
	speed, speedErr := c.ResourceInt(ctx, "Speed")
	if speedErr == nil {
		_ = c.SetResourceInt(ctx, "Speed", replaySpeed)
	}

	opErr := f(ctx, p, m)

	// Clean up with a context of its own: ctx may be what ended f.
	cctx, ccancel := context.WithTimeout(context.Background(), 3*s.opt.CallTimeout)
	defer ccancel()
	failed := opErr != nil
	if failed {
		s.rw.mu.Lock()
		e := s.rw.tl.at(startK)
		s.rw.mu.Unlock()
		back := errors.New("debugger: the start point is not recorded")
		if e != nil {
			if back = p.restore(cctx, e); back == nil {
				back = p.verify(cctx, rewindTarget{K: e.K, Regs: st.Registers, HasRegs: true})
			}
		}
		if back != nil {
			opErr = fmt.Errorf("%w (and the way back failed: %v)", opErr, back)
		}
	}
	for _, n := range off {
		_ = c.CheckpointToggle(cctx, n, true)
	}
	if speedErr == nil {
		_ = c.SetResourceInt(cctx, "Speed", speed)
	}
	s.replay.Store(nil)
	rp.drain()
	s.publishRewound(cctx, b, st, failed)
	return opErr
}

// publishRewound makes the halted machine a public stop again: a new stop
// with the reason "rewind", or the old stop when the rewind failed and the
// machine went back to it.
func (s *Session) publishRewound(ctx context.Context, b *binding, old *Stop, failed bool) {
	regs, err := s.stopRegisters(ctx, b, nil)
	if err != nil && old != nil {
		regs = old.Registers
	}
	var stop *Stop
	if failed && old != nil && sameRegs(regs, old.Registers) {
		stop = old
	} else {
		d := decision{publish: true, reason: ReasonRewind}
		if s.basicSrcLines() != nil {
			d.basicLine = s.readBasicLine(ctx, b.c, b)
		}
		stop = s.buildStop(ctx, b, regs, d)
		s.rwRecord(ctx, b.c, b, RewindRewound, stop, regs, false)
	}
	s.mu.Lock()
	if stop != old {
		s.seq++
		stop.Seq = s.seq
		s.finalizeStopLocked(stop, regs)
	}
	s.state, s.cpuHalted, s.op = Stopped, true, nil
	s.cache.invalidate()
	s.closeWakeLocked()
	s.emit(Event{Kind: EventStopped, State: Stopped, Stop: stop})
	s.mu.Unlock()
	s.broadcast()
}
