package debugger

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/fsutil"
	"pagezero/internal/preload"
	"pagezero/internal/vice/basicload"
	"pagezero/internal/vice/binmon"
)

// resumeWith moves a stopped session to Running and sends the command that
// lets the CPU go. The caller holds opMu. If the command fails the session
// goes back to Stopped.
func (s *Session) resumeWith(ctx context.Context, op *operation, send func(ctx context.Context, c *binmon.Client) error) error {
	s.unparkBeforeResume(ctx)
	s.mu.Lock()
	if s.state != Stopped {
		st := s.state
		s.mu.Unlock()
		if st == Exited {
			return ErrExited
		}
		return ErrNotStopped
	}
	c := s.b.c
	last := s.last
	s.rwBeforeRun()
	s.state, s.cpuHalted, s.op = Running, false, op
	s.cache.invalidate()
	// Queued under the lock, like the stop event, to keep the order.
	s.emit(Event{Kind: EventResumed, State: Running})
	s.mu.Unlock()
	s.broadcast()
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	if err := send(cctx, c); err != nil {
		s.mu.Lock()
		if s.state == Running && s.op == op {
			s.state, s.cpuHalted, s.op = Stopped, true, nil
			if op != nil {
				s.staleTemps = append(s.staleTemps, op.temps...)
			}
		}
		stopped := s.state == Stopped
		s.mu.Unlock()
		s.broadcast()
		if stopped {
			s.emit(Event{Kind: EventStopped, State: Stopped, Stop: last})
		}
		return err
	}
	return nil
}

// unparkBeforeResume enables the drive checkpoints parked at a stop in drive
// code again; every command that lets a stopped CPU go calls it first.
func (s *Session) unparkBeforeResume(ctx context.Context) {
	s.mu.Lock()
	parked := len(s.parked) > 0
	s.mu.Unlock()
	if parked {
		uctx, ucancel := s.callCtx(ctx)
		s.unparkDriveCPs(uctx)
		ucancel()
	}
}

// beforeRun does what has to be done while the CPU is still stopped: delete
// leftovers of an earlier operation and re-read the interrupt vectors.
func (s *Session) beforeRun(ctx context.Context, c *binmon.Client) {
	// A drive checkpoint may have made a drive VICE's default device: the
	// steps and conditions of this operation are the computer's.
	if err := s.syncDevice(ctx, binmon.MemMain); err != nil {
		s.report(err)
	}
	s.cleanupTemps(ctx, c, nil)
	s.refreshInterrupts(ctx, c)
}

func (s *Session) stoppedClient() (*binmon.Client, *Stop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.state {
	case Stopped:
		return s.b.c, s.last, nil
	case Exited:
		return nil, nil, ErrExited
	}
	return nil, nil, ErrNotStopped
}

// Continue lets the stopped program run.
func (s *Session) Continue(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	return s.resumeWith(ctx, resumeOp(opRun, st), func(ctx context.Context, c *binmon.Client) error { return c.Resume(ctx) })
}

// Pause stops a running program; it returns when the program is stopped. A
// stopped program stays as it is.
func (s *Session) Pause(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	release, err := s.hold(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.state == Stopped {
		s.mu.Unlock()
		return nil
	}
	b := s.b
	op := s.op
	s.mu.Unlock()
	// The CPU is halted for our own sake: make it a public stop.
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	regs, err := s.stopRegisters(cctx, b, nil)
	if err != nil {
		// Without the registers there is no stop to publish: let the CPU go
		// again, so the state (Running) matches the CPU (audit 48, A48-P5).
		release()
		return err
	}
	stop := s.buildStop(cctx, b, regs, decision{reason: ReasonPause})
	s.rwRecord(cctx, b.c, b, RewindStop, stop, regs, false)
	s.mu.Lock()
	if s.state != Running || !s.cpuHalted || b != s.b {
		s.mu.Unlock()
		return nil
	}
	s.seq++
	stop.Seq = s.seq
	s.finalizeStopLocked(stop, regs)
	s.state, s.op = Stopped, nil
	if op != nil {
		s.staleTemps = append(s.staleTemps, op.temps...)
	}
	s.mu.Unlock()
	s.broadcast()
	s.emit(Event{Kind: EventStopped, State: Stopped, Stop: stop})
	return nil
}

// StepInto executes one instruction.
func (s *Session) StepInto(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	return s.resumeWith(ctx, intoOp(st), func(ctx context.Context, c *binmon.Client) error { return c.Advance(ctx, false, 1) })
}

// intoOp is the operation of a one-instruction step from the stop st.
func intoOp(st *Stop) *operation {
	op := &operation{kind: opInto}
	if st != nil {
		op.pc0, op.pcSet = st.Registers.PC, true
	}
	return op
}

// resumeOp is an operation that lets the CPU run from the stop st. Like a
// step (see operation.pc0) it may stop again at once at an exec checkpoint
// at that PC, unless that checkpoint stopped the CPU there already (VICE does
// not report it twice then).
func resumeOp(kind opKind, st *Stop) *operation {
	op := &operation{kind: kind}
	if st != nil && !(st.Reason == ReasonBreakpoint && !st.HasDrive && st.PC == st.Registers.PC) {
		op.pc0, op.pcSet = st.Registers.PC, true
	}
	return op
}

// tempCheckpoint sets an internal checkpoint that the operation deletes when
// it ends.
func (s *Session) tempCheckpoint(ctx context.Context, c *binmon.Client, op *operation, start, end uint16, cond string, t tag) error {
	return s.tempCheckpointOp(ctx, c, op, binmon.OpExec, start, end, cond, t)
}

// tempCheckpointOp is tempCheckpoint for any kind of access.
func (s *Session) tempCheckpointOp(ctx context.Context, c *binmon.Client, op *operation, kind binmon.CPUOp, start, end uint16, cond string, t tag) error {
	cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: start, End: end, Op: kind, Stop: true, Enabled: true})
	if err != nil {
		return err
	}
	op.temps = append(op.temps, cp.Number)
	if cond != "" {
		if err := c.ConditionSet(ctx, cp.Number, cond); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.cps[cp.Number] = cpOwner{tag: t}
	s.mu.Unlock()
	return nil
}

// runWithTemp runs an operation that is a plain resume with a temporary
// checkpoint; the checkpoints are deleted again if anything goes wrong.
func (s *Session) runWithTemp(ctx context.Context, c *binmon.Client, op *operation, set func(ctx context.Context) error) error {
	cctx, cancel := s.callCtx(ctx)
	err := set(cctx)
	cancel()
	if err != nil {
		s.mu.Lock()
		s.staleTemps = append(s.staleTemps, op.temps...)
		s.mu.Unlock()
		s.cleanupTemps(ctx, c, nil)
		return err
	}
	return s.resumeWith(ctx, op, func(ctx context.Context, c *binmon.Client) error { return c.Resume(ctx) })
}

// StepOver executes one instruction, a JSR as a whole: a checkpoint is set at
// the instruction after it, conditioned on the stack pointer so that a
// recursive call does not end the step early. A breakpoint inside the
// subroutine still stops.
func (s *Session) StepOver(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	regs := st.Registers
	cctx, cancel := s.callCtx(ctx)
	code, err := s.cachedByte(cctx, c, regs.PC)
	cancel()
	if err != nil {
		return err
	}
	size := s.opt.Decoder.Len(code)
	if code != 0x20 || size < 2 || size > 3 || int(regs.PC)+size > 0xFFFF {
		return s.resumeWith(ctx, intoOp(st), func(ctx context.Context, c *binmon.Client) error { return c.Advance(ctx, false, 1) })
	}
	op := resumeOp(opOver, st)
	op.sp0 = regs.SP
	ret := regs.PC + uint16(size)
	return s.runWithTemp(ctx, c, op, func(ctx context.Context) error {
		return s.tempCheckpoint(ctx, c, op, ret, ret, fmt.Sprintf("SP == $%02x", regs.SP), tagTemp)
	})
}

func (s *Session) cachedByte(ctx context.Context, c *binmon.Client, addr uint16) (byte, error) {
	id, err := s.bankID(BankCPU)
	if err != nil {
		return 0, err
	}
	v, err := s.cachedRead(ctx, c, id, MemoryView{Addr: addr}, 1)
	if err != nil {
		return 0, err
	}
	return v.Data[0], nil
}

// StepOut runs until the current subroutine returns. When the top of the
// stack holds a JSR return address the session sets a checkpoint there
// (conditioned on SP); otherwise it asks VICE to execute until return, which
// counts JSR/RTS depth by instruction and so also copes with pushed
// temporaries.
func (s *Session) StepOut(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	regs := st.Registers
	if regs.SP <= 0xFD {
		cctx, cancel := s.callCtx(ctx)
		pair, err := s.cachedSpan(cctx, c, 0x0100+uint16(regs.SP)+1, 2)
		var jsr byte
		var w uint16
		if err == nil {
			w = uint16(pair[0]) | uint16(pair[1])<<8
			if w >= 2 && w < 0xFFFF {
				jsr, err = s.cachedByte(cctx, c, w-2)
			}
		}
		cancel()
		if err == nil && jsr == 0x20 {
			op := resumeOp(opOut, st)
			op.sp0 = regs.SP
			ret := w + 1
			return s.runWithTemp(ctx, c, op, func(ctx context.Context) error {
				return s.tempCheckpoint(ctx, c, op, ret, ret, fmt.Sprintf("SP == $%02x", regs.SP+2), tagTemp)
			})
		}
	}
	op := resumeOp(opOutNative, st)
	op.sp0 = regs.SP
	return s.resumeWith(ctx, op, func(ctx context.Context, c *binmon.Client) error { return c.ExecuteUntilReturn(ctx) })
}

func (s *Session) cachedSpan(ctx context.Context, c *binmon.Client, addr uint16, n int) ([]byte, error) {
	id, err := s.bankID(BankCPU)
	if err != nil {
		return nil, err
	}
	v, err := s.cachedRead(ctx, c, id, MemoryView{Addr: addr}, n)
	return v.Data, err
}

// RunTo runs until the CPU reaches addr (run to cursor). A breakpoint on the
// way stops first.
func (s *Session) RunTo(ctx context.Context, addr uint16) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	op := resumeOp(opRunTo, st)
	return s.runWithTemp(ctx, c, op, func(ctx context.Context) error {
		return s.tempCheckpoint(ctx, c, op, addr, addr, "", tagTemp)
	})
}

// RunToLine runs to the first address of a source line (through Lines).
func (s *Session) RunToLine(ctx context.Context, file string, line int) error {
	if s.srcLines() == nil {
		return ErrNoLines
	}
	addrs := dedupe(s.srcLines().AddrsOf(file, line))
	if len(addrs) == 0 {
		return ErrNoCode
	}
	return s.RunTo(ctx, addrs[0])
}

// RunToRaster runs until the first instruction on the raster line. It is
// implemented as an execute checkpoint over the whole address space with the
// condition RL == line, which VICE evaluates before every instruction: the
// emulation runs much slower than normal until the line comes. If the CPU is
// on that line already it first leaves it, so the run takes a frame. A
// machine that does not report the raster line gives [ErrUnsupported].
func (s *Session) RunToRaster(ctx context.Context, line int) error {
	if line < 0 || line > 0x1FF {
		return fmt.Errorf("debugger: raster line %d out of range", line)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, st, err := s.stoppedClient()
	if err != nil {
		return err
	}
	if !st.Registers.HasRaster {
		return ErrUnsupported
	}
	s.beforeRun(ctx, c)
	op := &operation{kind: opRaster, line: line, phase: 2}
	cond := fmt.Sprintf("RL == $%x", line)
	if int(st.Registers.Raster) == line {
		op.phase = 1
		cond = fmt.Sprintf("RL != $%x", line)
	}
	return s.runWithTemp(ctx, c, op, func(ctx context.Context) error {
		return s.tempCheckpoint(ctx, c, op, 0, 0xFFFF, cond, tagRaster)
	})
}

// StepFrame runs one frame: to the next time the raster reaches
// Options.RasterLine (default 0). See [Session.RunToRaster] for the cost.
func (s *Session) StepFrame(ctx context.Context) error {
	return s.RunToRaster(ctx, s.opt.RasterLine)
}

// rasterPhase2 switches a raster run from "leave the line" to "reach the
// line". It runs on the event loop.
func (s *Session) rasterPhase2(ctx context.Context, c *binmon.Client, op *operation) error {
	old := op.temps
	op.temps = nil
	op.phase = 2
	s.mu.Lock()
	for _, n := range old {
		delete(s.cps, n)
	}
	s.mu.Unlock()
	for _, n := range old {
		_ = c.CheckpointDelete(ctx, n)
	}
	return s.tempCheckpoint(ctx, c, op, 0, 0xFFFF, fmt.Sprintf("RL == $%x", op.line), tagRaster)
}

// ---- the program under test ----

// AutostartOptions tune [Session.Autostart].
type AutostartOptions struct {
	// StartAddr is the address where the program begins (the target of its
	// BASIC SYS, or its entry point), when known. Watchpoints are then set
	// only when the CPU gets there: the KERNAL's own start-up reads and
	// writes the VIC's and CIA's registers and would stop on them.
	StartAddr    uint16
	HasStartAddr bool
	// StopAtStart stops at StartAddr (ReasonStart) instead of running on.
	StopAtStart bool
	// Inject puts the BASIC program of the file into memory through the
	// monitor and types RUN, without resetting the machine, for a machine
	// where a loader has installed a BASIC extension (the disk version of
	// TSB). The machine must be at the BASIC prompt.
	Inject bool
	// Preload is put into RAM (under any ROM) after the autostart's reset
	// and before the program starts: at BASIC's RUN, so the program must
	// start with RUN (a BASIC start at the machine's BASIC address).
	Preload []preload.Block
}

// Autostart makes VICE load and run a file, given by a path on VICE's side.
func (s *Session) Autostart(ctx context.Context, path string, opt AutostartOptions) error {
	if opt.Inject {
		return s.startInjected(ctx, path, opt.Preload)
	}
	body, err := binmon.AutostartBody(path, true, 0)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	if err != nil {
		release()
		return err
	}
	// A run checkpoint of an earlier start that was never hit (a program
	// that did not reach RUN) must not write its old blocks into this run.
	s.mu.Lock()
	old := s.preloadCP
	s.preloadCP, s.preload = 0, nil
	if old != 0 {
		delete(s.cps, old)
	}
	s.mu.Unlock()
	if old != 0 {
		cctx, cancel := s.callCtx(ctx)
		_ = c.CheckpointDelete(cctx, old)
		cancel()
	}
	if len(opt.Preload) > 0 {
		cctx, cancel := s.callCtx(ctx)
		op := &operation{}
		err := s.tempCheckpoint(cctx, c, op, preloadRunHook, preloadRunHook, preloadRunCond, tagPreload)
		cancel()
		if err != nil {
			release()
			return err
		}
		s.mu.Lock()
		s.preloadCP, s.preload = op.temps[0], opt.Preload
		s.mu.Unlock()
	}
	if opt.HasStartAddr {
		cctx, cancel := s.callCtx(ctx)
		op := &operation{}
		err := s.tempCheckpoint(cctx, c, op, opt.StartAddr, opt.StartAddr, "", tagStart)
		cancel()
		if err != nil {
			release()
			return err
		}
		s.mu.Lock()
		s.startCP, s.startWait, s.startStop = op.temps[0], true, opt.StopAtStart
		var watch []*point
		for _, p := range s.points {
			if p.Kind == PointWatch && p.installed {
				watch = append(watch, p)
			}
		}
		s.mu.Unlock()
		for _, p := range watch {
			s.uninstall(ctx, c, p)
		}
	}
	s.unparkBeforeResume(ctx)
	cctx, cancel := s.callCtx(ctx)
	s.rwClear(cctx, c)
	_, err = c.Call(cctx, binmon.CmdAutostart, body)
	cancel()
	if err != nil {
		release()
		return err
	}
	s.afterResumingCommand(ctx)
	return nil
}

// The autostart resets the machine and VICE sets RAM to its start pattern
// then, so the preload cannot go in before it. It goes in when BASIC takes the
// RUN the autostart types: the program is loaded and has not started.
const (
	preloadRunHook = 0xA871 // BASIC's RUN: PHP / LDA #0 / JSR $FF90
	preloadRunCond = "@cpu:$3a == $ff"
)

// writeAtRun is the stop at preloadRunHook: the blocks go into RAM, the
// checkpoint is taken out, and the program goes on.
func (s *Session) writeAtRun(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	n, blocks := s.preloadCP, s.preload
	s.preloadCP, s.preload = 0, nil
	if n != 0 {
		delete(s.cps, n)
	}
	s.mu.Unlock()
	if n != 0 {
		_ = c.CheckpointDelete(ctx, n)
	}
	if err := s.writeBlocks(ctx, c, blocks); err != nil {
		s.report(err)
	}
}

// writeBlocks puts the blocks into RAM through the monitor.
func (s *Session) writeBlocks(ctx context.Context, c *binmon.Client, blocks []preload.Block) error {
	if len(blocks) == 0 {
		return nil
	}
	id, err := s.bankID(BankRAM)
	if err != nil {
		return err
	}
	for _, b := range blocks {
		cctx, cancel := s.callCtx(ctx)
		err := c.MemorySet(cctx, binmon.MemMain, id, b.Addr, b.Data, false)
		cancel()
		if err != nil {
			return fmt.Errorf("preload %s: %w", b.Name, err)
		}
	}
	return nil
}

// startInjected is Autostart for AutostartOptions.Inject: the program goes
// into memory and RUN into the keyboard buffer while the CPU is held, then
// the CPU is let go.
func (s *Session) startInjected(ctx context.Context, path string, blocks []preload.Block) error {
	prg, err := fsutil.ReadRegular(path)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	if err != nil {
		release()
		return err
	}
	s.unparkBeforeResume(ctx)
	cctx, cancel := s.callCtx(ctx)
	s.rwClear(cctx, c)
	err = basicload.Inject(cctx, c, prg)
	if err == nil {
		err = s.writeBlocks(cctx, c, blocks)
	}
	if err == nil {
		err = c.Resume(cctx)
	}
	cancel()
	if err != nil {
		release()
		return err
	}
	s.afterResumingCommand(ctx)
	return nil
}

// afterResumingCommand is called after a command that makes VICE leave the
// monitor on its own (autostart, reset, undump). The CPU runs now.
func (s *Session) afterResumingCommand(ctx context.Context) {
	s.mu.Lock()
	wasStopped := s.state == Stopped
	if s.state != Exited {
		s.state, s.cpuHalted = Running, false
		s.op = nil
		s.cache.invalidate()
	}
	s.mu.Unlock()
	if wasStopped {
		s.broadcast()
		s.emit(Event{Kind: EventResumed, State: Running})
	}
}

// Reset resets the machine; VICE lets the CPU run afterwards.
func (s *Session) Reset(ctx context.Context, hard bool) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	if err != nil {
		release()
		return err
	}
	kind := binmon.ResetSoft
	if hard {
		kind = binmon.ResetHard
	}
	s.unparkBeforeResume(ctx)
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	s.rwClear(cctx, c)
	if err := c.Reset(cctx, kind); err != nil {
		release()
		return err
	}
	s.afterResumingCommand(ctx)
	return nil
}

// KeyboardFeed types text into the running machine's keyboard buffer.
func (s *Session) KeyboardFeed(ctx context.Context, text string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	if err := c.KeyboardFeed(cctx, text); err != nil {
		return err
	}
	s.rwModified(cctx, c)
	return nil
}

// Screen grabs the VIC's picture as palette indices.
func (s *Session) Screen(ctx context.Context) (binmon.Display, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return binmon.Display{}, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return c.DisplayGet(cctx, true)
}

// SaveSnapshot writes a VICE snapshot to a path on VICE's side.
func (s *Session) SaveSnapshot(ctx context.Context, path string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return c.Dump(cctx, path, false, true)
}

// LoadSnapshot restores a snapshot. VICE may leave the CPU in the monitor
// afterwards (it does on some versions, and lets it run on others), so the
// session sends an explicit resume; that does no harm to a CPU that runs.
func (s *Session) LoadSnapshot(ctx context.Context, path string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	if err != nil {
		release()
		return err
	}
	s.unparkBeforeResume(ctx)
	cctx, cancel := s.callCtx(ctx)
	s.rwClear(cctx, c) // the newest history item before the restore is the marker
	err = c.Undump(cctx, path)
	if err == nil {
		err = c.Resume(cctx)
	}
	cancel()
	if err != nil {
		release()
		return err
	}
	s.afterResumingCommand(ctx)
	return nil
}

// Rebind attaches the session to a new VICE connection after the emulator
// was restarted (also usable after the old one exited). Points, interrupt
// and BASIC error stops are set again; hit counts start from zero. The new
// emulator is assumed to run.
func (s *Session) Rebind(ctx context.Context, c *binmon.Client) error {
	if c == nil {
		return errors.New("debugger: nil client")
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrExited
	}
	s.mu.Unlock()
	// The old binding stays in charge until the new one works: if the bind
	// fails, the end of the old connection is still reported.
	nb, err := s.bind(ctx, c, false)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrExited
	}
	s.b.detach.Store(true)
	s.b = nb
	// The checkpoint numbers belong to the old VICE: forget them now, so a
	// failed hold below leaves no stale owners and no point marked installed.
	s.forgetInstalledLocked()
	s.state, s.cpuHalted, s.wantHold, s.op = Running, false, false, nil
	s.target, s.vmSpace, s.prevDrive = binmon.MemMain, binmon.MemMain, nil
	s.driveCPs = map[uint32]bool{}
	s.parked = map[uint32]bool{}
	s.cache = memCache{pages: map[cacheKey][]byte{}}
	s.exitErr = nil
	s.staleTemps = nil
	for _, p := range s.points {
		p.Hits = 0
	}
	s.mu.Unlock()
	go s.loop(nb)
	s.broadcast()
	s.emit(Event{Kind: EventResumed, State: Running})
	release, err := s.hold(ctx)
	if err != nil {
		return fmt.Errorf("debugger: attached, but the points are not set in the new VICE: %w", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 4*s.opt.CallTimeout)
	defer cancel()
	s.reinstallAll(cctx, c)
	s.rwClear(cctx, c)
	release()
	return nil
}
