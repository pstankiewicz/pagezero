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
