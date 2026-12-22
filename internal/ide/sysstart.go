package ide

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
	"pagezero/internal/vice/binmon"
)

// A machine code program that loads somewhere other than the BASIC start
// ($C000, say) has no SYS line to start it: VICE's autostart types RUN into
// an empty BASIC and the program just sits in memory. PageZero starts it
// itself, once VICE has loaded it, by typing SYS <load address>.

// SysIO is what the SYS start needs of a running emulator: memory reads and
// writes (the CPU keeps running afterwards) and the keyboard buffer.
type SysIO interface {
	ReadMem(ctx context.Context, addr uint16, n int) ([]byte, error)
	WriteMem(ctx context.Context, addr uint16, data []byte) error
	Feed(ctx context.Context, text string) error
}

// How the SYS start waits; tests shorten them.
var (
	// sysLoadWait is the budget of the wait for the load. It is its own and
	// shorter than callTimeout, so a program that never shows up ends in
	// NoStart, not in a context error.
	sysLoadWait = 10 * time.Second
	sysPoll     = 100 * time.Millisecond
	sysSettle   = 400 * time.Millisecond
)

// sysHeadMax is how many bytes of the program tell that VICE has loaded it.
const sysHeadMax = 8

// sysTarget says how a machine code program is started.
type sysTarget struct {
	Addr uint16 // where SYS jumps: the load address
	Head []byte // the first bytes of the program, as they are in memory
	// Need is set when the program must be started by SYS; Hint when it has
	// no start that PageZero can find or make (the user is told).
	Need, Hint bool
	// Under is set (with Hint) when the load address is where SYS cannot
	// start a program or where the check byte would do harm: Addr is it.
	Under bool
}

// sysUnsafe says whether SYS cannot start a program at addr, or writing the
// check byte there would hit something else than RAM the program owns: zero
// page, stack, the BASIC input buffer and vectors ($0200-$0333, where the
// typed SYS line goes), BASIC ROM ($A000-$BFFF) and I/O, KERNAL ($D000-$FFFF).
func sysUnsafe(addr int) bool {
	return addr < 0x0334 || (addr >= 0xA000 && addr < 0xC000) || addr >= 0xD000
}

// sysTargetOf looks at the built PRG of a machine code run on a C64.
func sysTargetOf(res *build.Result, mach machine.Profile) sysTarget {
	if res == nil || !mach.IsC64() || !isMachine(res) || !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		return sysTarget{}
	}
	f, err := fsutil.OpenRegular(res.Output)
	if err != nil {
		return sysTarget{Hint: true}
	}
	defer f.Close()
	buf := make([]byte, 64)
	n, _ := io.ReadFull(f, buf)
	buf = buf[:n]
	if len(buf) < 3 {
		return sysTarget{Hint: true}
	}
	load := uint16(buf[0]) | uint16(buf[1])<<8
	if load == mach.BasicStart {
		if _, ok := basic.SysAddressAt(buf, mach.BasicStart); ok {
			return sysTarget{}
		}
		return sysTarget{Hint: true} // BASIC start, but no SYS to follow
	}
	head := buf[2:]
	head = head[:min(len(head), sysHeadMax)]
	if int(load)+len(head) > 0x10000 {
		return sysTarget{Hint: true}
	}
	for i := range max(len(head), 1) {
		if sysUnsafe(int(load) + i) {
			return sysTarget{Addr: load, Hint: true, Under: true}
		}
	}
	return sysTarget{Addr: load, Head: append([]byte(nil), head...), Need: true}
}

// sysStart runs launch (which makes VICE load the program) and then types SYS
// once the program is in memory. It reports whether the program was started.
// wait, when set, is called once the program is launched and the wait for the
// load begins.
func sysStart(ctx context.Context, x SysIO, t sysTarget, launch func() error, wait func(), gone <-chan struct{}) (bool, error) {
	if err := sysArm(ctx, x, t); err != nil {
		return false, err
	}
	if err := launch(); err != nil {
		return false, err
	}
	return sysWait(ctx, x, t, wait, gone)
}

// errSysGone ends the wait for a program to load when the emulator exited.
var errSysGone = errors.New("ide: the emulator ended while the program loaded")

// sysArm puts a check byte where the program will load: the load is noticed
// by the program's first bytes appearing at its address, so something else
// must be there first, or an earlier run of the same program would look like
// this one.
func sysArm(ctx context.Context, x SysIO, t sysTarget) error {
	return x.WriteMem(ctx, t.Addr, []byte{^t.Head[0]})
}

// sysWait waits for the program to appear in memory, within sysLoadWait,
// then types SYS. It reports false without an error when the program did not
// appear in time. gone, when not nil, is closed when the emulator ends; the
// wait then stops at once with errSysGone.
func sysWait(ctx context.Context, x SysIO, t sysTarget, wait func(), gone <-chan struct{}) (bool, error) {
	if wait != nil {
		wait()
	}
	deadline := time.Now().Add(sysLoadWait)
	for {
		mem, err := x.ReadMem(ctx, t.Addr, len(t.Head))
		if err == nil && bytes.Equal(mem, t.Head) {
			break
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-gone:
			return false, errSysGone
		case <-time.After(sysPoll):
		}
	}
	// VICE types RUN a moment after the load; SYS goes behind it or in front
	// of it, either way the program runs and RUN finds nothing to do.
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-time.After(sysSettle):
	}
	// The keyboard feed is PETSCII: capitals are the unshifted letters that
	// BASIC reads as a keyword (lower case would be shifted graphics).
	if err := x.Feed(ctx, fmt.Sprintf("SYS %d\r", t.Addr)); err != nil {
		return false, err
	}
	return true, nil
}

// lockedSysIO takes mu around each call, so that the wait for the load does
// not keep the monitor from its other users.
type lockedSysIO struct {
	x  SysIO
	mu sync.Locker
}

func (l lockedSysIO) ReadMem(ctx context.Context, addr uint16, n int) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.x.ReadMem(ctx, addr, n)
}

func (l lockedSysIO) WriteMem(ctx context.Context, addr uint16, data []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.x.WriteMem(ctx, addr, data)
}

func (l lockedSysIO) Feed(ctx context.Context, text string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.x.Feed(ctx, text)
}

// monitorSysIO is SysIO over the binary monitor of a launched VICE.
type monitorSysIO struct{ c *binmon.Client }

func monitorSysIOOf(s Session) (SysIO, error) {
	c, err := monitorOf(s)
	if err != nil {
		return nil, err
	}
	return monitorSysIO{c}, nil
}

func (m monitorSysIO) ReadMem(ctx context.Context, addr uint16, n int) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	b, err := m.c.MemoryGet(cctx, binmon.MemoryRange{Space: binmon.MemMain, Start: addr, End: addr + uint16(n-1)})
	_ = m.c.Resume(cctx) // a monitor command stops the CPU until then
	return b, err
}

func (m monitorSysIO) WriteMem(ctx context.Context, addr uint16, data []byte) error {
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	err := m.c.MemorySet(cctx, binmon.MemMain, 0, addr, data, false)
	_ = m.c.Resume(cctx)
	return err
}

func (m monitorSysIO) Feed(ctx context.Context, text string) error {
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	err := m.c.KeyboardFeed(cctx, text)
	_ = m.c.Resume(cctx)
	return err
}

// debugSysIO is SysIO over a debugger session, which keeps its own books of
// whether the CPU runs.
type debugSysIO struct{ d DebugSession }

func (d debugSysIO) ReadMem(ctx context.Context, addr uint16, n int) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	v, err := d.d.ReadMemory(cctx, "", addr, n)
	return v.Data, err
}

func (d debugSysIO) WriteMem(ctx context.Context, addr uint16, data []byte) error {
	return d.d.WriteMemory(ctx, "", addr, data)
}

func (d debugSysIO) Feed(ctx context.Context, text string) error {
	k, ok := d.d.(interface {
		KeyboardFeed(ctx context.Context, text string) error
	})
	if !ok {
		return errors.New("ide: the debug session cannot type")
	}
	return k.KeyboardFeed(ctx, text)
}
