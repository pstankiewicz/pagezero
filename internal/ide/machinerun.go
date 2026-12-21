package ide

import (
	"context"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// Run time errors of machine code programs: every plain run of an assembler
// or C program is watched (debugger.WatchMachine), and what goes wrong is
// published in Status.Runtime like the BASIC errors, at the source line the
// debug information gives for the program counter (or, for a jump into
// nowhere, for the call that led there).

// MachineWatcher is a running watch of a machine code program.
type MachineWatcher interface{ Close() }

// isMachine reports a build the machine code watch understands.
func isMachine(res *build.Result) bool {
	return (res.Language == project.LangASM || res.Language == project.LangC) && res.Output != ""
}

// loadedRanges reads the address range a .prg puts in memory.
func loadedRanges(path string) [][2]uint16 {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() < 3 || st.Size() > 0x10002 {
		return nil
	}
	var hdr [2]byte
	if _, err := f.Read(hdr[:]); err != nil {
		return nil
	}
	lo := int(hdr[0]) | int(hdr[1])<<8
	hi := min(lo+int(st.Size())-2-1, 0xFFFF)
	return [][2]uint16{{uint16(lo), uint16(hi)}}
}

// startMachineWatch installs the watch of a machine code run; nil when it
// cannot (the program then runs unwatched).
func (c *Controller) startMachineWatch(ctx context.Context, sess Session, res *build.Result) MachineWatcher {
	c.mu.Lock()
	c.runGen++
	gen := c.runGen
	c.mu.Unlock()
	lines := NewLines(res.Debug)
	loaded := loadedRanges(res.Output)
	if loaded == nil {
		return nil
	}
	opt := debugger.MachineWatchOptions{
		Lock:   &c.mon,
		Loaded: loaded,
		Notify: func(ev debugger.MachineEvent) {
			e := ev
			re := RuntimeEvent{Machine: &e, BasicLine: -1}
			if lines != nil {
				// the PC, else (a jump into nowhere) the instruction that
				// jumped, else the JSR that led there
				for _, a := range []int{int(ev.PC), ev.From, ev.Caller} {
					if a < 0 || a > 0xFFFF {
						continue
					}
					if file, line, ok := lines.LineAt(uint16(a)); ok {
						re.File, re.Line = file, line
						break
					}
				}
			}
			c.mu.Lock()
			c.faultGen = gen
			c.mu.Unlock()
			c.addRuntime(gen, re)
		},
	}
	wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	w, err := c.deps.WatchMachine(wctx, sess, opt)
	if err != nil {
		return nil
	}
	return w
}

// takeFault reports whether the watch of the last run saw a machine code
// error, and forgets it. Such an emulator is not reused: its CPU may be
// jammed or its program still running wild (a stack wrapping round), and
// that program would hit the next run's checkpoints before the autostart
// resets it. A later run, watched or not, starts from a clean slate.
func (c *Controller) takeFault() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.faultGen != 0 && c.faultGen == c.runGen
	c.faultGen = 0
	return f
}
