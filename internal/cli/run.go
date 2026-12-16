package cli

import (
	"time"

	"pagezero/internal/ide"
)

// pollEvery is how often a run looks at the controller when it has no wake-up.
const pollEvery = 100 * time.Millisecond

// run is the command pagezero run: the IDE's Build and Run without the
// window. It builds, starts the emulator the way the IDE does (the same
// controller, with the program watched for run time errors by the same code)
// and waits until the emulator ends, because the emulator is a child of this
// process and ends with it. Ctrl+C stops the emulator and the command.
func (c *cmd) run(args []string) int {
	o, code, ok := c.parse("run", args)
	if !ok {
		return code
	}
	l, probs := c.open(o)
	if l == nil {
		return c.projectFailed("run", o, probs)
	}
	wake := make(chan struct{}, 1)
	kick := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	var ctl *ide.Controller
	if c.env.NewController != nil {
		ctl = c.env.NewController(kick)
	} else {
		ctl = ide.NewController(ide.DefaultDeps(), kick)
	}
	defer ctl.Shutdown()
	job := ide.Job{Project: l.p, Target: l.target, Run: true, Trusted: l.trusted}
	if err := ctl.Start(job); err != nil {
		c.err("pagezero: cannot start: %s\n", oneLine(err.Error(), 300))
		return ExitFailed
	}
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	shown, running := false, false
	for {
		st := ctl.Status()
		if st.Result != nil && !shown {
			shown = true
			ps := problemsOf(st.Result.Diagnostics)
			c.printProblems(ps)
			if st.Result.OK {
				c.out("%s: built %s, %s.\n", l.target, rel(l.p, st.Result.Output), plural(st.Result.Size, "byte"))
			}
		}
		if !st.Busy {
			switch st.Kind {
			case ide.KindRunning:
				if !running {
					running = true
					c.out("%s is running in %s. Close the emulator or press Ctrl+C to end.\n", l.target, emulatorName(st))
				}
				if !st.Running {
					return ExitOK
				}
			case ide.KindExited, ide.KindStopped:
				return ExitOK
			default:
				return c.runFailed(st, l)
			}
		}
		select {
		case <-wake:
		case <-tick.C:
		case <-c.env.Ctx.Done():
			c.out("Stopped.\n")
			return ExitSignal
		}
	}
}

// emulatorName is the emulator a run uses, for messages.
func emulatorName(st ide.Status) string {
	switch {
	case st.MEGA65:
		return "xmega65"
	case st.X16:
		return "x16emu"
	}
	return "VICE"
}

// runFailed says why a run did not start, or ended badly, and returns the
// exit code. The wording names the next step.
func (c *cmd) runFailed(st ide.Status, l *loaded) int {
	switch st.Kind {
	case ide.KindBuildFailed:
		e, w := count(problemsOf(st.Diagnostics))
		c.out("%s: build failed, %s, %s.\n", l.target, plural(e, "error"), plural(w, "warning"))
	case ide.KindCancelled:
		c.out("Stopped.\n")
		return ExitSignal
	case ide.KindError:
		c.out("%s\n", buildErrText(st.Err, l))
		return buildErrCode(st.Err)
	case ide.KindNoVice:
		c.out("%s is not set. Open PageZero, choose Tools, and locate it, then run this again.\n", emulatorName(st))
	case ide.KindNoDialect:
		c.out("This program needs the BASIC extension %s, whose image is not set. Open PageZero, choose Tools, and set it, then run this again.\n",
			quote(st.DialectName))
	case ide.KindNotC64, ide.KindC64Only:
		c.out("%s cannot run this program in %s: it needs another machine than the project's. Check the machine and the language of the target.\n",
			l.target, emulatorName(st))
	case ide.KindBadSIDChips:
		c.out("The SID chips of the project cannot be used by the emulator. Check them in PageZero (View > SID).\n")
	case ide.KindCrashed:
		for _, p := range problemsOf(st.Diagnostics) {
			if p.Tool == "vice" {
				c.out("%s\n", p)
			}
		}
		c.out("The emulator ended with an error.\n")
	default:
		c.out("The program did not start.\n")
	}
	return ExitFailed
}
