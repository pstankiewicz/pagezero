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

// trackWindow remembers the window of l every few seconds while the emulator
// runs, because the monitor is gone once the user closes the window.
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
			debugging := l.dbg != nil
			c.mu.Unlock()
			if !debugging {
				c.captureWindow(l)
			}
		}
	}
}

// Restart resets the emulator and starts the last built program again,
// without a build. It returns ErrNoSession when no plain run is going,
// and ErrBusy while a job is.
func (c *Controller) Restart() error {
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	l := c.sess
	if l == nil || l.dbg != nil || l.res == nil || l.job.Project == nil {
		c.mu.Unlock()
		return ErrNoSession
	}
	job := l.job
	job.Restart = true
	c.mu.Unlock()
	return c.Start(job)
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
	if l != nil && c.deps.SetSound != nil {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		if err := c.deps.SetSound(ctx, l.sess, on); err != nil {
			return on, false, err
		}
		applied = true
	}
	return on, applied, nil
}
