package ide

import (
	"context"
	"errors"

	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// ReadMemory reads one byte of the CPU's view of memory from the emulator
// that run or debug started, through the binary monitor. It blocks for the
// time of one monitor call (callTimeout at most), so callers run it on a
// worker (a run that is not a debug session goes on afterwards). It returns ErrNoSession when no emulator is running.
func (c *Controller) ReadMemory(addr uint16) (byte, error) {
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l == nil {
		return 0, ErrNoSession
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if l.dbg != nil {
		mv, err := l.dbg.sess.ReadMemory(ctx, debugger.BankCPU, addr, 1)
		if err != nil {
			return 0, err
		}
		if len(mv.Data) != 1 {
			return 0, errors.New("ide: short memory read")
		}
		return mv.Data[0], nil
	}
	m, ok := l.sess.(interface{ Client() *binmon.Client })
	if !ok {
		return 0, errors.New("ide: the emulator session has no monitor connection")
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	b, err := m.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: addr, End: addr})
	// The monitor stops the CPU while it answers; a program that only runs
	// (no debugger) must go on, or the check would freeze what it reads.
	if rerr := m.Client().Resume(ctx); err == nil && rerr != nil {
		err = rerr
	}
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

// ReadBytes reads up to n bytes (at most 16) of the CPU's view of memory from
// the stopped program of the debug session, for the values the editor shows
// on hover. It blocks for one monitor call (callTimeout at most): call it
// from a worker. A drive as the target, a running program and an address
// past the end of memory are errors.
func (d *Debug) ReadBytes(addr uint16, n int) ([]byte, error) {
	n = min(n, 16, 0x10000-int(addr))
	if n < 1 {
		return nil, errors.New("ide: nothing to read")
	}
	if err := d.needStopped(); err != nil {
		return nil, err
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
