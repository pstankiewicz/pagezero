package debugger

// Debugging the CPU of a disk drive (the 1541's 6502) next to the computer's.
//
// How VICE 3.10 does it (measured, see real_drive_vice_test.go):
//
//   - the binary monitor's memory, register and checkpoint commands take a
//     memory space: 0 the computer, 1 to 4 drives 8 to 11; a checkpoint in a
//     drive's space watches that drive's CPU and its hit reports the space.
//     The stopped and registers events of a stop are the computer's always;
//   - the steps (advance, execute until return) and the register names in
//     conditions are for the monitor's default device. A checkpoint that
//     stops the CPU makes its own space the default device; "device 8:" in
//     the text monitor sets it by hand (the binary monitor has no command);
//   - a drive runs behind the computer and catches up in batches. Before
//     every binary monitor command VICE runs the drives up to the computer's
//     clock, also when the monitor was entered from inside a drive's batch:
//     after a drive checkpoint the first binary command lets the drive run
//     on (through the checkpoint again, without stopping). The text monitor
//     does not do that. So the session reads and steps a drive through the
//     text monitor (a [DriveMonitor]) and sends no binary command at a stop
//     in drive code by itself; what the user does through the binary
//     monitor while stopped there (edit a breakpoint, read the computer's
//     memory) lets the drive catch up, and [Session.RefreshStop] shows
//     where it went;
//     A checkpoint on a loop of a few cycles (JMP *) would never let that
//     catch-up finish (VICE 3.10 does not answer the command), so the
//     session parks the drive's checkpoints at a stop shown for a drive
//     ("disable n" through the text monitor) and enables them again before
//     the program resumes (see parkDriveCPs);
//   - stepping a drive through the text monitor runs the drive for one
//     instruction only: the computer does not run meanwhile (measured: its PC
//     stayed where it was over 30 drive steps while it waited in BASIC).
//     Continue lets both run.

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"pagezero/internal/vice/binmon"
)

// Errors of drive debugging.
var (
	// ErrNoTrueDrive: the drive's true drive emulation is off, so its CPU
	// does not run; [Session.EnableTrueDrive] turns it on.
	ErrNoTrueDrive = errors.New("debugger: true drive emulation is off for this drive")
	// ErrNoDrive: no drive is attached at that unit.
	ErrNoDrive = errors.New("debugger: no drive at that unit")
	// ErrNoDriveMonitor: the emulator was started without its text monitor,
	// which drive debugging needs.
	ErrNoDriveMonitor = errors.New("debugger: debugging a drive needs VICE's text monitor")
)

// IsDrive reports whether a memory space is a drive's.
func IsDrive(space binmon.MemSpace) bool {
	return space >= binmon.MemDrive8 && space <= binmon.MemDrive11
}

// DriveUnit is the unit number (8 to 11) of a drive's memory space, 0 for
// the computer.
func DriveUnit(space binmon.MemSpace) int {
	if !IsDrive(space) {
		return 0
	}
	return int(space) + 7
}

// DriveSpace is the memory space of a unit number (8 to 11); the computer's
// for anything else.
func DriveSpace(unit int) binmon.MemSpace {
	if unit < 8 || unit > 11 {
		return binmon.MemMain
	}
	return binmon.MemSpace(unit - 7)
}

// Target is the CPU the session debugs: the computer, or the drive whose
// checkpoint stopped it last or that [Session.SetTarget] chose.
func (s *Session) Target() binmon.MemSpace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.target
}

// checkDrive asks VICE whether the unit has a drive with true drive
// emulation. The CPU must be halted (a binary command).
func checkDrive(ctx context.Context, c *binmon.Client, space binmon.MemSpace) error {
	unit := DriveUnit(space)
	if t, err := c.ResourceInt(ctx, fmt.Sprintf("Drive%dType", unit)); err != nil {
		return err
	} else if t == 0 {
		return ErrNoDrive
	}
	on, err := c.ResourceInt(ctx, fmt.Sprintf("Drive%dTrueEmulation", unit))
	if err != nil {
		return err
	}
	if on == 0 {
		return ErrNoTrueDrive
	}
	return nil
}

// SetTarget makes the computer or a drive the CPU the session debugs. The
// program must be stopped. A drive needs the text monitor, an attached drive
// and true drive emulation ([ErrNoDrive], [ErrNoTrueDrive]). The stop is
// published again with the new CPU's registers and source line.
func (s *Session) SetTarget(ctx context.Context, space binmon.MemSpace) error {
	if space != binmon.MemMain && !IsDrive(space) {
		return fmt.Errorf("debugger: invalid memory space %d", space)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, _, err := s.stoppedClient()
	if err != nil {
		return err
	}
	if s.opt.Drive == nil {
		return ErrNoDriveMonitor
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	if IsDrive(space) {
		if err := checkDrive(cctx, c, space); err != nil {
			return err
		}
	}
	if err := s.opt.Drive.Device(cctx, space); err != nil {
		return err
	}
	s.mu.Lock()
	s.target, s.vmSpace = space, space
	s.mu.Unlock()
	return s.republish(cctx)
}

// EnableTrueDrive turns on true drive emulation of a unit (8 to 11) for
// this run of the emulator; the user's VICE settings are not changed.
func (s *Session) EnableTrueDrive(ctx context.Context, unit int) error {
	if unit < 8 || unit > 11 {
		return fmt.Errorf("debugger: unit %d is not a drive", unit)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return c.SetResourceInt(cctx, fmt.Sprintf("Drive%dTrueEmulation", unit), 1)
}

// RefreshStop reads the target drive's registers again and publishes the
// stop anew when they changed: a binary monitor command at a stop in drive
// code lets the drive run on (see the top of this file).
func (s *Session) RefreshStop(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	st, target := s.last, s.target
	stopped := s.state == Stopped
	s.mu.Unlock()
	if !stopped || st == nil || !IsDrive(target) || s.opt.Drive == nil {
		return nil
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	regs, err := s.opt.Drive.DriveRegisters(cctx, target)
	if err != nil {
		return err
	}
	if st.HasDrive && st.Space == target && regs == st.Drive {
		return nil
	}
	return s.republish(cctx)
}

// republish builds the last stop again for the current target and sends it.
// The caller holds opMu; the program is stopped.
func (s *Session) republish(ctx context.Context) error {
	s.mu.Lock()
	last, b := s.last, s.b
	s.mu.Unlock()
	if last == nil {
		return nil
	}
	st := *last
	st.Space, st.HasDrive, st.Drive, st.DriveChanged = binmon.MemMain, false, Registers{}, RegChanged{}
	st.File, st.Line, st.HasLine = "", 0, false
	st.HostFile, st.HostLine, st.HasHostLine = "", 0, false
	if l := s.srcLines(); l != nil {
		if f, n, ok := l.LineAt(st.Registers.PC); ok {
			st.File, st.Line, st.HasLine = f, n, true
		}
	}
	s.addDrive(ctx, b, &st)
	s.mu.Lock()
	if s.state != Stopped || s.last != last {
		s.mu.Unlock()
		return nil
	}
	s.seq++
	st.Seq = s.seq
	s.last = &st
	s.emit(Event{Kind: EventStopped, State: Stopped, Stop: &st})
	s.mu.Unlock()
	s.broadcast()
	return nil
}

// addDrive fills in the drive part of a stop when the target is a drive:
// its registers (read through the text monitor) and its source line, which
// then is the stop's line.
func (s *Session) addDrive(ctx context.Context, _ *binding, st *Stop) {
	s.mu.Lock()
	target := s.target
	prev := s.prevDrive
	s.mu.Unlock()
	if !IsDrive(target) || s.opt.Drive == nil {
		return
	}
	if err := s.syncDevice(ctx, target); err != nil {
		s.report(fmt.Errorf("drive registers: %w", err))
		return
	}
	regs, err := s.opt.Drive.DriveRegisters(ctx, target)
	if err != nil {
		s.report(fmt.Errorf("drive registers: %w", err))
		return
	}
	st.Space, st.Drive, st.HasDrive = target, regs, true
	if prev != nil {
		st.DriveChanged = diffRegs(*prev, regs)
	}
	st.HostFile, st.HostLine, st.HasHostLine = st.File, st.Line, st.HasLine
	st.File, st.Line, st.HasLine = "", 0, false
	if l := s.driveLines(); l != nil {
		if f, n, ok := l.LineAt(regs.PC); ok {
			st.File, st.Line, st.HasLine = f, n, true
		}
	}
	s.mu.Lock()
	r := regs
	s.prevDrive = &r
	s.mu.Unlock()
	s.parkDriveCPs(ctx)
}

// parkDriveCPs disables the drive's checkpoints (through the text monitor,
// which does not let the drive run) while the program is stopped for a drive,
// so that a loop of a few cycles with a breakpoint cannot wedge the binary
// monitor's catch-up. unparkDriveCPs undoes it before the program resumes.
func (s *Session) parkDriveCPs(ctx context.Context) {
	if s.opt.Drive == nil {
		return
	}
	s.mu.Lock()
	var todo []uint32
	for n := range s.driveCPs {
		if s.parked[n] {
			continue
		}
		o, ok := s.cps[n]
		if !ok {
			continue
		}
		if o.tag == tagUser {
			if p := s.points[o.point]; p == nil || !p.Enabled {
				continue
			}
		}
		todo = append(todo, n)
	}
	s.mu.Unlock()
	sort.Slice(todo, func(i, j int) bool { return todo[i] < todo[j] })
	for _, n := range todo {
		if err := s.opt.Drive.SetCheckpointEnabled(ctx, n, false); err != nil {
			s.report(fmt.Errorf("parking drive checkpoint: %w", err))
			return
		}
		s.mu.Lock()
		s.parked[n] = true
		s.mu.Unlock()
	}
}

// unparkDriveCPs enables the checkpoints parkDriveCPs disabled, except those
// deleted or disabled by the user meanwhile.
func (s *Session) unparkDriveCPs(ctx context.Context) {
	s.mu.Lock()
	var todo []uint32
	for n := range s.parked {
		o, ok := s.cps[n]
		if ok && s.driveCPs[n] && (o.tag != tagUser || s.points[o.point] != nil && s.points[o.point].Enabled) {
			todo = append(todo, n)
		}
	}
	s.parked = map[uint32]bool{}
	s.mu.Unlock()
	if s.opt.Drive == nil {
		return
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i] < todo[j] })
	for _, n := range todo {
		if err := s.opt.Drive.SetCheckpointEnabled(ctx, n, true); err != nil {
			s.report(fmt.Errorf("enabling drive checkpoint: %w", err))
		}
	}
}

func (s *Session) driveLines() Lines { return s.dset.Load().drive }

// SetDriveLines replaces the source lines of the drive code (see
// Options.DriveLines) after Apply Changes.
func (s *Session) SetDriveLines(l Lines) {
	d := *s.dset.Load()
	d.drive = l
	s.dset.Store(&d)
}

// noteHits records which device VICE made the default: every checkpoint that
// stops the CPU makes its space the default. A published stop also makes it
// the session's target. Called with s.mu held.
func (s *Session) noteHitsLocked(hits []binmon.Checkpoint) {
	for _, h := range hits {
		if h.Stop {
			s.vmSpace = h.MemSpace
		}
	}
}

// syncDevice makes VICE's default device the given space when it is not
// already, so that a step or a condition is for the right CPU. Without a
// text monitor nothing can be done (nor can a drive have been made the
// default by the session; a drive checkpoint can, which the caller learns
// from the stop).
func (s *Session) syncDevice(ctx context.Context, space binmon.MemSpace) error {
	s.mu.Lock()
	cur := s.vmSpace
	s.mu.Unlock()
	if cur == space || s.opt.Drive == nil {
		return nil
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	if err := s.opt.Drive.Device(cctx, space); err != nil {
		return err
	}
	s.mu.Lock()
	s.vmSpace = space
	s.mu.Unlock()
	return nil
}

// driveOp checks that the target is a drive and the program is stopped, and
// returns the target. The caller holds opMu.
func (s *Session) driveOp() (binmon.MemSpace, error) {
	if s.opt.Drive == nil {
		return 0, ErrNoDriveMonitor
	}
	if _, _, err := s.stoppedClient(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	t := s.target
	s.mu.Unlock()
	if !IsDrive(t) {
		return 0, errors.New("debugger: the target is not a drive")
	}
	return t, nil
}

// beforeDriveRun deletes the leftovers of an earlier drive operation through
// the text monitor and makes the target the default device.
func (s *Session) beforeDriveRun(ctx context.Context, target binmon.MemSpace) error {
	s.mu.Lock()
	stale := s.staleTemps
	s.staleTemps = nil
	s.mu.Unlock()
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	for _, n := range stale {
		s.deleteCheckpoint(cctx, nil, n)
	}
	return s.syncDevice(ctx, target)
}

// deleteCheckpoint removes a checkpoint: one in a drive's space through the
// text monitor, so that a stop in drive code stays where it is, others
// through the binary monitor (c may be nil only for drive checkpoints).
func (s *Session) deleteCheckpoint(ctx context.Context, c *binmon.Client, n uint32) {
	s.mu.Lock()
	drive := s.driveCPs[n]
	delete(s.driveCPs, n)
	delete(s.cps, n)
	s.mu.Unlock()
	if drive && s.opt.Drive != nil {
		_ = s.opt.Drive.DeleteCheckpoint(ctx, n)
		return
	}
	if c == nil {
		c = s.client()
	}
	_ = c.CheckpointDelete(ctx, n)
}

// DriveStep runs one instruction of the target drive (StepInto), one with a
// JSR as a whole (StepOver) or until its subroutine returns (StepOut). It
// goes through the text monitor ("z", "n", "ret").
func (s *Session) DriveStep(ctx context.Context, mode StepMode) error {
	cmd := map[StepMode]string{StepInto: "z", StepOver: "n", StepOut: "ret"}[mode]
	if cmd == "" {
		return fmt.Errorf("debugger: unknown step mode %v", mode)
	}
	op := &operation{kind: opDrive, cmd: cmd}
	s.mu.Lock()
	if last := s.last; last != nil && last.HasDrive && mode != StepOut {
		op.pc0, op.pcSet, op.space = last.Drive.PC, true, last.Space
	}
	s.mu.Unlock()
	return s.driveRun(ctx, op, cmd, 0, false)
}

// DriveContinue lets the program run from a stop while the target is a
// drive, without letting the drive catch up first.
func (s *Session) DriveContinue(ctx context.Context) error {
	return s.driveRun(ctx, &operation{kind: opRun}, "x", 0, false)
}

// DriveRunTo runs until the target drive's CPU reaches addr. The checkpoint
// is set through the binary monitor, which lets the drive catch up first.
func (s *Session) DriveRunTo(ctx context.Context, addr uint16) error {
	return s.driveRun(ctx, &operation{kind: opRunTo}, "x", addr, true)
}

// DriveRunToLine runs to the first drive address of a source line of drive
// code (through Options.DriveLines).
func (s *Session) DriveRunToLine(ctx context.Context, file string, line int) error {
	l := s.driveLines()
	if l == nil {
		return ErrNoLines
	}
	addrs := dedupe(l.AddrsOf(file, line))
	if len(addrs) == 0 {
		return ErrNoCode
	}
	return s.DriveRunTo(ctx, addrs[0])
}

func (s *Session) driveRun(ctx context.Context, op *operation, cmd string, addr uint16, temp bool) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	target, err := s.driveOp()
	if err != nil {
		return err
	}
	if err := s.beforeDriveRun(ctx, target); err != nil {
		return err
	}
	if temp {
		c := s.client()
		cctx, cancel := s.callCtx(ctx)
		cp, err := c.CheckpointSet(cctx, binmon.CheckpointSpec{Start: addr, End: addr, Op: binmon.OpExec, Stop: true, Enabled: true, Space: target})
		cancel()
		if err != nil {
			return err
		}
		op.temps = append(op.temps, cp.Number)
		s.mu.Lock()
		s.cps[cp.Number] = cpOwner{tag: tagTemp}
		s.driveCPs[cp.Number] = true
		s.mu.Unlock()
	}
	return s.resumeWith(ctx, op, func(ctx context.Context, _ *binmon.Client) error {
		return s.opt.Drive.DriveGo(ctx, cmd)
	})
}

// DriveRegisters reads the target drive's registers now. The program must be
// stopped.
func (s *Session) DriveRegisters(ctx context.Context) (Registers, error) {
	target, err := s.driveTarget()
	if err != nil {
		return Registers{}, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return s.opt.Drive.DriveRegisters(cctx, target)
}

// DriveMemory reads the target drive's memory. The program must be stopped.
func (s *Session) DriveMemory(ctx context.Context, addr uint16, n int) ([]byte, error) {
	target, err := s.driveTarget()
	if err != nil {
		return nil, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return s.opt.Drive.DriveMemory(cctx, target, addr, n)
}

func (s *Session) driveTarget() (binmon.MemSpace, error) {
	if s.opt.Drive == nil {
		return 0, ErrNoDriveMonitor
	}
	if _, err := s.stoppedStop(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !IsDrive(s.target) {
		return 0, errors.New("debugger: the target is not a drive")
	}
	return s.target, nil
}
