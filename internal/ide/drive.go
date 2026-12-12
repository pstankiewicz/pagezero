package ide

import (
	"context"
	"errors"

	"pagezero/internal/debugger"
	"pagezero/internal/m6502"
	"pagezero/internal/vice/binmon"
)

// DriveSession is what a DebugSession offers for debugging code that runs
// inside a disk drive (see debugger/drive.go). It is optional: a session
// without it debugs the computer only.
type DriveSession interface {
	Target() binmon.MemSpace
	SetTarget(ctx context.Context, space binmon.MemSpace) error
	EnableTrueDrive(ctx context.Context, unit int) error
	DriveStep(ctx context.Context, mode debugger.StepMode) error
	DriveContinue(ctx context.Context) error
	DriveRunTo(ctx context.Context, addr uint16) error
	DriveRunToLine(ctx context.Context, file string, line int) error
	DriveMemory(ctx context.Context, addr uint16, n int) ([]byte, error)
}

// ErrNoDriveDebug says the session cannot debug a drive.
var ErrNoDriveDebug = errors.New("ide: this session cannot debug a drive")

// ErrRewindDrive says reverse debugging works on the computer only: switch
// the target back first.
var ErrRewindDrive = errors.New("ide: reverse debugging works on the computer, not on a drive")

func (d *Debug) driveSess() (DriveSession, bool) {
	ds, ok := d.sess.(DriveSession)
	return ds, ok
}

// DriveDebug reports whether the session can debug a drive at all (a
// machine-code program on a C64, VICE's text monitor attached).
func (d *Debug) DriveDebug() bool {
	_, ok := d.driveSess()
	return ok && !d.basic && !d.guest && d.mach.ID == "c64"
}

// TargetUnit is the drive (8 to 11) the debugger shows and steps, or 0 for
// the computer.
func (d *Debug) TargetUnit() int {
	if ds, ok := d.driveSess(); ok {
		return debugger.DriveUnit(ds.Target())
	}
	return 0
}

// SetTarget makes the computer (unit 0) or a drive (8 to 11) the CPU the
// debugger shows and steps. done gets the result: debugger.ErrNoTrueDrive
// when the drive runs without true drive emulation (offer EnableTrueDrive),
// debugger.ErrNoDrive when there is no such drive.
func (d *Debug) SetTarget(unit int, done func(error)) {
	ds, ok := d.driveSess()
	if !ok || !d.DriveDebug() && unit != 0 {
		if done != nil {
			done(ErrNoDriveDebug)
		}
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		err := ds.SetTarget(ctx, debugger.DriveSpace(unit))
		d.notify()
		if done != nil {
			done(err)
		}
	}()
}

// EnableTrueDrive turns true drive emulation on for a drive for the rest of
// the session (VICE's resource, not the user's settings).
func (d *Debug) EnableTrueDrive(unit int, done func(error)) {
	ds, ok := d.driveSess()
	if !ok {
		if done != nil {
			done(ErrNoDriveDebug)
		}
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		err := ds.EnableTrueDrive(ctx, unit)
		if done != nil {
			done(err)
		}
	}()
}

// onDrive returns the drive session when a drive is the target.
func (d *Debug) onDrive() (DriveSession, bool) {
	ds, ok := d.driveSess()
	if !ok || debugger.DriveUnit(ds.Target()) == 0 {
		return nil, false
	}
	return ds, true
}

func (d *Debug) driveStep(mode debugger.StepMode) bool {
	ds, ok := d.onDrive()
	if ok {
		d.doRun(func(ctx context.Context) error { return ds.DriveStep(ctx, mode) })
	}
	return ok
}

// fetchDrive fills the parts of a snapshot that make sense for a drive: its
// registers, the disassembly at its PC with the drive code's lines, and its
// memory. The computer's panels (screen, I/O chips, SID, variables, call
// stack) are left empty; DriveUnit tells the UI why.
func (d *Debug) fetchDrive(ctx context.Context, ds DriveSession, req Request, snap *Snapshot) {
	st := snap.Stop
	snap.DriveUnit = debugger.DriveUnit(ds.Target())
	if st == nil || !st.HasDrive {
		snap.fail(WantRegs, errors.New("no drive registers at this stop"))
		return
	}
	snap.Regs, snap.Change = st.Drive, st.DriveChanged
	if req.Want&WantPoints != 0 {
		snap.Points = d.sess.Points()
	}
	if req.Want&WantDisasm != 0 && req.DisasmRows > 0 {
		from := snap.Regs.PC
		if req.DisasmAt {
			from = req.DisasmFrom
		}
		n := min(req.DisasmRows*3, 0x10000-int(from))
		data, err := ds.DriveMemory(ctx, from, n)
		if err != nil {
			snap.fail(WantDisasm, err)
		} else {
			lines := d.driveLines()
			ins := m6502.DisassembleWith(data, from, req.DisasmRows, nil, nil)
			snap.Disasm = make([]DisasmRow, len(ins))
			for i, in := range ins {
				r := DisasmRow{Instr: in, Current: in.Addr == snap.Regs.PC}
				if lines != nil {
					r.File, r.Line, r.HasLine = lines.LineAt(in.Addr)
				}
				snap.Disasm[i] = r
			}
		}
	}
	if req.Want&WantMemory != 0 && req.MemLen > 0 {
		n := min(req.MemLen, 0x10000-int(req.MemAddr))
		data, err := ds.DriveMemory(ctx, req.MemAddr, n)
		if err != nil {
			snap.fail(WantMemory, err)
		} else {
			snap.Mem = MemSnap{Addr: req.MemAddr, Data: data}
		}
	}
}

// driveLines maps the drive code's lines, from the debug information the
// session was started with.
func (d *Debug) driveLines() Lines {
	if d.bps == nil {
		return nil
	}
	return NewDriveLines(d.dinfo(), d.bps.DriveCode())
}

var _ DriveSession = (*debugger.Session)(nil)
