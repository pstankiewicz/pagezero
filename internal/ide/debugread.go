package ide

import (
	"context"
	"errors"

	"pagezero/internal/debugger"
)

// MaxReadMemory bounds one ReadMemory call.
const MaxReadMemory = 4096

// Registers reads the registers of the stopped program of the debug session.
// It blocks for one monitor call (callTimeout at most): call it from a
// worker. A running program and a drive as the target are errors.
func (d *Debug) Registers() (debugger.Registers, error) {
	if !d.Status().Stopped() {
		return debugger.Registers{}, ErrNoSession
	}
	if d.TargetUnit() != 0 {
		return debugger.Registers{}, ErrNoDriveDebug
	}
	r, _, err := d.sess.Registers()
	return r, err
}

// ReadMemory reads n bytes (1 to MaxReadMemory) of the CPU's view of memory
// from the stopped program of the debug session, up to the end of memory.
// It blocks for one monitor call (callTimeout at most): call it from a
// worker.
func (d *Debug) ReadMemory(addr uint16, n int) ([]byte, error) {
	if n < 1 || n > MaxReadMemory || int(addr)+n > 0x10000 {
		return nil, errors.New("ide: bad memory range")
	}
	if !d.Status().Stopped() {
		return nil, ErrNoSession
	}
	if d.TargetUnit() != 0 {
		return nil, ErrNoDriveDebug
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, addr, n)
	if err != nil {
		return nil, err
	}
	if len(mv.Data) < n {
		return nil, errors.New("ide: short memory read")
	}
	return mv.Data[:n], nil
}

// PeekBasicLine reads CURLIN ($39/$3A) of the running program, for a BASIC
// line sampler: the session halts the CPU for the one read. ok is false
// when the program is stopped (a stop is no sample) or a drive is the
// target. It blocks for one monitor call (callTimeout at most): call it from
// a worker.
func (d *Debug) PeekBasicLine() (lo, hi byte, ok bool, err error) {
	st := d.Status()
	if !st.Active {
		return 0, 0, false, ErrNoSession
	}
	if st.Stopped() || d.TargetUnit() != 0 {
		return 0, 0, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, 0x39, 2)
	if err != nil {
		if !d.Status().Active {
			return 0, 0, false, ErrNoSession
		}
		if d.Status().Stopped() {
			return 0, 0, false, nil // it stopped meanwhile
		}
		return 0, 0, false, err
	}
	if len(mv.Data) < 2 {
		return 0, 0, false, errors.New("ide: short memory read")
	}
	return mv.Data[0], mv.Data[1], true, nil
}
