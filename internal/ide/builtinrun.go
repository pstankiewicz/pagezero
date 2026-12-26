package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/disk"
	"pagezero/internal/machine"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// Debugging on the built-in emulator (docs/emulator.md): the same debug
// session as with VICE, on the machine of the emulator panel. The UI owns
// that machine; a Job carries the function that attaches the debugger to it
// (Job.Builtin), so this package does not depend on the emulator.

// BuiltinAttach attaches the debugger to the built-in machine with the CPU
// held, before the program starts. It returns the debug session and the
// session the controller watches for its end; internal/emu's Debugger is
// both.
type BuiltinAttach func(ctx context.Context, opt debugger.Options) (DebugSession, Session, error)

// builtinSession is what marks a debug session as the built-in machine's.
type builtinSession interface{ Builtin() bool }

// builtinSig is the launch signature of a built-in machine session: no VICE
// run reuses it.
const builtinSig = "builtin"

// Errors of a debug start on the built-in machine; the UI has a sentence for
// each.
var (
	// ErrBuiltinBasic: the built-in machine has no BASIC debugger.
	ErrBuiltinBasic = errors.New("BASIC programs are debugged in VICE: the built-in emulator has no BASIC debugger")
	// ErrBuiltinNotPRG: only a PRG starts under the built-in debugger.
	ErrBuiltinNotPRG = errors.New("only a PRG program or a disk image can be debugged in the built-in emulator; cartridges and tapes need VICE")
	// ErrBuiltinMachine: the built-in emulator is a C64.
	ErrBuiltinMachine = errors.New("the built-in emulator is a C64")
	// ErrBuiltinExtension: a BASIC extension or a language that runs inside
	// the emulator needs VICE.
	ErrBuiltinExtension = errors.New("programs that need a BASIC extension or an interpreter cartridge are debugged in VICE")
)

// builtinRefusal says why a build cannot be debugged on the built-in
// machine, or nil.
func builtinRefusal(res *build.Result, mach machine.Profile) error {
	switch {
	case !mach.IsC64():
		return ErrBuiltinMachine
	case isBasic(res):
		return ErrBuiltinBasic
	case res.Dialect != "" || res.Guest != nil || res.Loader != "":
		return ErrBuiltinExtension
	case res.Language == project.LangCart || !builtinStartable(res.Output):
		return ErrBuiltinNotPRG
	}
	return nil
}

// builtinStartable says the built-in machine starts a file: a PRG, or a D64,
// D71 or D81 image (its first PRG).
func builtinStartable(out string) bool {
	if strings.EqualFold(filepath.Ext(out), ".prg") {
		return true
	}
	f, ok := disk.FormatForPath(out)
	return ok && (f == disk.D64 || f == disk.D71 || f == disk.D81)
}

// runBuiltin debugs a finished build on the built-in machine.
func (c *Controller) runBuiltin(ctx context.Context, job Job, set settings.Settings, res *build.Result, mach machine.Profile, blocks []preload.Block) func(*Status) {
	if err := builtinRefusal(res, mach); err != nil {
		return func(st *Status) { st.Kind = KindError; st.Err = &RunError{Err: err} }
	}
	c.publish(func(st *Status) {
		st.Kind = KindLaunching
		st.X16, st.MEGA65, st.Builtin = false, false, true
		st.Runtime = nil
		st.RuntimeSeq++
		st.SysStarted, st.NoStart, st.SysUnder, st.SysWaiting = false, false, false, false
		st.Debug = DebugStatus{}
	}, false)
	var sess Session
	dbg, err := c.startDebugWith(ctx, res, set, mach, func(ctx context.Context, opt debugger.Options) (DebugSession, error) {
		opt.Rewind = debugger.RewindOptions{} // VICE only
		ds, s, err := job.Builtin(ctx, opt)
		sess = s
		return ds, err
	})
	if err != nil {
		if sess != nil {
			_ = sess.Stop()
		}
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		return func(st *Status) { st.Kind = KindError; st.Err = &RunError{Err: err} }
	}
	job.Restart = false
	img, why := imageOf(res)
	l := &live{sess: sess, sig: builtinSig, dbg: dbg, preload: blocks}
	c.mu.Lock()
	l.job, l.res, l.img, l.why = job, res, img, why
	l.stamp = stampOfResult(res)
	if ctx.Err() != nil || c.shut {
		c.mu.Unlock()
		dbg.Close()
		l.byUs.Store(true)
		_ = sess.Stop()
		return func(st *Status) { st.Kind = KindCancelled }
	}
	c.sess = l
	c.mu.Unlock()
	go c.watch(l)
	c.publish(func(st *Status) {
		st.Kind = KindRunning
		st.X16, st.X16Debug, st.MEGA65, st.Builtin = false, false, false, true
		st.Debug = dbg.Status()
	}, false)
	actx, acancel := context.WithTimeout(ctx, callTimeout)
	so := startOptions(res, mach)
	so.Preload = blocks
	err = dbg.sess.Autostart(actx, res.Output, so)
	acancel()
	if err != nil {
		c.endSession()
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		return func(st *Status) {
			st.Kind = KindError
			st.Err = &RunError{Err: fmt.Errorf("starting the program: %w", err)}
		}
	}
	return nil
}
