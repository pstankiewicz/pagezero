package debugger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pagezero/internal/vice/binmon"
)

type opKind uint8

const (
	opRun       opKind = iota // plain continue
	opInto                    // one instruction (native advance)
	opOver                    // JSR as a whole: a checkpoint after it
	opOut                     // run to the return address found on the stack
	opOutNative               // VICE's execute-until-return
	opRunTo                   // run to an address
	opRaster                  // run to a raster line (phase 1: leave the line, 2: reach it)
	opBasicStep               // run to the next BASIC line
	opLine                    // a step by source lines (see linestep.go)
	opDrive                   // a step of a drive's CPU through the text monitor (drive.go)
	opRewind                  // a rewind command drives the CPU (see rewindvice.go)
)

// operation is what the session asked the CPU to do since the last stop.
type operation struct {
	kind  opKind
	temps []uint32 // internal checkpoints, deleted at the stop
	sp0   uint8
	phase int
	line  int
	ls    *lineStepper // opLine

	// A one-instruction step (opInto, opDrive "z" and "n") and a run from a
	// stop (opRun, opOver, opOut, opOutNative, opRunTo; see resumeOp)
	// remember where they started: VICE reports an exec checkpoint at that PC
	// before any instruction ran when the previous stop only arrived there. space is the
	// CPU, cmd the text monitor command of a drive step, restepped that the
	// step was issued again once.
	pc0       uint16
	pcSet     bool
	space     binmon.MemSpace
	cmd       string
	over      bool // opLine: the step runs a JSR as a whole
	restepped bool
}

// decision is what the event loop makes of a stop.
type decision struct {
	publish   bool
	reason    Reason
	points    []int
	access    *Access
	resume    bool // with again: a plain resume, not the operation's own command
	basicLine int
	basicErr  int
	basicText string
	interrupt uint16
	noCause   bool // nothing explains the stop
	again     bool // keep the operation going (continue to run)
	logs      []logHit
	noClock   bool // do not read the stopwatch for this stop
	restep    bool // with again: the step did not move (see operation.pc0), issue it again
}

type logHit struct {
	p *point
}

// onStopped runs when VICE reports that the CPU stopped (or jammed).
func (s *Session) onStopped(b *binding, pc uint16, jam bool) {
	hits, regsRaw := b.pendingHits, b.pendingRegs
	b.pendingHits, b.pendingRegs = nil, nil

	// A one-instruction step that stopped where it started (see operation.pc0).
	stalled := false
	s.mu.Lock()
	sop := s.op
	s.mu.Unlock()
	if sop != nil && sop.pcSet && !sop.restepped && !jam && len(hits) > 0 {
		stalled = s.stepStalled(sop, pc)
	}

	// Phase 1: who owns the checkpoints that fired.
	s.mu.Lock()
	if b != s.b || s.state == Exited {
		s.mu.Unlock()
		return
	}
	if s.cpuHalted {
		// A second stop report for a halt we know of; a late JAM event
		// upgrades the reason of the stop that was published already.
		var up *Stop
		if jam && s.state == Stopped && s.last != nil && s.last.Reason != ReasonJAM {
			cp := *s.last
			cp.Reason = ReasonJAM
			s.last = &cp
			up = &cp
		}
		s.mu.Unlock()
		if up != nil {
			s.emit(Event{Kind: EventStopped, State: Stopped, Stop: up})
		}
		return
	}
	// The write count's checkpoints never stop the CPU; a report of one that
	// reaches a stop is no cause of it.
	kept := hits[:0:0]
	for _, h := range hits {
		if o, ok := s.cps[h.Number]; ok && o.tag == tagWriteCount {
			continue
		}
		kept = append(kept, h)
	}
	hits = kept
	s.noteHitsLocked(hits)
	// The space of a checkpoint of the session that stopped the CPU: a
	// published stop makes it the target (VICE made it the default device).
	hitSpace, hasHitSpace := binmon.MemMain, false
	for _, h := range hits {
		if _, ok := s.cps[h.Number]; ok && h.Stop {
			hitSpace, hasHitSpace = h.MemSpace, true
		}
	}
	op := s.op
	// Only exec hits at the start PC of that step are no hits: the step moves
	// on and counts nothing (hit count, ignore count, logpoint).
	restep := stalled && op == sop && s.onlyStartHitsLocked(op, hits)
	if restep {
		op.restepped = true
		hits = nil
	}
	var userStops, logs []*point
	var bvHits []bvHit
	var tags [10]bool
	var tagPoint []int
	unknown := false
	for _, h := range hits {
		o, ok := s.cps[h.Number]
		if !ok {
			unknown = true // a checkpoint of somebody else's
			continue
		}
		if o.tag != tagUser {
			tags[o.tag] = true
			continue
		}
		p := s.points[o.point]
		if p == nil {
			continue // removed meanwhile
		}
		if p.Kind == PointBasicVar {
			bvHits = append(bvHits, bvHit{p, h.Number})
			continue
		}
		p.Hits++
		switch {
		case p.Log != "":
			logs = append(logs, p)
		case p.Hits <= p.Ignore:
		default:
			userStops = append(userStops, p)
			tagPoint = append(tagPoint, p.ID)
		}
	}
	irqCfg := s.irq.want
	stopAtStart := s.startStop
	s.mu.Unlock()

	// Phase 2: work that needs VICE.
	ctx, cancel := context.WithTimeout(context.Background(), 4*s.opt.CallTimeout)
	defer cancel()
	c := b.c
	regs, err := s.stopRegisters(ctx, b, regsRaw)
	if err != nil {
		s.report(fmt.Errorf("registers at a stop: %w", err))
	}
	if err != nil && !jam {
		// Without registers nothing can be decided: tell the stop as it is.
		regs = Registers{PC: pc}
	}
	for _, bh := range bvHits {
		if !s.basicVarHit(ctx, c, b, bh.p, bh.num, regs) {
			continue
		}
		s.mu.Lock()
		bh.p.Hits++
		stop := bh.p.Hits > bh.p.Ignore
		s.mu.Unlock()
		if stop {
			userStops = append(userStops, bh.p)
			tagPoint = append(tagPoint, bh.p.ID)
		}
	}
	var d decision
	for _, p := range logs {
		s.fireLog(ctx, c, b, p, regs)
	}
	switch {
	case jam:
		d = decision{publish: true, reason: ReasonJAM, points: tagPoint}
	case restep:
		d = decision{again: true, restep: true}
	case len(userStops) > 0:
		d = decision{publish: true, reason: ReasonBreakpoint, points: tagPoint}
		for _, p := range userStops {
			switch p.Kind {
			case PointWatch:
				d.reason = ReasonWatchpoint
				d.access = s.findAccess(ctx, c, b, regs, p)
			case PointBasicLine:
				d.basicLine = p.BasicLine
			case PointBasicVar:
				d.reason = ReasonBasicVar
				d.basicLine = p.bv.pendingLine
				if d.basicLine <= 0 {
					d.basicLine = s.readBasicLine(ctx, c, b)
				}
			}
			if d.reason == ReasonWatchpoint {
				break
			}
		}
	default:
		d = s.classifyTags(ctx, c, b, op, tags, irqCfg, regs, stopAtStart, len(hits) == 0)
	}
	if !d.publish && !d.again && !d.noCause {
		// Ignored hits and logpoints are causes too; no hit at all, or one of
		// a checkpoint that is not ours, is not.
		d.noCause = len(hits) == 0 || (unknown && len(userStops)+len(logs) == 0)
	}
	if d.noCause && !d.publish {
		// VICE may report a JAM as a plain stop (the JAM event can come after
		// it): the opcode at PC tells.
		if v, err := s.readCPU(ctx, c, b, regs.PC, 1); err == nil && isJAM(v[0]) {
			d = decision{publish: true, reason: ReasonJAM}
		}
	}
	if d.publish {
		s.cleanupTemps(ctx, c, op)
	}
	var stop *Stop
	if d.publish && hasHitSpace {
		s.mu.Lock()
		s.target = hitSpace
		s.mu.Unlock()
	}
	if d.publish || d.noCause {
		// An internal hold (a point is edited while the program runs) is not
		// a stop anyone sees: it needs no cycle count.
		s.mu.Lock()
		d.noClock = !d.publish && s.wantHold
		s.mu.Unlock()
		stop = s.buildStop(ctx, b, regs, d)
		if !d.noClock && !stop.HasDrive {
			// A stop that will be published: record it for rewinding before
			// anyone can act on it. Not a stop shown for a drive: recording
			// takes binary commands, which let the drive run on (drive.go),
			// and the timeline is the computer's.
			if !d.publish {
				stop.Reason = ReasonOther
			}
			s.rwRecord(ctx, c, b, RewindStop, stop, regs, false)
		}
	}

	// Phase 3: decide under the lock whether to publish, hold or go on.
	s.mu.Lock()
	if b != s.b || s.state == Exited {
		s.mu.Unlock()
		return
	}
	publish := d.publish
	if !publish && d.noCause && !s.wantHold {
		publish = true // stopped by something outside the session
		stop.Reason = ReasonOther
	}
	if publish {
		s.seq++
		stop.Seq = s.seq
		s.finalizeStopLocked(stop, regs)
		s.state, s.cpuHalted, s.op, s.wantHold = Stopped, true, nil, false
		s.closeWakeLocked()
		// The event is queued before the lock is let go: whoever sees the
		// new state can act on it, and its own events (a resume) must come
		// after this one.
		s.emit(Event{Kind: EventStopped, State: Stopped, Stop: stop})
		s.mu.Unlock()
		s.broadcast()
		return
	}
	if s.wantHold {
		// An internal hold asked for the halt: the CPU stays where it is.
		s.cpuHalted = true
		s.closeWakeLocked()
		s.mu.Unlock()
		return
	}
	s.cpuHalted = false
	s.mu.Unlock()
	// An ignored hit, a logpoint, an interrupt we do not stop on, the end of
	// phase one of a raster run: the program goes on.
	rctx, rcancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
	defer rcancel()
	if d.again && !d.resume && op != nil && op.kind == opOutNative {
		if err := c.ExecuteUntilReturn(rctx); err != nil {
			s.report(err)
		}
		return
	}
	if d.again && op != nil && op.kind == opLine && !d.restep {
		if err := s.lineContinue(rctx, c, b, op, regs); err != nil {
			s.abandonLineStep(b, op, &regs, err)
		}
		return
	}
	if d.restep && op != nil {
		var err error
		switch {
		case op.kind == opDrive && s.opt.Drive != nil:
			err = s.opt.Drive.DriveGo(rctx, op.cmd)
		case op.kind == opOutNative:
			err = c.ExecuteUntilReturn(rctx)
		case op.kind == opRun || op.kind == opOver || op.kind == opOut || op.kind == opRunTo:
			err = c.Resume(rctx) // a temporary checkpoint of the operation stays
		default:
			err = c.Advance(rctx, op.over, 1)
		}
		if err != nil {
			s.report(err)
		}
		return
	}
	if err := c.Resume(rctx); err != nil {
		s.report(err)
	}
}

// stepStalled reports whether a one-instruction step, or a run from a stop,
// stopped at the PC it started at. A drive's PC comes through the text
// monitor.
func (s *Session) stepStalled(op *operation, pc uint16) bool {
	switch op.kind {
	case opInto, opRun, opOver, opOut, opOutNative, opRunTo:
		return pc == op.pc0
	}
	if op.kind == opLine {
		return op.ls != nil && op.ls.n == 0 && pc == op.pc0 // the first single step only
	}
	if op.kind != opDrive || s.opt.Drive == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
	defer cancel()
	regs, err := s.opt.Drive.DriveRegisters(ctx, op.space)
	return err == nil && regs.PC == op.pc0
}

// onlyStartHitsLocked reports whether every hit is an exec hit of a user
// breakpoint of the step's CPU that covers the step's start PC.
func (s *Session) onlyStartHitsLocked(op *operation, hits []binmon.Checkpoint) bool {
	if len(hits) == 0 {
		return false
	}
	for _, h := range hits {
		o, ok := s.cps[h.Number]
		if !ok || o.tag != tagUser || h.Op != binmon.OpExec || h.MemSpace != op.space ||
			h.Start > op.pc0 || h.End < op.pc0 {
			return false
		}
		if p := s.points[o.point]; p == nil || p.Kind != PointBreak {
			return false
		}
	}
	return true
}

func (s *Session) closeWakeLocked() {
	close(s.haltWake)
	s.haltWake = make(chan struct{})
}

// stopRegisters converts the registers event that came with the stop, or asks
// for them when it did not.
func (s *Session) stopRegisters(ctx context.Context, b *binding, raw []binmon.RegisterValue) (Registers, error) {
	if raw == nil {
		var err error
		if raw, err = b.c.Registers(ctx, binmon.MemMain); err != nil {
			return Registers{}, err
		}
	}
	return b.regs.convert(raw)
}

// classifyTags decides about a stop that no user point explains.
func (s *Session) classifyTags(ctx context.Context, c *binmon.Client, b *binding, op *operation, tags [10]bool, irq interruptStops, regs Registers, stopAtStart, noHits bool) decision {
	var d decision
	switch {
	case tags[tagBasicErr]:
		d = decision{publish: true, reason: ReasonBasicError, basicErr: int(regs.X)}
		d.basicLine = s.readBasicLine(ctx, c, b)
		d.basicText = basicErrorText(int(regs.X))
	case tags[tagIRQ] || tags[tagNMI]:
		ret, brk, ok := s.interruptFrame(ctx, c, b, regs)
		switch {
		case !ok:
			d.again = true
		case tags[tagIRQ] && brk && irq.BRK:
			d = decision{publish: true, reason: ReasonBRK, interrupt: ret - 2}
		case tags[tagIRQ] && !brk && irq.IRQ:
			d = decision{publish: true, reason: ReasonIRQ, interrupt: ret}
		case tags[tagNMI] && !tags[tagIRQ] && irq.NMI:
			d = decision{publish: true, reason: ReasonNMI, interrupt: ret}
		default:
			d.again = true
			if op != nil && op.kind == opOutNative {
				// Asking VICE again inside the handler would end the step at
				// its RTI: wait at the interrupted instruction instead.
				d.resume = s.outNativeWait(ctx, c, op, ret, regs.SP+3)
			}
		}
	case tags[tagTemp] && op != nil && op.kind == opOutNative:
		// Back from a skipped interrupt: the step goes on.
		s.mu.Lock()
		temps := op.temps
		op.temps = nil
		s.staleTemps = append(s.staleTemps, temps...)
		s.mu.Unlock()
		s.cleanupTemps(ctx, c, nil)
		d.again = true
	case tags[tagTemp] && !(op != nil && op.kind == opLine):
		d = decision{publish: true, reason: ReasonStep}
		if op != nil && op.kind == opRunTo {
			d.reason = ReasonRunTo
		}
	case tags[tagRaster]:
		if op != nil && op.kind == opRaster && op.phase == 1 {
			if err := s.rasterPhase2(ctx, c, op); err != nil {
				s.report(err)
				d = decision{publish: true, reason: ReasonRaster}
			} else {
				d.again = true
			}
		} else {
			d = decision{publish: true, reason: ReasonRaster}
		}
	case tags[tagBasicStep]:
		d = decision{publish: true, reason: ReasonBasicLine}
		d.basicLine = s.readBasicLine(ctx, c, b)
	case tags[tagPreload]:
		s.writeAtRun(ctx, c)
		d.again = true
	case tags[tagStart]:
		s.programStarted(ctx, c)
		if stopAtStart {
			d = decision{publish: true, reason: ReasonStart}
		} else {
			d.again = true
		}
	case op != nil && op.kind == opLine:
		s.mu.Lock()
		held := s.wantHold
		s.mu.Unlock()
		switch {
		case s.lineDecide(op, regs):
			d = decision{publish: true, reason: ReasonStep}
		case held:
			// An internal hold (a point is edited): the CPU stays halted;
			// its release goes on with the step, see releaseFunc.
		default:
			d.again = true
		}
	case op != nil && (op.kind == opInto || op.kind == opDrive):
		d = decision{publish: true, reason: ReasonStep}
	case op != nil && op.kind == opOutNative:
		if noHits && regs.SP > op.sp0 {
			d = decision{publish: true, reason: ReasonStep}
		} else {
			// An ignored hit or a logpoint ended VICE's step: ask again. SP
			// alone does not tell, it is above sp0 after a PLA already.
			d.again = true
		}
	}
	return d
}

// outNativeWait sets a checkpoint at the instruction an interrupt cut off, for
// the stack pointer it had; true when the program is to be resumed to it.
func (s *Session) outNativeWait(ctx context.Context, c *binmon.Client, op *operation, pc uint16, sp uint8) bool {
	err := s.tempCheckpoint(ctx, c, op, pc, pc, fmt.Sprintf("SP == $%02x", sp), tagTemp)
	if err != nil {
		s.report(err)
		return false
	}
	return true
}

// cleanupTemps deletes the internal checkpoints of a finished operation.
func (s *Session) cleanupTemps(ctx context.Context, c *binmon.Client, op *operation) {
	s.mu.Lock()
	var nums []uint32
	if op != nil {
		nums = append(nums, op.temps...)
	}
	nums = append(nums, s.staleTemps...)
	s.staleTemps = nil
	for _, n := range nums {
		delete(s.cps, n)
	}
	s.mu.Unlock()
	for _, n := range nums {
		s.deleteCheckpoint(ctx, c, n)
	}
}

// buildStop assembles the immutable stop from the registers and the decision.
func (s *Session) buildStop(ctx context.Context, b *binding, regs Registers, d decision) *Stop {
	st := &Stop{
		Reason: d.reason, PC: regs.PC, Registers: regs, Points: d.points, Access: d.access,
		BasicLine: -1, InterruptedPC: d.interrupt,
	}
	if d.reason == ReasonBasicLine || d.reason == ReasonBasicError || d.reason == ReasonBasicVar || d.basicLine > 0 {
		st.BasicLine = d.basicLine
		st.BasicError = d.basicErr
		st.BasicText = d.basicText
	}
	if l := s.srcLines(); l != nil {
		if f, n, ok := l.LineAt(regs.PC); ok {
			st.File, st.Line, st.HasLine = f, n, true
		}
	}
	if bl := s.basicSrcLines(); bl != nil && st.BasicLine >= 0 && st.BasicLine <= 0xFFFF {
		if f, n, ok := bl.LineAt(uint16(st.BasicLine)); ok {
			st.File, st.Line, st.HasLine = f, n, true
		}
	}
	s.addDrive(ctx, b, st)
	if d.noClock || st.HasDrive {
		// At a stop shown for a drive no binary command may go out (it would
		// let the drive run on); the stopwatch is the drive's anyway.
		return st
	}
	if cycles, ok := s.stopCycles(ctx, b, regs); ok {
		st.Cycles, st.HasCycles = cycles, true
	}
	return st
}

// finalizeStopLocked fills in what depends on the previous stop and records
// this one.
func (s *Session) finalizeStopLocked(st *Stop, regs Registers) {
	if s.prevRegs != nil {
		st.Changed = diffRegs(*s.prevRegs, regs)
	}
	if st.HasCycles && s.havePrev && st.Cycles >= s.prevCycles {
		st.CyclesSince = st.Cycles - s.prevCycles
		st.HasSince = true
	}
	// A stop without a count breaks the chain: the next delta would span it.
	s.prevCycles, s.havePrev = st.Cycles, st.HasCycles
	r := regs
	s.baseRegs = s.prevRegs
	s.prevRegs = &r
	s.last = st
}

func diffRegs(a, b Registers) RegChanged {
	return RegChanged{
		A: a.A != b.A, X: a.X != b.X, Y: a.Y != b.Y, SP: a.SP != b.SP, PC: a.PC != b.PC,
		Flags: a.P ^ b.P,
	}
}

// publishInitialStop records the stop of a session attached to a halted CPU.
func (s *Session) publishInitialStop(ctx context.Context) error {
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	raw, err := s.b.c.Registers(cctx, binmon.MemMain)
	if err != nil {
		return err
	}
	regs, err := s.b.regs.convert(raw)
	if err != nil {
		return err
	}
	st := s.buildStop(ctx, s.b, regs, decision{reason: ReasonPause})
	s.rwRecord(cctx, s.b.c, s.b, RewindStop, st, regs, false)
	s.mu.Lock()
	s.seq++
	st.Seq = s.seq
	s.finalizeStopLocked(st, regs)
	s.mu.Unlock()
	return nil
}

// programStarted installs the watchpoints that waited for the program start
// and forgets the start checkpoint.
func (s *Session) programStarted(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	n := s.startCP
	s.startCP, s.startWait, s.startStop = 0, false, false
	if n != 0 {
		delete(s.cps, n)
	}
	var pts []*point
	for _, p := range s.points {
		if p.Kind == PointWatch && !p.installed {
			pts = append(pts, p)
		}
	}
	s.mu.Unlock()
	if n != 0 {
		_ = c.CheckpointDelete(ctx, n)
	}
	for _, p := range pts {
		if err := s.install(ctx, c, p); err != nil {
			s.report(fmt.Errorf("watchpoint %d: %w", p.ID, err))
			continue
		}
		s.registerOwners(p)
	}
}

// isJAM reports whether op is one of the twelve opcodes that lock the CPU.
func isJAM(op byte) bool {
	switch op {
	case 0x02, 0x12, 0x22, 0x32, 0x42, 0x52, 0x62, 0x72, 0x92, 0xB2, 0xD2, 0xF2:
		return true
	}
	return false
}

// clockSkipStops is how many stops go without the clock after a read failed,
// so that a text monitor that does not answer costs one timeout, not one per
// stop.
const clockSkipStops = 8

// clockTimeout bounds one clock read.
const clockTimeout = 2 * time.Second

// stopCycles reads the stopwatch for the stop being built. The CPU is held by
// the binary monitor at this point. The count is trusted only if the two
// readings agree and the registers, read back, are the ones of the stop: that
// is what shows the CPU did not run while the text monitor was asked.
func (s *Session) stopCycles(ctx context.Context, b *binding, regs Registers) (uint64, bool) {
	clk := s.opt.Clock
	if clk == nil {
		return 0, false
	}
	s.mu.Lock()
	if s.clockSkip > 0 {
		s.clockSkip--
		s.mu.Unlock()
		return 0, false
	}
	s.mu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, clockTimeout)
	defer cancel()
	r, err := clk.ReadClock(cctx)
	if err != nil {
		s.mu.Lock()
		s.clockSkip = clockSkipStops
		s.mu.Unlock()
		s.report(fmt.Errorf("debugger: cycle counter: %w", err))
		return 0, false
	}
	if r.Before != r.After {
		s.report(errors.New("debugger: cycle counter: the CPU moved while it was read"))
		return 0, false
	}
	vals, err := b.c.Registers(cctx, binmon.MemMain)
	if err != nil {
		return 0, false
	}
	now, err := b.regs.convert(vals)
	if err != nil || now != regs {
		s.report(errors.New("debugger: cycle counter: the registers changed while it was read"))
		return 0, false
	}
	return r.After, true
}
