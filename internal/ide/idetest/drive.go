package idetest

import (
	"context"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// Drive is a Session that can also debug a disk drive (it implements
// ide.DriveSession). A test makes the program stop in drive code with
// StopInDrive; SetTarget publishes the last stop again for the other CPU,
// as the real session does.
type Drive struct {
	*Session
	// DriveMem is what DriveMemory serves.
	DriveMem [0x10000]byte
	// FailSpace makes SetTarget to a space fail with the error (a unit with
	// no drive).
	FailSpace map[binmon.MemSpace]error

	target binmon.MemSpace
	// The positions of both CPUs at the last stop.
	host     debugger.Stop // the computer's part (Registers, File, Line)
	drive    debugger.Registers
	dFile    string
	dLine    int
	hasDrive bool
}

// NewDrive returns a running session with a drive.
func NewDrive() *Drive { return &Drive{Session: New()} }

// Target implements ide.DriveSession.
func (d *Drive) Target() binmon.MemSpace {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.target
}

// StopAt makes the computer stop (a computer breakpoint): the target becomes
// the computer, as in VICE.
func (d *Drive) StopAt(pc uint16, reason debugger.Reason, file string, line int) {
	d.mu.Lock()
	d.target = binmon.MemMain
	d.hasDrive = false
	d.mu.Unlock()
	d.Session.StopAt(pc, reason, file, line)
	d.mu.Lock()
	d.host = *d.last
	d.mu.Unlock()
}

// StopInDrive makes the program stop in drive code of unit (a drive
// breakpoint or a step of the drive): the target becomes the drive. regs
// and file:line are the drive's; hostPC, hostFile and hostLine the
// computer's position at the same moment.
func (d *Drive) StopInDrive(unit int, reason debugger.Reason, regs debugger.Registers, file string, line int, hostPC uint16, hostFile string, hostLine int) {
	d.mu.Lock()
	d.seq++
	d.regs.PC = hostPC
	d.target = debugger.DriveSpace(unit)
	d.host = debugger.Stop{Reason: reason, PC: hostPC, Registers: d.regs, File: hostFile, Line: hostLine, HasLine: hostFile != ""}
	d.drive, d.dFile, d.dLine, d.hasDrive = regs, file, line, true
	st := d.stopLocked()
	d.last, d.state = st, debugger.Stopped
	d.sendLocked(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: st})
	d.mu.Unlock()
}

// stopLocked builds the stop for the current target.
func (d *Drive) stopLocked() *debugger.Stop {
	st := d.host
	st.Seq = d.seq
	if debugger.IsDrive(d.target) && d.hasDrive {
		st.Space, st.Drive, st.HasDrive = d.target, d.drive, true
		st.HostFile, st.HostLine, st.HasHostLine = st.File, st.Line, st.HasLine
		st.File, st.Line, st.HasLine = d.dFile, d.dLine, d.dFile != ""
	}
	return &st
}

// SetTarget implements ide.DriveSession: the last stop is published again
// for the new target.
func (d *Drive) SetTarget(_ context.Context, space binmon.MemSpace) error {
	d.record("SetTarget %d", space)
	if err := d.FailSpace[space]; err != nil {
		return err
	}
	if d.Fail != nil {
		return d.Fail
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state != debugger.Stopped {
		return debugger.ErrNotStopped
	}
	d.target = space
	if d.last == nil {
		return nil
	}
	d.seq++
	st := d.stopLocked()
	d.last = st
	d.sendLocked(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: st})
	return nil
}

// EnableTrueDrive implements ide.DriveSession.
func (d *Drive) EnableTrueDrive(_ context.Context, unit int) error {
	return d.cmd(fmt.Sprintf("EnableTrueDrive %d", unit), false)
}

// DriveStep implements ide.DriveSession.
func (d *Drive) DriveStep(_ context.Context, mode debugger.StepMode) error {
	return d.cmd(fmt.Sprintf("DriveStep %v", mode), true)
}

// DriveContinue implements ide.DriveSession.
func (d *Drive) DriveContinue(context.Context) error { return d.cmd("DriveContinue", true) }

// DriveRunTo implements ide.DriveSession.
func (d *Drive) DriveRunTo(_ context.Context, addr uint16) error {
	return d.cmd(fmt.Sprintf("DriveRunTo %04x", addr), true)
}

// DriveRunToLine implements ide.DriveSession.
func (d *Drive) DriveRunToLine(_ context.Context, file string, line int) error {
	return d.cmd(fmt.Sprintf("DriveRunToLine %s:%d", file, line), true)
}

// DriveMemory implements ide.DriveSession.
func (d *Drive) DriveMemory(_ context.Context, addr uint16, n int) ([]byte, error) {
	d.record("DriveMemory %04x %d", addr, n)
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("idetest: bad drive read %04x+%d", addr, n)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]byte(nil), d.DriveMem[addr:int(addr)+n]...), nil
}
