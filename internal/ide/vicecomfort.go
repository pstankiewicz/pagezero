package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// This file holds the small conveniences around the emulator: reusing the
// running one, remembering its window, muting it and restarting the program.

// reusable returns the running emulator of this controller when it can take
// another program: it is a plain run (no debugger) whose process is still
// there. Nil otherwise.
func (c *Controller) reusable() *live {
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l == nil || l.dbg != nil {
		return nil
	}
	select {
	case <-l.sess.Exited():
		return nil
	default:
	}
	return l
}

// watchReleaser is a run watch that can hand the emulator over to the
// watch of the next run (*debugger.BasicWatch, *debugger.MachineWatch).
type watchReleaser interface {
	Release(ctx context.Context) error
}

// releaseWatch ends the watch of the run of l before another run reuses its
// emulator: a watch that is only closed keeps reading the monitor's events,
// so the next run's watch would miss its stops and report nothing. It is
// called without c.mon: the watch may need it to finish a stop.
func (c *Controller) releaseWatch(ctx context.Context, l *live) error {
	c.mu.Lock()
	w := l.watch
	c.mu.Unlock()
	r, ok := w.(watchReleaser)
	if !ok {
		return nil // none, or one that only closes (closeWatch)
	}
	rctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return r.Release(rctx)
}

// launchSig says how an emulator is started, apart from what may change
// while it runs (the sound and the window) and the program itself. Two runs
// with the same signature can share one emulator.
func launchSig(cfg vice.Config, res *build.Result, loader string) string {
	cfg.Window, cfg.Mute = vice.Geometry{}, false
	cfg.InjectPRG = loader == "" && strings.EqualFold(filepath.Ext(res.Output), ".prg")
	return fmt.Sprintf("%#v", cfg)
}

// isCartRun reports whether the result is a cartridge, which VICE takes
// only at its start.
func isCartRun(res *build.Result) bool {
	return res.Language == project.LangCart || strings.EqualFold(filepath.Ext(res.Output), ".crt")
}

// captureWindow remembers where the window of l is now.
func (c *Controller) captureWindow(l *live) {
	c.mon.Lock()
	defer c.mon.Unlock()
	c.captureWindowLocked(l)
}

// captureWindowLocked is captureWindow for a caller that holds c.mon.
func (c *Controller) captureWindowLocked(l *live) {
	if l == nil || l.machine == "" || c.deps.ReadWindow == nil || c.deps.SaveWindow == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	g, err := c.deps.ReadWindow(ctx, l.sess)
	if err != nil {
		return
	}
	l.winMu.Lock()
	same := g == l.lastWin
	l.lastWin = g
	l.winMu.Unlock()
	if !same {
		c.deps.SaveWindow(l.machine, g)
	}
}

// resume lets the emulation go on after a monitor command.
func (c *Controller) resume(ctx context.Context, s Session) {
	if c.deps.Resume != nil {
		_ = c.deps.Resume(ctx, s)
	}
}

// trackWindow remembers the window of l every few seconds while the emulator
// runs, because the monitor is gone once the user closes the window.
//
// Measured on VICE 3.10 with a program counting in a loop: four resource
// reads and a resume every 5 s cost no measurable speed (101.8k against
// 101.7k counts/s), 80 polls in 10 s (20 times as often) cost 4 percent, so
// about half a millisecond per poll. The poll is skipped while a debugger
// or a run watch holds the CPU: the resume would let a stopped program go.
func (c *Controller) trackWindow(l *live) {
	defer recoverQuietly()
	t := time.NewTicker(windowPollTime)
	defer t.Stop()
	for {
		select {
		case <-l.sess.Exited():
			return
		case <-t.C:
			c.mu.Lock()
			held := l.dbg != nil || l.watch != nil
			c.mu.Unlock()
			if !held {
				c.pollWindow(l)
			}
		}
	}
}

// pollWindow reads the window of a plain run and lets the CPU go on, both
// under c.mon: a hold of Apply Changes is never cut short by this Resume.
func (c *Controller) pollWindow(l *live) {
	c.mon.Lock()
	defer c.mon.Unlock()
	c.captureWindowLocked(l)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	c.resume(ctx, l.sess)
	cancel()
}

// Restart builds the program (incrementally: nothing is rebuilt when no
// source changed), resets the emulator and starts the result, so a source
// that Apply Changes refused is in the program that starts. A failed build
// keeps the running program. Under the debugger the same debug session goes
// on: its breakpoints and watches stay and the program starts again (a
// stopped program is let go first); that part runs in the background. It
// returns ErrNoSession when nothing runs, and ErrBusy while a job does.
func (c *Controller) Restart() error {
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	l := c.sess
	if l == nil || l.res == nil || l.job.Project == nil {
		c.mu.Unlock()
		return ErrNoSession
	}
	if d := l.dbg; d != nil {
		c.busy = true
		ctx, cancel := context.WithCancel(context.Background())
		c.cancel = cancel
		job := l.job
		c.mu.Unlock()
		c.publish(func(st *Status) { st.Kind = KindBuilding; st.Target = job.Target }, false)
		go c.goDo(cancel, func() func(*Status) { return c.rebuildDebug(ctx, l, d, job) })
		return nil
	}
	job := l.job
	job.Restart = true
	c.mu.Unlock()
	return c.Start(job)
}

// rebuildDebug builds the program of a debug session again and, when the
// build is fine, starts it in the same session. The last result is replaced,
// so the next Apply Changes compares with what runs now.
func (c *Controller) rebuildDebug(ctx context.Context, l *live, d *Debug, job Job) func(*Status) {
	fail := func(err error) func(*Status) {
		return func(st *Status) { st.Kind = KindError; st.Err = err }
	}
	set, err := c.deps.LoadSettings()
	if err != nil {
		return fail(err)
	}
	bopts := build.Options{Settings: set, Compilers: c.deps.Compilers, Trusted: job.Trusted,
		Incremental: true, Profile: project.ProfileDebug}
	res, err := c.deps.Build(ctx, job.Project, job.Target, bopts)
	if ctx.Err() != nil {
		return func(st *Status) { st.Kind = KindCancelled }
	}
	if err != nil {
		return fail(err)
	}
	errs, warns := count(res.Diagnostics)
	built := func(st *Status) {
		st.Kind = KindBuilt
		if !res.OK {
			st.Kind = KindBuildFailed
		}
		st.Result = res
		st.Diagnostics = res.Diagnostics
		st.DiagSeq++
		st.Errors, st.Warnings = errs, warns
	}
	if !res.OK {
		return built // the program keeps running as it was
	}
	c.resolveBreakpoints(res)
	img, why := imageOf(res)
	c.mu.Lock()
	gone := c.sess != l
	inject := l.inject
	if !gone {
		l.res, l.img, l.why = res, img, why
	}
	c.mu.Unlock()
	if gone {
		return fail(ErrNoReload)
	}
	// The preloaded targets are built again too, so a restart never writes
	// blocks of an older build.
	var blocks []preload.Block
	if specs := PreloadSpecs(job.Project, job.Target, job.Preload); len(specs) > 0 {
		blocks, err = resolveRunPreload(ctx, job.Project, job.Target, specs, c.deps.Build, bopts, res.Output)
		if err != nil {
			if ctx.Err() != nil {
				return func(st *Status) { st.Kind = KindCancelled }
			}
			return fail(&RunError{Err: err})
		}
	}
	c.mu.Lock()
	l.preload = blocks
	c.mu.Unlock()
	d.reloaded(ctx, res)
	err = c.restartDebug(ctx, d, res, inject, blocks, l.sess.Exited())
	c.mu.Lock()
	gone = c.sess != l
	c.mu.Unlock()
	if ctx.Err() != nil {
		return func(st *Status) { st.Kind = KindCancelled } // stopped by the user
	}
	if errors.Is(err, errSysGone) {
		return c.goneStatus(l.sess)
	}
	if gone {
		// The emulator ended by itself (closed or crashed); the exit watcher
		// has published why, so the status is left as it is.
		return func(*Status) {}
	}
	if err != nil {
		return fail(err)
	}
	return func(st *Status) {
		built(st)
		st.Kind = KindRunning
		st.Debug = d.Status()
	}
}

// restartDebug starts the program again inside the running debug session.
func (c *Controller) restartDebug(jobCtx context.Context, d *Debug, res *build.Result, inject bool, blocks []preload.Block, gone <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(jobCtx, callTimeout)
	defer cancel()
	var err error
	var t sysTarget
	sysDone := false
	if res.Language == project.LangCart {
		err = d.sess.Reset(ctx, true)
	} else {
		so := startOptions(res, d.mach)
		so.Inject = inject
		so.Preload = blocks
		if t = sysTargetOf(res, d.mach); t.Need && !inject && c.deps.SysIO != nil && !d.builtin {
			so.StartAddr, so.HasStartAddr = t.Addr, true
			// The wait for the load has its own budget (sysLoadWait), not
			// what is left of the autostart's.
			sysDone, err = sysStart(jobCtx, debugSysIO{d.sess}, t, func() error { return d.sess.Autostart(ctx, res.Output, so) }, func() {
				c.publish(func(st *Status) { st.Kind, st.SysWaiting = KindRunning, true }, false)
			}, gone)
		} else {
			err = d.sess.Autostart(ctx, res.Output, so)
		}
	}
	if err != nil {
		return fmt.Errorf("restarting the program: %w", err)
	}
	d.mu.Lock()
	d.restarts++
	d.mu.Unlock()
	c.publish(func(st *Status) {
		st.Debug = d.Status()
		st.SysWaiting = false
		if t.Need || t.Hint {
			st.SysStart, st.SysStarted, st.SysUnder = t.Addr, sysDone, t.Under
			st.NoStart = t.Hint || !sysDone
		}
	}, false)
	return nil
}

// ToggleSound flips "sound" in the settings and applies it to the running
// emulator. It returns the new state; applied is false when no emulator
// was running to change (the next start has it).
func (c *Controller) ToggleSound() (on, applied bool, err error) {
	set, err := c.deps.LoadSettings()
	if err != nil {
		return false, false, err
	}
	on = !set.Emulator.Sound
	if path, perr := c.deps.SettingsPath(); perr == nil {
		if err := settings.SetEmulatorSound(path, on); err != nil {
			return set.Emulator.Sound, false, err
		}
	}
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l != nil && l.sig != x16Sig && c.deps.SetSound != nil {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		c.mon.Lock()
		defer c.mon.Unlock()
		if err := c.deps.SetSound(ctx, l.sess, on); err != nil {
			return on, false, err
		}
		c.mu.Lock()
		held := l.dbg != nil || l.watch != nil
		c.mu.Unlock()
		if !held { // a stopped debugger or a run watch keeps its stop
			c.resume(ctx, l.sess)
		}
		applied = true
	}
	return on, applied, nil
}
