package ide

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// Access to the memory and the picture of the emulator that run or debug
// started, whether the program runs or is stopped, for the MCP server's
// screen and keyboard tools. A debug session does it through the debugger
// (which keeps its own books of the CPU); a plain run through the binary
// monitor, resuming the CPU afterwards.

// monitorClient is a session with a binary monitor connection
// (*vice.Session).
type monitorClient interface{ Client() *binmon.Client }

// WithHalted runs f while the CPU of the running emulator is held, so what f
// reads and writes is one moment of the program: a running program goes on
// afterwards, a stopped one stays stopped. f must be quick. It blocks for a
// few monitor calls: call it from a worker. ErrNoSession: nothing runs.
func (c *Controller) WithHalted(f func(h debugger.Halted) error) error {
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l == nil {
		return ErrNoSession
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if l.dbg != nil {
		if l.dbg.TargetUnit() != 0 {
			return ErrNoDriveDebug
		}
		return l.dbg.sess.WithHalted(ctx, f)
	}
	m, ok := l.sess.(monitorClient)
	if !ok {
		return errors.New("ide: the emulator session has no monitor connection")
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	h := &monHalted{ctx: ctx, c: m.Client()}
	err := f(h)
	// The monitor stops the CPU while it answers; a plain run goes on.
	if rerr := m.Client().Resume(ctx); err == nil && rerr != nil {
		err = rerr
	}
	return err
}

// ScreenPicture grabs the picture of the running emulator (palette indices),
// as Debug.GrabScreen does, also for a plain run.
func (c *Controller) ScreenPicture() (binmon.Display, error) {
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l == nil {
		return binmon.Display{}, ErrNoSession
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if l.dbg != nil {
		return l.dbg.GrabScreen(ctx)
	}
	m, ok := l.sess.(monitorClient)
	if !ok {
		return binmon.Display{}, ErrNoScreen
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	d, err := m.Client().DisplayGet(ctx, true)
	if rerr := m.Client().Resume(ctx); err == nil && rerr != nil {
		err = rerr
	}
	return d, err
}

// monHalted is debugger.Halted on a bare monitor connection.
type monHalted struct {
	ctx   context.Context
	c     *binmon.Client
	banks map[string]uint16
}

func (h *monHalted) bank(name string) (uint16, error) {
	if name == "" {
		name = debugger.BankCPU
	}
	if h.banks == nil {
		bs, err := h.c.BanksAvailable(h.ctx)
		if err != nil {
			return 0, err
		}
		h.banks = make(map[string]uint16, len(bs))
		for _, b := range bs {
			h.banks[b.Name] = b.ID
		}
	}
	id, ok := h.banks[name]
	if !ok && (name == debugger.BankRAM || name == debugger.BankIO) {
		id, ok = h.banks[debugger.BankCPU] // a machine without banking (xvic)
	}
	if !ok {
		return 0, fmt.Errorf("ide: VICE has no memory bank %q", name)
	}
	return id, nil
}

func (h *monHalted) PC() (uint16, error) {
	return 0, errors.New("ide: the program counter is not read in a plain run")
}

func (h *monHalted) Read(bank string, addr uint16, n int) ([]byte, error) {
	if n < 1 || int(addr)+n > 0x10000 {
		return nil, errors.New("ide: bad memory range")
	}
	id, err := h.bank(bank)
	if err != nil {
		return nil, err
	}
	b, err := h.c.MemoryGet(h.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: id, Start: addr, End: addr + uint16(n-1)})
	if err != nil {
		return nil, err
	}
	if len(b) < n {
		return nil, errors.New("ide: short memory read")
	}
	return b[:n], nil
}

func (h *monHalted) Write(bank string, addr uint16, data []byte) error {
	id, err := h.bank(bank)
	if err != nil {
		return err
	}
	return h.c.MemorySet(h.ctx, binmon.MemMain, id, addr, data, false)
}

// SetWarp turns the speed limit of the running emulator off (on) or back to
// 100 percent (off) through the monitor, for the MCP server's run option
// warp. ErrNoSession: nothing runs.
func (c *Controller) SetWarp(on bool) error {
	c.mu.Lock()
	l := c.sess
	set := c.deps.SetWarp
	c.mu.Unlock()
	if l == nil {
		return ErrNoSession
	}
	if set == nil {
		return errors.New("ide: no warp control")
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if l.dbg != nil && l.dbg.TargetUnit() == 0 {
		// A command sent behind the debugger's back stops the CPU for a
		// moment: the debugger would report that as a stop nobody asked for
		// (run with ti and warp stayed stopped at reset). Under the
		// debugger the change is made while the CPU is held.
		return l.dbg.sess.WithHalted(ctx, func(debugger.Halted) error { return set(ctx, l.sess, on) })
	}
	return set(ctx, l.sess, on)
}

// driveOff reports whether drive 8 of l was switched off.
func (c *Controller) driveOff(l *live) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return l.drive8Off
}

// SetDrive8 switches drive 8 of the running emulator off (off) or back on,
// for the MCP tool drive. ErrNoSession: nothing runs; the errors of
// vice.SetDrive8 and ErrDrive8Unsupported say why it cannot be done. An
// emulator whose drive 8 was switched off is not reused by the next run.
func (c *Controller) SetDrive8(off bool) error {
	c.mu.Lock()
	l := c.sess
	set := c.deps.SetDrive8
	c.mu.Unlock()
	if l == nil {
		return ErrNoSession
	}
	if set == nil {
		return ErrDrive8Unsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var err error
	if l.dbg != nil && l.dbg.TargetUnit() == 0 {
		// Held CPU under the debugger, as in SetWarp.
		err = l.dbg.sess.WithHalted(ctx, func(debugger.Halted) error { return set(ctx, l.sess, off) })
	} else {
		c.mon.Lock()
		defer c.mon.Unlock()
		err = set(ctx, l.sess, off)
		if m, ok := l.sess.(monitorClient); ok {
			// Resource commands stop the CPU in the monitor: let the program go on.
			_ = m.Client().Resume(context.WithoutCancel(ctx))
		}
	}
	if err == nil || errors.Is(err, vice.ErrDrive8Off) || errors.Is(err, vice.ErrDrive8On) {
		c.mu.Lock()
		l.drive8Off = off && (err == nil || errors.Is(err, vice.ErrDrive8Off))
		c.mu.Unlock()
	}
	return err
}
