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
		c.err("%s\n", c.TF("cli_run_cannot_start", map[string]any{"Err": oneLine(err.Error(), 300)}))
		return ExitFailed
	}
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	shown, running := false, false
	for {
		st := ctl.Status()
		if st.Result != nil && !shown {
			shown = true
			ps := c.problems(st.Result.Diagnostics)
			c.printProblems(ps)
			if st.Result.OK {
				c.out("%s\n", c.TF("cli_run_built", map[string]any{"Target": l.target, "Output": rel(l.p, st.Result.Output), "Size": c.count("byte", st.Result.Size)}))
			}
		}
		if !st.Busy {
			switch st.Kind {
			case ide.KindRunning:
				if !running {
					running = true
					c.out("%s\n", c.TF("cli_run_running", map[string]any{"Target": l.target, "Emu": emulatorName(st)}))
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
			c.out("%s\n", c.T("cli_stopped"))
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
		e, w := count(c.problems(st.Diagnostics))
		c.err("%s\n", c.TF("cli_build_failed", map[string]any{"Target": l.target, "Errors": c.count("error", e), "Warnings": c.count("warning", w)}))
	case ide.KindCancelled:
		c.out("%s\n", c.T("cli_stopped"))
		return ExitSignal
	case ide.KindError:
		c.err("%s\n", c.buildErrText(st.Err, l))
		return buildErrCode(st.Err)
	case ide.KindNoVice:
		c.err("%s\n", c.TF("cli_run_no_emu", map[string]any{"Emu": emulatorName(st)}))
	case ide.KindNoDialect:
		c.err("%s\n", c.TF("cli_run_no_dialect", map[string]any{"Name": quote(st.DialectName)}))
	case ide.KindNotC64, ide.KindC64Only:
		c.err("%s\n", c.TF("cli_run_wrong_machine", map[string]any{"Target": l.target, "Emu": emulatorName(st)}))
	case ide.KindBadSIDChips:
		c.err("%s\n", c.T("cli_run_bad_sid"))
	case ide.KindCrashed:
		for _, p := range c.problems(st.Diagnostics) {
			if p.Tool == "vice" {
				c.err("%s\n", p)
			}
		}
		c.err("%s\n", c.T("cli_run_emu_error"))
	default:
		c.err("%s\n", c.T("cli_run_not_started"))
	}
	return ExitFailed
}
