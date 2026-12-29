package ide

import (
	"context"
	"errors"
	"time"

	"pagezero/internal/debugger"
)

// MaxReadMemory bounds one ReadMemory call.
const MaxReadMemory = 4096

// Registers reads the registers of the stopped program of the debug session.
// It blocks for one monitor call (callTimeout at most): call it from a
// worker. A running program and a drive as the target are errors.
func (d *Debug) Registers() (debugger.Registers, error) {
	if err := d.needStopped(); err != nil {
		return debugger.Registers{}, err
	}
	if d.TargetUnit() != 0 {
		return debugger.Registers{}, ErrNoDriveDebug
	}
	r, _, err := d.sess.Registers()
	return r, err
}

// needStopped is nil for a stopped program, ErrRunning for a running one and
// ErrNoSession when there is no debug session.
func (d *Debug) needStopped() error {
	st := d.Status()
	switch {
	case st.Stopped():
		return nil
	case st.Active:
		return ErrRunning
	}
	return ErrNoSession
}

// ReadMemory reads n bytes (1 to MaxReadMemory) of the CPU's view of memory
// from the stopped program of the debug session, up to the end of memory.
// It blocks for one monitor call (callTimeout at most): call it from a
// worker.
func (d *Debug) ReadMemory(addr uint16, n int) ([]byte, error) {
	return d.ReadMemoryWithin(context.Background(), callTimeout, addr, n)
}

// ReadMemoryWithin is ReadMemory for an optional read: it ends when ctx is
// done or after timeout (callTimeout at most).
func (d *Debug) ReadMemoryWithin(parent context.Context, timeout time.Duration, addr uint16, n int) ([]byte, error) {
	if n < 1 || n > MaxReadMemory || int(addr)+n > 0x10000 {
		return nil, errors.New("ide: bad memory range")
	}
	if err := d.needStopped(); err != nil {
		return nil, err
	}
	if d.TargetUnit() != 0 {
		return nil, ErrNoDriveDebug
	}
	ctx, cancel := context.WithTimeout(parent, min(timeout, callTimeout))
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

// PokeMemory writes data at addr in the CPU's view of memory (RAM under a
// ROM, the chips in the I/O area) and returns the bytes read back, in one
// halt of the CPU: a running program is paused for it and goes on, a stopped
// one stays stopped. Unlike WriteMemory it waits for the result. It blocks
// for one monitor call (callTimeout at most): call it from a worker.
func (d *Debug) PokeMemory(addr uint16, data []byte) ([]byte, error) {
	if len(data) < 1 || len(data) > MaxReadMemory || int(addr)+len(data) > 0x10000 {
		return nil, errors.New("ide: bad memory range")
	}
	if !d.Status().Active {
		return nil, ErrNoSession
	}
	if d.TargetUnit() != 0 {
		return nil, ErrNoDriveDebug
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var back []byte
	err := d.sess.WithHalted(ctx, func(h debugger.Halted) error {
		if err := h.Write(debugger.BankCPU, addr, data); err != nil {
			return err
		}
		b, err := h.Read(debugger.BankCPU, addr, len(data))
		if err != nil {
			return err
		}
		if len(b) < len(data) {
			return errors.New("ide: short memory read")
		}
		back = append([]byte(nil), b[:len(data)]...)
		return nil
	})
	d.mu.Lock()
	d.gen++ // the panels read again
	d.mu.Unlock()
	d.notify()
	if err != nil {
		return nil, err
	}
	return back, nil
}
