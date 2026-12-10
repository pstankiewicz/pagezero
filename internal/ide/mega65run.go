package ide

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
	"pagezero/internal/settings"
	"pagezero/internal/xmega65"
)

// mega65Sig is the launch signature of an xmega65 session: no VICE run has
// it, so a VICE run never reuses xmega65.
// mega65ModeLoad is the load address of a MEGA65-mode program (BASIC 65).
const mega65ModeLoad = 0x2001

const mega65Sig = "xmega65"

// launchMEGA65 starts xmega65; tests replace it through Deps.LaunchMEGA65.
func launchMEGA65(cfg xmega65.Config) (Session, error) {
	p, err := xmega65.Launch(cfg)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// runMEGA65 runs a built program in xmega65. Xemu's only remote interface
// (uartmon) listens on every network interface on Windows and takes one
// breakpoint, so PageZero runs programs there and does not debug them.
func (c *Controller) runMEGA65(ctx context.Context, job Job, set settings.Settings, res *build.Result, mach machine.Profile, exe string) func(*Status) {
	if d, ok := basic.DialectByID(res.Dialect); ok && d.IsMachine() && d.Machine().ID != mach.ID {
		dm := d.Machine()
		return func(st *Status) {
			st.Kind = KindNotC64
			st.DialectName = d.Name
			st.DialectMachine = dm.ShortName
			st.MachineName = mach.ShortName
		}
	}
	refuse := func(feature string) func(*Status) {
		return func(st *Status) {
			st.Kind = KindC64Only
			st.C64Only = feature
			st.MEGA65 = true
			st.MachineName = mach.ShortName
		}
	}
	if job.Debug {
		return refuse(C64OnlyDebugger)
	}
	if !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		return refuse(C64OnlyNotPRG)
	}
	rom, err := set.ImageFile(settings.ImageMEGA65ROM)
	if err != nil {
		path, _ := c.deps.SettingsPath()
		why := ""
		var de *settings.DialectImageError
		if errors.As(err, &de) && de.Err == settings.ErrDialectImageBad {
			why = de.Why
		}
		return func(st *Status) {
			st.Kind = KindNoDialect
			st.MEGA65 = true
			st.SettingsKey = "images." + settings.ImageMEGA65ROM
			st.SettingsPath = path
			st.DialectName, st.DialectWhy = "MEGA65 ROM", why
		}
	}
	// The free Open-ROMs run C64 mode only: a program loaded at $2001
	// (BASIC 65, or machine code behind a BASIC 65 line) needs the real
	// MEGA65 ROM, so refuse instead of starting a run that cannot work.
	isOpen := c.deps.IsOpenROMs
	if isOpen == nil {
		isOpen = xmega65.IsOpenROMs
	}
	if res.LoadAddress == mega65ModeLoad && isOpen(rom) {
		return refuse(C64OnlyOpenROMs)
	}
	c.endSession()
	cfg := xmega65.Config{Exe: exe, PRG: res.Output, ROM: rom, Mute: !set.Emulator.Sound}
	if filepath.IsAbs(job.Project.Root) {
		cfg.WorkDir = job.Project.Root
	}
	c.publish(func(st *Status) {
		st.Kind = KindLaunching
		st.X16, st.MEGA65 = false, true
		st.Runtime = nil
		st.RuntimeSeq++
	}, false)
	launch := c.deps.LaunchMEGA65
	if launch == nil {
		launch = launchMEGA65
	}
	sess, err := launch(cfg)
	if err != nil {
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		return c.crashed(err, err.Error())
	}
	job.Restart = false
	l := &live{sess: sess, sig: mega65Sig}
	c.mu.Lock()
	l.job, l.res, l.img, l.why = job, res, nil, ReloadNoImage
	if ctx.Err() != nil || c.shut {
		c.mu.Unlock()
		l.byUs.Store(true)
		_ = sess.Stop()
		return func(st *Status) { st.Kind = KindCancelled }
	}
	c.sess = l
	c.mu.Unlock()
	go c.watch(l)
	return func(st *Status) {
		st.Kind = KindRunning
		st.X16, st.X16Debug, st.MEGA65 = false, false, true
	}
}
