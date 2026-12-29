package ide

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/vice/binmon"
)

// ErrNoSession is returned by WriteMemory when no emulator is running.
var ErrNoSession = errors.New("ide: no emulator is running")

// ErrRunning is returned by the debug session reads (registers, memory) while
// the program runs: the emulator is alive, the program must be paused first.
var ErrRunning = errors.New("ide: the program is running: call pause first")

// memJob is one write to emulator memory, waiting in the queue.
type memJob struct {
	addr uint16
	data []byte
}

// SessionRunning reports whether an emulator started by the controller (run
// or debug) is running and can take memory writes.
func (c *Controller) SessionRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sess != nil
}

// DebugInfo returns the debug information of the last build, or of the
// debug session; nil when there is none. Graphics editors look labels up in
// it to find where an asset lives.
func (c *Controller) DebugInfo() *debuginfo.Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess != nil && c.sess.dbg != nil && c.sess.dbg.dinfo() != nil {
		return c.sess.dbg.dinfo()
	}
	if c.st.Result != nil && c.st.Result.Debug != nil {
		return c.st.Result.Debug
	}
	return nil
}

// RenameDebugFile makes the address maps (of the last build and of a debug
// session) name a renamed project file or folder by its new path, until the
// next build replaces them. Paths are project-relative.
func (c *Controller) RenameDebugFile(from, to string) {
	c.mu.Lock()
	var infos []*debuginfo.Info
	if c.sess != nil && c.sess.dbg != nil {
		infos = append(infos, c.sess.dbg.dinfo())
	}
	if c.st.Result != nil {
		infos = append(infos, c.st.Result.Debug)
	}
	c.mu.Unlock()
	for i, in := range infos {
		if in != nil && (i == 0 || in != infos[0]) {
			in.RenameFile(from, to)
		}
	}
}

// WriteMemory writes bytes at addr in the memory of the running emulator,
// through the binary monitor, without stopping the program for longer than
// the write. The writes of one controller are done in the order they were
// asked for, one at a time, in the background; it returns at once. The error
// of a write that failed is in MemoryError. Waiting writes to the same bytes
// are merged (the last values win); when too many wait, the write is refused
// with ErrWritesBusy.
func (c *Controller) WriteMemory(addr uint16, data []byte) error {
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return fmt.Errorf("ide: write of %d bytes at $%04X does not fit", len(data), addr)
	}
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l == nil {
		return ErrNoSession
	}
	c.wmu.Lock()
	if err := c.wq.add(addr, data); err != nil {
		c.wmu.Unlock()
		return err
	}
	start := !c.wrun
	c.wrun = true
	c.wmu.Unlock()
	if start {
		go c.drainWrites()
	}
	return nil
}

// MemoryError returns the error of the last failed memory write, and clears
// it.
func (c *Controller) MemoryError() error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	err := c.werr
	c.werr = nil
	return err
}

func (c *Controller) drainWrites() {
	defer recoverQuietly()
	for {
		c.wmu.Lock()
		job, ok := c.wq.next()
		if !ok {
			c.wrun = false
			c.wmu.Unlock()
			return
		}
		c.wmu.Unlock()

		c.mu.Lock()
		l := c.sess
		c.mu.Unlock()
		var err error
		if l == nil {
			err = ErrNoSession
		} else {
			err = c.writeSession(l, job)
		}
		if err != nil {
			c.wmu.Lock()
			c.werr = err
			c.wmu.Unlock()
			c.wake()
		}
	}
}

func (c *Controller) writeSession(l *live, job memJob) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if l.dbg != nil {
		return l.dbg.sess.WriteMemory(ctx, debugger.BankCPU, job.addr, job.data)
	}
	m, ok := l.sess.(interface{ Client() *binmon.Client })
	if !ok {
		return errors.New("ide: the emulator session has no monitor connection")
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	// The write stops the CPU in the monitor; Resume lets the program go on.
	defer func() { _ = m.Client().Resume(context.WithoutCancel(ctx)) }()
	return m.Client().MemorySet(ctx, binmon.MemMain, 0, job.addr, job.data, false)
}
