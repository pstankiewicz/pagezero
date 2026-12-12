package ide

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/build"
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

// Restart resets the emulator and starts the last built program again,
// without a build. Under the debugger the same debug session goes on: its
// breakpoints and watches stay and the program starts again (a stopped
// program is let go first). It returns ErrNoSession when nothing runs, and
// ErrBusy while a job does.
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
		res, inject := l.res, l.inject
		c.mu.Unlock()
		return c.restartDebug(d, res, inject)
	}
	job := l.job
	job.Restart = true
	c.mu.Unlock()
	return c.Start(job)
}

// restartDebug starts the program again inside the running debug session.
func (c *Controller) restartDebug(d *Debug, res *build.Result, inject bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var err error
	if res.Language == project.LangCart {
		err = d.sess.Reset(ctx, true)
	} else {
		so := startOptions(res, d.mach)
		so.Inject = inject
		err = d.sess.Autostart(ctx, res.Output, so)
	}
	if err != nil {
		return fmt.Errorf("restarting the program: %w", err)
	}
	c.publish(func(st *Status) { st.Debug = d.Status() }, false)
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
