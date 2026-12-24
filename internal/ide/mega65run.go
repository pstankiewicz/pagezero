package ide

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/fsutil"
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

// runMEGA65 runs a built program in xmega65, under the debugger with
// job.Debug: the debugger talks to Xemu's serial monitor (uartmon) through
// a Unix socket, or on Windows a TCP port the user agreed to expose.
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
	goos := c.deps.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	if job.Debug && xmega65.NetworkExposed(goos) && !job.MEGA65Network {
		return refuse(C64OnlyMEGA65Net)
	}
	if !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		return refuse(C64OnlyNotPRG)
	}
	// No ROM set: Xemu's built-in init ROM, the free Open-ROMs
	// (-useinitrom). A ROM that is set but unusable is named instead.
	rom, err := set.ImageFile(settings.ImageMEGA65ROM)
	var de *settings.DialectImageError
	builtin := err != nil && errors.As(err, &de) && de.Err == settings.ErrDialectImageNotSet
	if err != nil && !builtin {
		path, _ := c.deps.SettingsPath()
		why := ""
		if de != nil && de.Err == settings.ErrDialectImageBad {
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
	// The free Open-ROMs (built in, or the same image located by the user)
	// run C64 mode only: a program loaded at $2001 (BASIC 65, or machine
	// code behind a BASIC 65 line) needs the real MEGA65 ROM, so refuse
	// instead of starting a run that cannot work.
	isOpen := c.deps.IsOpenROMs
	if isOpen == nil {
		isOpen = xmega65.IsOpenROMs
	}
	if res.LoadAddress == mega65ModeLoad && (builtin || isOpen(rom)) {
		return refuse(C64OnlyOpenROMs)
	}
	cfg := xmega65.Config{Exe: exe, PRG: res.Output, ROM: rom, Mute: !set.Emulator.Sound}
	if builtin {
		// The built-in ROM runs in a Xemu profile of PageZero's own, with
		// a virtual SD card and no onboarding: nothing to set up, and the
		// user's Xemu settings and SD card are never touched. A ROM the
		// user located keeps the user's profile.
		prof := c.deps.MEGA65Profile
		if prof == nil {
			prof = xmega65.DefaultProfile
		}
		dir, err := prof()
		if err != nil {
			return func(st *Status) {
				st.Kind = KindError
				st.Err = &RunError{Err: fmt.Errorf("the Xemu profile for the Open-ROMs: %w", err)}
			}
		}
		cfg.Profile = dir
	}
	c.endSession()
	if filepath.IsAbs(job.Project.Root) {
		cfg.WorkDir = job.Project.Root
	}
	var tr xmega65.Transport
	if job.Debug {
		var err error
		if tr, err = xmega65.NewTransport(goos, ""); err != nil {
			return func(st *Status) { st.Kind = KindError; st.Err = &RunError{Err: err} }
		}
		cfg.Monitor = tr.Arg()
	}
	c.publish(func(st *Status) {
		st.Kind = KindLaunching
		st.X16, st.MEGA65 = false, true
		st.Builtin = false
		st.Runtime = nil
		st.RuntimeSeq++
	}, false)
	launch := c.deps.LaunchMEGA65
	if launch == nil {
		launch = launchMEGA65
	}
	sess, err := launch(cfg)
	if err != nil {
		tr.Cleanup()
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		return c.crashed(err, err.Error())
	}
	go func() {
		<-sess.Exited()
		tr.Cleanup()
	}()
	job.Restart = false
	l := &live{sess: sess, sig: mega65Sig}
	c.mu.Lock()
	l.job, l.res, l.img, l.why = job, res, nil, ReloadNoImage
	l.stamp = stampOfResult(res)
	c.mu.Unlock()
	if job.Debug {
		dbg, err := c.startDebugWith(ctx, res, set, mach, func(ctx context.Context, opt debugger.Options) (DebugSession, error) {
			return c.attachMEGA65(ctx, sess, tr, res, mach, opt)
		})
		if err != nil {
			l.byUs.Store(true)
			_ = sess.Stop()
			if ctx.Err() != nil {
				return func(st *Status) { st.Kind = KindCancelled }
			}
			return c.crashed(err, err.Error())
		}
		l.dbg = dbg
	}
	c.mu.Lock()
	if ctx.Err() != nil || c.shut {
		c.mu.Unlock()
		if l.dbg != nil {
			l.dbg.Close()
		}
		l.byUs.Store(true)
		_ = sess.Stop()
		return func(st *Status) { st.Kind = KindCancelled }
	}
	c.sess = l
	c.mu.Unlock()
	go c.watch(l)
	if l.dbg == nil {
		return func(st *Status) {
			st.Kind = KindRunning
			st.X16, st.X16Debug, st.MEGA65, st.MEGA65Onboarding = false, false, true, false
			st.Debug = DebugStatus{}
		}
	}
	c.publish(func(st *Status) {
		st.Kind = KindRunning
		st.X16, st.X16Debug, st.MEGA65, st.MEGA65Onboarding = false, false, true, false
		st.Debug = l.dbg.Status()
	}, false)
	// Xemu loads and starts the program itself (-prg); the points are in,
	// so the held CPU goes on now.
	actx, acancel := context.WithTimeout(ctx, callTimeout)
	err = l.dbg.sess.Autostart(actx, res.Output, startOptions(res, mach))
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
	go c.watchOnboarding(l)
	go c.stopOnLost(l)
	return nil
}

// ErrMEGA65MonitorLost: the debugger's connection to Xemu's monitor ended
// while Xemu still ran.
var ErrMEGA65MonitorLost = errors.New("the connection to Xemu's monitor was lost; Xemu was closed because the program's memory may still hold the debugger's breakpoint patch")

// lostNotifier is what stopOnLost asks of a MEGA65 session.
type lostNotifier interface {
	Lost() <-chan struct{}
}

// stopOnLost closes Xemu when the debugger loses its monitor without the
// IDE ending the session: a breakpoint's BRA cannot be taken out any more,
// and the program must not run on with it.
func (c *Controller) stopOnLost(l *live) {
	defer recoverQuietly()
	ln, ok := l.dbg.sess.(lostNotifier)
	if !ok {
		return
	}
	select {
	case <-l.sess.Exited():
		return
	case <-ln.Lost():
	}
	if l.byUs.Swap(true) {
		return
	}
	_ = l.sess.Stop()
	c.publish(func(st *Status) {
		st.Kind = KindError
		st.Err = ErrMEGA65MonitorLost
		st.Debug = DebugStatus{}
		st.MEGA65Onboarding = false
	}, false)
}

// maxMEGA65PRG caps the program file read for the debugger's check that
// the program is in memory.
const maxMEGA65PRG = 0x10000 + 2

// attachMEGA65 connects the debugger to xmega65's monitor.
func (c *Controller) attachMEGA65(ctx context.Context, sess Session, tr xmega65.Transport, res *build.Result, mach machine.Profile, opt debugger.Options) (DebugSession, error) {
	xo := xmega65.Options{Lines: opt.Lines, Hold: true}
	if f, err := fsutil.OpenRegular(res.Output); err == nil {
		prg, _ := io.ReadAll(io.LimitReader(f, maxMEGA65PRG+1))
		f.Close()
		if len(prg) > 2 && len(prg) <= maxMEGA65PRG {
			xo.PRG = prg
		}
	}
	so := startOptions(res, mach)
	xo.StartAddr, xo.HasStart = so.StartAddr, so.HasStartAddr
	if c.deps.AttachMEGA65 != nil {
		return c.deps.AttachMEGA65(ctx, sess, tr, xo)
	}
	m, err := xmega65.DialMonitor(ctx, tr, sess.Exited())
	if err != nil {
		return nil, err
	}
	s, err := xmega65.Attach(ctx, m, xo)
	if err != nil {
		m.Close()
		return nil, err
	}
	return s, nil
}

// onboardingChecker is what watchOnboarding asks of a MEGA65 session.
type onboardingChecker interface {
	ProgramLoaded(ctx context.Context) (bool, error)
	Onboarding(ctx context.Context) (bool, error)
}

// onboardingFor bounds how long watchOnboarding looks.
const onboardingFor = 30 * time.Second

// watchOnboarding tells the user when a fresh Xemu waits in the MEGA65's
// onboarding utility: the program starts only after it, and the debugger
// cannot press its keys. It looks until the program is in memory.
func (c *Controller) watchOnboarding(l *live) {
	defer recoverQuietly()
	oc, ok := l.dbg.sess.(onboardingChecker)
	if !ok {
		return
	}
	poll := c.deps.OnboardingPoll
	if poll <= 0 {
		poll = time.Second
	}
	shown := false
	deadline := time.Now().Add(onboardingFor)
	for time.Now().Before(deadline) {
		select {
		case <-l.sess.Exited():
			return
		case <-time.After(poll):
		}
		if l.dbg.Status().State != debugger.Running {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		loaded, err := oc.ProgramLoaded(ctx)
		onb := false
		if err == nil && !loaded {
			onb, err = oc.Onboarding(ctx)
		}
		cancel()
		if err != nil {
			return
		}
		if onb != shown {
			shown = onb
			c.publish(func(st *Status) {
				if c.sess == l {
					st.MEGA65Onboarding = onb
				}
			}, false)
		}
		if loaded {
			if shown {
				c.publish(func(st *Status) { st.MEGA65Onboarding = false }, false)
			}
			return
		}
	}
}
