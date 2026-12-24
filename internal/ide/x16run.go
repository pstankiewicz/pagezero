package ide

import (
	"context"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
	"pagezero/internal/settings"
	"pagezero/internal/x16emu"
	"pagezero/internal/xmega65"
)

// x16Sig is the launch signature of an x16emu session. No VICE run has it,
// so a VICE run never reuses x16emu, and the VICE-only comforts (sound
// through the monitor, the window) leave it alone.
const x16Sig = "x16emu"

// launchX16 starts x16emu; tests replace it through Deps.LaunchX16.
func launchX16(cfg x16emu.Config) (Session, error) {
	p, err := x16emu.Launch(cfg)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// shutdownAll stops the emulators of the whole process: VICE's, x16emu and
// xmega65.
func shutdownAll(vice func() error) func() error {
	return func() error {
		x16emu.Shutdown()
		xmega65.Shutdown()
		if vice != nil {
			return vice()
		}
		return nil
	}
}

// firstBreakpoint is the address of the first enabled, unconditional
// breakpoint of the build, for x16emu's -debug <address>: x16emu takes
// one breakpoint on its command line and no more from the outside.
func (c *Controller) firstBreakpoint(res *build.Result) (uint16, bool) {
	lines := NewLines(res.Debug)
	for _, b := range c.Breakpoints.List() {
		if b.Disabled || b.Conditional() {
			continue
		}
		if a, ok := b.Address(); ok {
			return a, true
		}
		if lines == nil || !b.Resolved {
			continue
		}
		if as := lines.AddrsOf(b.File, b.Line); len(as) > 0 {
			return as[0], true
		}
	}
	return 0, false
}

// runX16 runs a built program in x16emu: no monitor, so no watches, no
// reuse and no debugger of PageZero's. Debug starts x16emu with its own
// debugger enabled and stopped at the first breakpoint.
func (c *Controller) runX16(ctx context.Context, job Job, set settings.Settings, res *build.Result, mach machine.Profile, exe string) func(*Status) {
	// BASIC 3.5 or 7.0 is another machine's; X16 BASIC and plain V2 run.
	if d, ok := basic.DialectByID(res.Dialect); ok && d.IsMachine() && d.Machine().ID != mach.ID {
		dm := d.Machine()
		return func(st *Status) {
			st.Kind = KindNotC64
			st.DialectName = d.Name
			st.DialectMachine = dm.ShortName
			st.MachineName = mach.ShortName
		}
	}
	if !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		return func(st *Status) {
			st.Kind = KindC64Only
			st.C64Only = C64OnlyNotPRG
			st.MachineName = mach.ShortName
		}
	}
	cfg := x16emu.Config{Exe: exe, PRG: res.Output, Run: true, Mute: !set.Emulator.Sound, Debug: job.Debug}
	if filepath.IsAbs(job.Project.Root) {
		cfg.WorkDir = job.Project.Root
	}
	safe, err := x16emu.SafePRG(cfg)
	if err != nil {
		return func(st *Status) {
			st.Kind = KindC64Only
			st.C64Only = C64OnlyComma
			st.MachineName = mach.ShortName
		}
	}
	cfg = safe
	if job.Debug {
		cfg.DebugAt, cfg.HasAt = c.firstBreakpoint(res)
	}
	c.endSession()
	c.publish(func(st *Status) {
		st.Kind = KindLaunching
		st.X16, st.MEGA65 = true, false
		st.Builtin = false
		st.Runtime = nil
		st.RuntimeSeq++
	}, false)
	launch := c.deps.LaunchX16
	if launch == nil {
		launch = launchX16
	}
	sess, err := launch(cfg)
	if err != nil {
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		return c.crashed(err, err.Error())
	}
	job.Restart = false
	l := &live{sess: sess, sig: x16Sig}
	c.mu.Lock()
	l.job, l.res, l.img, l.why = job, res, nil, ReloadNoImage
	l.stamp = stampOfResult(res)
	if ctx.Err() != nil || c.shut {
		c.mu.Unlock()
		l.byUs.Store(true)
		_ = sess.Stop()
		return func(st *Status) { st.Kind = KindCancelled }
	}
	c.sess = l
	c.mu.Unlock()
	go c.watch(l)
	debugAt, hasAt := cfg.DebugAt, cfg.HasAt
	return func(st *Status) {
		st.Kind = KindRunning
		st.X16, st.MEGA65 = true, false
		st.Builtin = false
		st.X16Debug = job.Debug
		st.X16DebugAt, st.X16HasAt = debugAt, hasAt
	}
}
