package mcp

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/disk"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// maxOtherTargets caps the other_targets list of run.
const maxOtherTargets = 20

// runState is the emulator session of the server: one controller, made when
// a tool first needs it, and ended with the server.
type runState struct {
	ctl  *ide.Controller
	wake chan struct{}
	// readyAt are the hooks of the stop at READY once armed (zero: not).
	readyAt readyHooks
	// readyAdded says that the breakpoint at the end hook is the server's
	// own (the agent's breakpoints are never removed).
	readyAdded bool
	// readyByRun says that run (stop_at_ready) armed the stop at READY, not
	// a wait_stop: only that one outlives a wait.
	readyByRun bool
	// gate says that wait_for_screen must not match before the BASIC
	// program of this run has started (see startGate); gateOpen is set
	// once it has.
	gate, gateOpen bool
	// vprof is a VICE profile the profile tool started (profile.go).
	vprof *viceProfile
	// stackMark is the stack fill of basic_heap's mark (stackcheck.go).
	stackMark *stackMark
	// ranTarget is the target the last run started (empty: none yet),
	// guarded by cmu (setRanTarget, ranTargetNow).
	ranTarget string
	// chain is the last comparison of the BASIC text in memory with the
	// targets' outputs (basicchain.go), guarded by cmu.
	chain *chainMatch
	// cartRun says that the last run started a cartridge target, whose
	// ROMH/ROML banking the stop reports cannot see.
	cartRun bool
	// endedBy says who ended the emulator when this server did (gone.go);
	// lastPC is the pc of the last stop a tool reported; goneTold says that
	// a call has reported the end already.
	endedBy   string
	lastPC    uint16
	hasLastPC bool
	goneTold  bool
	// warpOn says that run turned the speed limit off.
	warpOn bool
	// gateHead is the first bytes of the program file after its load
	// address ($0801 on), and gateEnd the address after its last byte: a
	// program that is in RAM or has its code running tells the start gate
	// that the run began, even when it uses $2D/$2E for its own purposes.
	gateHead []byte
	gateEnd  int
	// gateLoaded says that the program's first bytes were seen at $0801,
	// with VARTAB gateVar then; gateKey is the last keyboard buffer count
	// the gate saw. They tell a sure "not started" from a missed start.
	gateLoaded bool
	gateVar    int
	gateKey    byte
}

// shutdownRun ends the emulator and the debugger. It runs when the server
// ends, whatever the reason, so VICE never outlives the process.
func (s *Server) shutdownRun() {
	s.viceProfDrop()
	s.cmu.Lock()
	ctl := s.ctl
	s.cmu.Unlock()
	if ctl != nil {
		ctl.Shutdown()
	}
}

// wait polls cond until it holds, the timeout passes or ctx ends. It wakes
// when the controller says its status changed.
func (s *Server) wait(ctx context.Context, timeout time.Duration, cond func() bool) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if cond() {
			return true
		}
		select {
		case <-s.wake:
		case <-tick.C:
		case <-deadline.C:
			return cond()
		case <-s.drain:
			return cond() // the input ended: answer with what there is
		case <-ctx.Done():
			return false
		}
	}
}

// interrupt tells the tools that wait (wait_stop, run) that a control tool
// came: they return early.
func (s *Server) interrupt() {
	s.intr.Add(1)
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

const noSession = "There is no debug session. Call run first (it starts the program under the debugger unless debug is false)."

// session returns the debug session, or the refusal.
func (s *Server) session() (*ide.Debug, *toolResult) {
	if r := s.trust(); r != nil {
		return nil, r
	}
	d := s.controller().Debug()
	if d == nil || !d.Status().Active {
		return nil, errResult(s.withGone(noSession))
	}
	return d, nil
}

// stoppedRefusal is the refusal of a tool that waits for the running program
// when the emulator is stopped (it would wait for nothing), or nil.
func (s *Server) stoppedRefusal() *toolResult {
	d := s.controller().Debug()
	if d == nil {
		return nil
	}
	st := d.Status()
	if !st.Active || !st.Stopped() {
		return nil
	}
	where := ""
	if st.Stop != nil {
		where = fmt.Sprintf(", pc $%04X", st.Stop.PC)
	}
	return errResult(fmt.Sprintf("The emulator is stopped (state stopped%s), so nothing changes on the screen and no key is read. Call resume to let the program run.", where))
}

// regsJSON is the registers as the tools show them.
func regsJSON(r debugger.Registers) map[string]any {
	return map[string]any{
		"a": r.A, "x": r.X, "y": r.Y, "sp": r.SP, "pc": r.PC, "p": r.P, "flags": r.FlagString(),
		"pc_hex": fmt.Sprintf("$%04X", r.PC),
	}
}

// stateJSON describes the debug session: running or stopped, and where.
func (s *Server) stateJSON(ctx context.Context, d *ide.Debug) map[string]any {
	return s.stateJSONOpt(ctx, d, true)
}

// stateJSONOpt is stateJSON; build says whether the BASIC chain match may
// build targets (a control tool runs beside the tool in the slot and must
// not start a build of its own).
func (s *Server) stateJSONOpt(ctx context.Context, d *ide.Debug, build bool) map[string]any {
	st := d.Status()
	m := map[string]any{"state": strings.ToLower(st.State.String())}
	if st.Err != "" {
		m["error"] = cli.OneLine(st.Err, 300)
	}
	if st.Stopped() && st.Stop != nil {
		sp := st.Stop
		m["reason"] = sp.Reason.String()
		m["pc"] = fmt.Sprintf("$%04X", sp.PC)
		s.noteStop(sp.PC)
		if sp.HasLine {
			m["file"], m["line"] = sp.File, sp.Line
		}
		m["registers"] = regsJSON(sp.Registers)
		heapROMStop(ctx, d, m, sp.PC, s.cartRun)
		if !sp.HasLine {
			s.basicChain(ctx, d, m, build)
		}
	}
	return m
}

func stopSeq(d *ide.Debug) uint64 {
	if sp := d.Status().Stop; sp != nil {
		return sp.Seq
	}
	return 0
}

var toolRun = &tool{
	name: "run", title: "Build and run in VICE",
	description: "Build the target and start it in the emulator, as Build and Run does. By default the program runs under the " +
		"debugger, so breakpoints, pause, registers, memory and step work; with debug false it only runs. Only one program runs at a " +
		"time (call stop first). The emulator ends when this server ends. VICE and its ROMs come from PageZero's settings.",
	schema: obj(withProps(map[string]any{
		"target": strProp("Target name. Default: the first target (the project has no default-target setting); the answer lists the other targets.", 100),
		"debug":  boolProp("Run under the debugger. Default true."),
		"stop_at_ready": boolProp("BASIC V2 programs on the C64 only (needs debug): stop when the program ends " +
			"(END, STOP, the last line, RUN/STOP or a run time error) and BASIC is back at READY. Then wait_stop returns with " +
			"reason \"BASIC ready\"."),
		"ti": map[string]any{
			"description": "Set the jiffy clock TI (0 to 5183999, 60 a second) before the program starts, so that rnd(-ti) seeds differ " +
				"between runs; \"random\" picks a value (the answer says which). Default: left as VICE has it after the reset, " +
				"so runs are repeatable. Under the debugger on the C64 it is set when BASIC's RUN begins; otherwise right after the start.",
			"oneOf": []map[string]any{{"type": "integer", "minimum": 0, "maximum": maxTI}, {"type": "string", "enum": []string{"random"}}},
		},
		"sound": boolProp("Keep VICE's normal sound device. Default true, as in the IDE: the SID runs, so SID based random numbers " +
			"(oscillator 3 at $D41B) and SID reads work. false: VICE starts with -sounddev dummy, so it opens no audio device " +
			"(a busy or missing device cannot make VICE print \"Cannot initialize SID engine\"), but the dummy device does not clock " +
			"the SID: SID random numbers and SID reads then return constants. A reused emulator started with the other choice is replaced."),
		"host_keys": boolProp("Let the host keyboard reach the C64 in the VICE window. Default false: the emulator starts with an empty keymap " +
			"and no keyboard joystick, so keys meant for another program (Escape is RUN/STOP) cannot reach the program while its window has " +
			"the focus; the type tool and the program's own start still work. true: normal keyboard, for a person who " +
			"plays or types in the window. Part of the options a reused emulator must have been started with."),
		"video":       strProp("Video standard of the emulated machine: \"pal\" or \"ntsc\". Default: the IDE setting (Machine > Video). Part of the options a reused VICE must have been started with, so a running VICE with the other standard is replaced. The answer's video says the standard used. The built-in emulator is not used by this tool (VICE only).", 4),
		"vicii_model": viciiModelProp,
		"profile":     profileProp,
		"defines":     definesProp,
		"preload":     preloadProp,
		"boot": enumProp("How a disk image target starts. \"autostart\" (default): VICE loads and runs its first program. \"attach\": the image is "+
			"attached to drive 8 and the C64 boots to the BASIC prompt (READY.) with nothing started, as `x64sc -8 image` does; "+
			"the run returns once READY. shows. For testing a start from a fresh disk, such as LOAD\"NAME\",8. The target's output must be a "+
			"disk image (.d64, .d71 or .d81); VICE on the C64 only, no debugger (debug is false). The answer says autostart \"none\".", "autostart", "attach"),
		"type_after_boot": strProp("With boot \"attach\": keys typed at the BASIC prompt once it shows, as the type tool reads its text "+
			"(a newline or carriage return is RETURN, {stop}, {clr}, {$xx} and the other {names}; at most 1024 bytes and 512 keys), "+
			"for example LOAD\"NAME\",8, RETURN, RUN, RETURN. The run does not wait for the program: use wait_for_screen or screen.", maxTypeText),
		"disk8": strProp(disk8Doc, project.MaxDisk8Len),
		"drive8": enumProp("\"none\" starts the machine without drive 8 (VICE -drive8type 0), so a program or cartridge finds no disk. "+
			"Replaces the target's disk8 and drive8 keys, as disk8 does; cannot go with disk8. VICE only.", "none"),
		"warp": boolProp("Run the emulator without the 100% speed limit (VICE warp, set through the monitor once the program is " +
			"loaded). It stays on for later runs of the same emulator until a run with warp false or stop. The program no longer runs in real time."),
	}, warnProps())),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		a := struct {
			Target      string           `json:"target"`
			Debug       *bool            `json:"debug"`
			StopAtReady bool             `json:"stop_at_ready"`
			Warp        bool             `json:"warp"`
			Sound       *bool            `json:"sound"`
			HostKeys    bool             `json:"host_keys"`
			Video       string           `json:"video"`
			VICIIModel  string           `json:"vicii_model"`
			Profile     string           `json:"profile"`
			Defines     map[string]int64 `json:"defines"`
			TI          json.RawMessage  `json:"ti"`
			Preload     []preloadItem    `json:"preload"`
			Boot        string           `json:"boot"`
			TypeBoot    string           `json:"type_after_boot"`
			Disk8       string           `json:"disk8"`
			Drive8      string           `json:"drive8"`
			warnOpts
		}{}
		if r := decode(args, &a); r != nil {
			return r
		}
		if r := a.check(); r != nil {
			return r
		}
		drive8, err := ide.ParseDrive8(a.Drive8)
		if err != nil {
			return errResult(err.Error())
		}
		if a.Disk8 != "" && drive8 != "" {
			return errResult(`disk8 and drive8 "none" exclude each other.`)
		}
		attach := a.Boot == "attach"
		if a.Boot != "" && a.Boot != "autostart" && !attach {
			return errResult("boot is \"autostart\" or \"attach\".")
		}
		debug := (a.Debug == nil || *a.Debug) && !attach
		if attach && a.Debug != nil && *a.Debug {
			return errResult("boot \"attach\" starts no program, so there is nothing to debug: leave debug out or false.")
		}
		bootKeys := ""
		if a.TypeBoot != "" {
			if !attach {
				return errResult("type_after_boot needs boot \"attach\".")
			}
			if len(a.TypeBoot) > maxTypeText {
				return errResult(fmt.Sprintf("type_after_boot is at most %d characters.", maxTypeText))
			}
			keys, err := petsciiKeys(a.TypeBoot)
			if err != nil {
				return errResult("type_after_boot: " + cli.OneLine(err.Error(), 200))
			}
			bootKeys = string(keys)
		}
		ti, useTI, tiMsg := parseTI(a.TI)
		if tiMsg != "" {
			return errResult(tiMsg)
		}
		if a.StopAtReady && !debug {
			return errResult("stop_at_ready needs the debugger: leave debug true.")
		}
		video := strings.ToLower(a.Video)
		if video != "" && video != "pal" && video != "ntsc" {
			return errResult("video is \"pal\" or \"ntsc\".")
		}
		model, video, msg := parseVICIIModel(a.VICIIModel, video)
		if msg != "" {
			return errResult(msg)
		}
		ws, r := s.openWith(ctx, a.Target)
		if r != nil {
			return r
		}
		if attach {
			if t, ok := ws.Project().Target(ws.Target()); ok {
				if _, isDisk := disk.FormatForPath(t.Output); !isDisk {
					return errResult("boot \"attach\" needs a target whose output is a disk image (.d64, .d71 or .d81); " +
						ws.Target() + " builds " + cli.OneLine(t.Output, 100) + ".")
				}
			}
		}
		if r := setProfile(ws, a.Profile); r != nil {
			return r
		}
		if video == "" {
			video = "pal"
			if ws.Settings().Emulator.NTSC() {
				video = "ntsc"
			}
		}
		ctl := s.controller()
		if st := ctl.Status(); st.Busy || st.Running {
			return errResult("A program is already running or being built. Call stop first.")
		}
		s.forgetEnd()
		s.disarmReady() // the stop at READY is per run
		if a.StopAtReady {
			if r := s.armReady(ws); r != nil {
				return r
			}
			s.cmu.Lock()
			s.readyByRun = true
			s.cmu.Unlock()
		}
		tiHook := func() {}
		hookArmed := false
		if useTI && debug {
			if m, ok := ws.Project().MachineProfile(); ok && m.ID == "c64" {
				c, r := armRunHook(ctl, ws)
				if r != nil {
					return r
				}
				tiHook = c
				hookArmed = true
			}
		}
		defer func() { tiHook() }()
		job := ide.Job{Project: ws.Project(), Target: ws.Target(), Run: true, Debug: debug, Trusted: ws.Trusted(), Video: video, VICIIModel: model, Profile: a.Profile, Defines: a.Defines, Attach: attach, TypeAfterBoot: bootKeys, Disk8: a.Disk8, Drive8: drive8}
		if len(a.Preload) > 0 {
			specs, err := preloadSpecs(a.Preload)
			if err != nil {
				return errResult(err.Error())
			}
			job.Preload = specs
		}
		job.NoHostKeys = !a.HostKeys
		if a.Sound != nil && !*a.Sound {
			job.SoundDevice = "dummy" // sound false: no audio device; see the sound argument
		}
		if err := ctl.Start(job); err != nil {
			return errResult("Cannot start: " + cli.OneLine(err.Error(), 300))
		}
		seen := s.intr.Load()
		if !s.wait(ctx, 5*time.Minute, func() bool { return !ctl.Status().Busy || s.intr.Load() != seen }) {
			ctl.Stop()
			return errResult("Cancelled or timed out while building and starting.")
		}
		if s.intr.Load() != seen && ctl.Status().Busy {
			ctl.Stop()
			return errResult("Stopped by a stop or pause call while building and starting.")
		}
		st := ctl.Status()
		s.setRanTarget(ws.Target())
		s.cartRun = false
		if t, ok := ws.Project().Target(ws.Target()); ok {
			s.cartRun = t.Language == project.LangCart || strings.HasSuffix(strings.ToLower(t.Output), ".crt")
		}
		out := map[string]any{"target": ws.Target(), "debug": debug, "video": video}
		if model != "" {
			out["vicii_model"] = model
		}
		if a.Target == "" && len(ws.Project().Targets) > 1 {
			// The project has no default-target setting: say which target
			// the missing name chose, and the others.
			var others []string
			for _, t := range ws.Project().Targets {
				if t.Name != ws.Target() {
					others = append(others, t.Name)
				}
			}
			if len(others) > maxOtherTargets {
				out["other_targets_count"] = len(others)
				others = others[:maxOtherTargets]
			}
			out["other_targets"] = others
			out["target_note"] = "No target was given, so the first target was started. Pass target to run another."
		}
		if st.Result != nil {
			applyWarnings(out, cli.AllProblemsOf(st.Result.Diagnostics), a.warnOpts)
			if st.Result.BasicMemory != nil {
				out["basic_memory"] = st.Result.BasicMemory
			}
			if st.Result.Profile != "" {
				out["profile"] = st.Result.Profile
			}
			if len(st.Result.Defines) > 0 {
				out["defines"] = st.Result.Defines
			}
			if st.Result.OK {
				if rel, ok := ws.Project().Rel(st.Result.Output); ok {
					out["output"] = rel
				}
				out["size"] = st.Result.Size
			}
		}
		if st.Kind != ide.KindRunning || !st.Running {
			msg := ws.DescribeRun(st)
			if msg == "" {
				msg = "The program did not start."
			}
			out["started"] = false
			out["message"] = msg
			b, _ := marshal(out)
			return &toolResult{text: string(b), isError: true}
		}
		out["started"] = true
		if u := unresolvedJSON(ctl); len(u) > 0 {
			out["unresolved_breakpoints"] = u
			out["breakpoint_warning"] = "These line breakpoints have no code in this build, so they never stop. Set them on a line with a statement."
		}
		if attach {
			s.setStartGate(ws, nil) // no program starts, so nothing to wait for
			out["boot"], out["autostart"] = "attach", "none"
			if bootKeys != "" {
				out["typed_keys"] = len(bootKeys)
			}
		} else {
			s.setStartGate(ws, st.Result)
		}
		s.cmu.Lock()
		was := s.warpOn
		s.cmu.Unlock()
		if a.Warp || was {
			if err := ctl.SetWarp(a.Warp); err != nil {
				out["warp"] = false
				out["warp_error"] = cli.OneLine(err.Error(), 200)
			} else {
				out["warp"] = a.Warp
				s.cmu.Lock()
				s.warpOn = a.Warp
				s.cmu.Unlock()
			}
		}
		var tiSeq uint64
		if useTI {
			out["ti"], out["ti_applied"], tiSeq = s.applyTI(ctx, ctl, ws, ti, debug)
			tiHook()
			tiHook = func() {}
		}
		if debug {
			s.settleRun(ctx, ctl.Debug(), hookArmed, tiSeq)
		}
		// The autostart can fail (keys typed on the boot screen, a hung
		// machine): say so instead of reporting a start.
		mach := ""
		if m, ok := ws.Project().MachineProfile(); ok {
			mach = m.ID
		}
		if ok, certain, err := s.waitAutostart(ctx, mach); err == nil && !ok && ctl.Status().Running && ctx.Err() == nil {
			if certain {
				out["started"] = false
				out["autostart"] = "not started"
				out["message"] = "VICE runs, but the program did not start within " + autostartWait.String() + " after the BASIC prompt" +
					" (BASIC never ran RUN, or the machine hung). Call stop and run again; do not type before the program has started."
				b, _ := marshal(out)
				return &toolResult{text: string(b), isError: true}
			}
			// The program is in RAM and RUN was taken, but the check did not
			// see it begin: only a warning.
			out["autostart"] = "unconfirmed"
			out["warning"] = "The start of the program was not confirmed within " + autostartWait.String() + " after the BASIC prompt " +
				"(the program may clear the zero page or overwrite its start). Look with screen or wait_for_screen."
		}
		if !attach && ctx.Err() == nil && ctl.Status().Running {
			s.cmu.Lock()
			gated := s.gate
			s.cmu.Unlock()
			// A disk starts through the emulator's own autostart, which this
			// run does not wait for: a BREAK during the load (RUN/STOP)
			// would pass unseen.
			if !gated {
				if line := s.waitBreak(ctx, mach); line != "" {
					out["started"] = false
					out["autostart"] = "break"
					out["message"] = "The start ended in BREAK (the screen shows \"" + cli.OneLine(line, 60) + "\"): the load or the program was stopped, " +
						"the program is not running. Call stop and run again. A key that reached the C64 can do this; " +
						"the emulator ignores the host keyboard unless run is given host_keys true."
					b, _ := marshal(out)
					return &toolResult{text: string(b), isError: true}
				}
			}
		}
		if debug {
			if d := ctl.Debug(); d != nil {
				out["session"] = s.stateJSON(ctx, d)
			}
		}
		return okResult(out)
	},
}

var toolStop = &tool{
	name: "stop", title: "Stop the program and the emulator", destructive: true, control: true,
	description: "End the running program and close the emulator and the debugger. Does nothing when nothing runs.",
	schema:      obj(map[string]any{}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct{}
		if r := decode(args, &a); r != nil {
			return r
		}
		if r := s.trust(); r != nil {
			return r
		}
		s.disarmReady()
		s.cmu.Lock()
		s.gate, s.gateOpen, s.gateHead, s.warpOn = false, false, nil, false
		s.cmu.Unlock()
		ctl := s.controller()
		if st := ctl.Status(); st.Running || st.Busy {
			s.noteEnd(endedByStop)
		}
		if !ctl.Stop() {
			return okResult(map[string]any{"stopped": false, "message": "Nothing was running."})
		}
		ended := s.wait(ctx, 10*time.Second, func() bool { st := ctl.Status(); return !st.Busy && !st.Running && !st.Debug.Active })
		return okResult(map[string]any{"stopped": ended})
	},
}

// controlWait bounds how long pause and resume wait for their command to
// reach VICE. They return as soon as it has; the bound only matters on a
// slow machine (several warp emulators), where a few seconds were too short.
const controlWait = 15 * time.Second

var toolPause = &tool{
	name: "pause", title: "Pause the program", destructive: false, control: true,
	description: "Stop the running program where it is and report the registers and the source line. Needs a debug session.",
	schema:      obj(map[string]any{}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct{}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		// A resume or step still on its way would let the program run on
		// after a pause that found it stopped: pause unless the status is
		// the session's own and says stopped.
		if !d.Current() || !d.Status().Stopped() {
			d.Pause()
			ended := func() bool {
				st := d.Status()
				return !st.Active || st.State == debugger.Exited
			}
			s.wait(ctx, controlWait, func() bool { return ended() || d.Current() && d.Status().Stopped() })
			if ended() {
				// The session ended while pausing: nothing to wait for.
				return errResult(s.withGone("The debug session ended while pausing. Call run to start the program again."))
			}
		}
		return okResult(s.stateJSONOpt(ctx, d, false))
	},
}

var toolResume = &tool{
	name: "resume", title: "Resume the program",
	description: "Let a stopped program run on until the next breakpoint. Use wait_stop to wait for the next stop.",
	schema:      obj(map[string]any{}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct{}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		if d.Status().Stopped() {
			prev := stopSeq(d)
			d.Continue()
			// On a loaded machine the command can take a while to reach
			// VICE; until it has, the status still says stopped.
			s.wait(ctx, controlWait, func() bool { return !d.RunPending() })
			s.wait(ctx, 3*time.Second, func() bool { st := d.Status(); return !st.Stopped() || stopSeq(d) != prev })
		}
		return okResult(s.stateJSON(ctx, d))
	},
}

var toolRegisters = &tool{
	name: "registers", title: "Read the registers", readOnly: true,
	description: "Read A, X, Y, SP, PC and the status flags of the stopped program. The program must be stopped (pause or a breakpoint).",
	schema:      obj(map[string]any{}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct{}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		regs, err := d.Registers()
		if err != nil {
			return readFailed("the registers", err)
		}
		return okResult(regsJSON(regs))
	},
}

var toolReadMemory = &tool{
	name: "read_memory", title: "Read memory", readOnly: false,
	description: "Read up to 4096 bytes of the CPU's view of memory from the stopped program (RAM, ROM and I/O as the CPU sees them now). " +
		"The program must be stopped. Returns a hex string and a dump. path writes the raw bytes to a .bin file in the project's " +
		"build folder (as screen does with png) and returns the path, the length and a 16 byte hex preview instead of the hex and " +
		"the dump, so a long read need not be copied through the chat (an existing file is replaced only with overwrite).",
	schema: obj(map[string]any{
		"address":   addrProp("First address."),
		"length":    intProp("Number of bytes, 1 to 4096.", 1, ide.MaxReadMemory),
		"path":      strProp("Write the raw bytes to this file: a .bin path inside the build folder (build/...). Needs a trusted folder.", maxPathArg),
		"overwrite": boolProp("Replace path when it exists. Default false."),
	}, "address", "length"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Address   addr   `json:"address"`
			Length    int    `json:"length"`
			Path      string `json:"path"`
			Overwrite bool   `json:"overwrite"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		v, r := a.Address.parse(d)
		if r != nil {
			return r
		}
		var outRel, root string
		if a.Path != "" {
			ws, r := s.open("")
			if r != nil {
				return r
			}
			root = ws.Project().Root
			var msg string
			outRel, _, msg = buildArgPath(root, a.Path, ".bin", "path", "build/mem.bin")
			if msg != "" {
				return errResult(msg)
			}
		}
		if a.Length < 1 || a.Length > ide.MaxReadMemory || int(v)+a.Length > 0x10000 {
			return errResult("length must be 1 to 4096 and the range must end at $FFFF or below.")
		}
		data, err := d.ReadMemory(v, a.Length)
		if err != nil {
			return readFailed("memory", err)
		}
		if a.Path != "" {
			rel, r := writeProjectText(root, outRel, data, a.Overwrite)
			if r != nil {
				return r
			}
			prev := data[:min(16, len(data))]
			return textResult(fmt.Sprintf("Wrote %d bytes from $%04X to %s; first bytes %x.", len(data), v, rel, prev),
				map[string]any{"address": int(v), "length": len(data), "path": rel, "preview": fmt.Sprintf("%x", prev)})
		}
		var dump strings.Builder
		for i := 0; i < len(data); i += 16 {
			fmt.Fprintf(&dump, "$%04X:", int(v)+i)
			for _, b := range data[i:min(i+16, len(data))] {
				fmt.Fprintf(&dump, " %02X", b)
			}
			dump.WriteByte('\n')
		}
		return textResult(dump.String(), map[string]any{"address": int(v), "length": len(data), "hex": fmt.Sprintf("%x", data), "dump": dump.String()})
	},
}

var toolWriteMemory = &tool{
	name: "write_memory", title: "Write memory", destructive: true,
	description: "Write up to 4096 bytes into the CPU's view of memory of the running or stopped program (RAM under a ROM, the chips in " +
		"the I/O area), the counterpart of read_memory. A running program is halted for the write and goes on; a stopped one stays " +
		"stopped. Returns the bytes read back. Needs a debug session (run first).",
	schema: obj(map[string]any{
		"address": addrProp("First address."),
		"bytes":   strProp("The bytes as hex: \"14 00 0a\" or \"14000a\". Spaces separate groups of whole bytes (two digits each). 1 to 4096 bytes.", 3*ide.MaxReadMemory),
	}, "address", "bytes"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Address addr   `json:"address"`
			Bytes   string `json:"bytes"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		v, r := a.Address.parse(d)
		if r != nil {
			return r
		}
		data, msg := parseHexBytes(a.Bytes)
		if msg != "" {
			return errResult(msg)
		}
		if int(v)+len(data) > 0x10000 {
			return errResult(fmt.Sprintf("%d bytes at $%04X end past $FFFF. Write fewer bytes or start lower.", len(data), v))
		}
		back, err := d.PokeMemory(v, data)
		if err != nil {
			return errResult("Cannot write memory: " + cli.OneLine(err.Error(), 200))
		}
		return textResult(fmt.Sprintf("Wrote %d bytes at $%04X; read back %x.", len(data), v, back),
			map[string]any{"address": int(v), "length": len(back), "hex": fmt.Sprintf("%x", back), "matches": bytes.Equal(back, data)})
	},
}

// parseHexBytes reads a hex string into 1 to ide.MaxReadMemory bytes. Spaces
// (and tabs) separate groups; every group is whole bytes (an even number of
// hex digits), so "1 2" is refused, not read as $12. msg is the refusal,
// empty when it is fine.
func parseHexBytes(s string) (data []byte, msg string) {
	if len(s) > 3*ide.MaxReadMemory {
		return nil, "bytes is too long: at most 4096 bytes."
	}
	var digits []byte
	start := 0 // start of the current group in digits
	endGroup := func() string {
		if n := len(digits) - start; n%2 != 0 {
			return fmt.Sprintf("bytes: the group %q has an odd number of hex digits; write every byte as two digits, like \"14 00 0a\".", string(digits[start:]))
		}
		start = len(digits)
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			if m := endGroup(); m != "" {
				return nil, m
			}
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
			digits = append(digits, c)
		default:
			return nil, fmt.Sprintf("bytes must be hex digits and spaces, like \"14 00 0a\"; found %q.", string(c))
		}
	}
	if m := endGroup(); m != "" {
		return nil, m
	}
	if len(digits) == 0 {
		return nil, "bytes needs at least one byte."
	}
	if len(digits)/2 > ide.MaxReadMemory {
		return nil, "bytes is too long: at most 4096 bytes."
	}
	data = make([]byte, len(digits)/2)
	if _, err := hex.Decode(data, digits); err != nil {
		return nil, "bytes is not valid hex."
	}
	return data, ""
}

// maxBreakpoints caps the breakpoints the tools can set: each insert costs
// O(n) and all are handed to VICE at the next run.
const maxBreakpoints = 1024

// bpArgs are the arguments of the breakpoint tools: an address, or a file
// and a line.
type bpArgs struct {
	Address *addr  `json:"address"`
	File    string `json:"file"`
	Line    int    `json:"line"`
}

var bpSchema = obj(map[string]any{
	"address": addrProp("Instruction address (use this or file and line)."),
	"file":    strProp("Source file (with line): the path from the project root, a path from the folder of the target's source, or a file name only one file has.", maxPathArg),
	"line":    intProp("1-based source line (with file).", 1, 1000000),
})

// setBreakpoint adds or removes a breakpoint and reports whether one exists
// now. Without a running session the breakpoint is kept for the next run.
func (s *Server) setBreakpoint(args json.RawMessage, want bool) *toolResult {
	var a bpArgs
	if r := decode(args, &a); r != nil {
		return r
	}
	ws, r := s.open("")
	if r != nil {
		return r
	}
	ctl := s.controller()
	ctl.Breakpoints.SetProject(ws.Project())
	var where, note string
	var exists bool
	var requested int
	var toggle func() bool
	switch {
	case a.Address != nil && a.File == "" && a.Line == 0:
		v, r := a.Address.parse(ctl.Debug())
		if r != nil {
			return r
		}
		_, exists = ctl.Breakpoints.GetAddr(v)
		toggle = func() bool { return ctl.ToggleBreakpointAddr(v) }
		where = fmt.Sprintf("$%04X", v)
	case a.Address == nil && a.File != "" && a.Line > 0:
		file := strings.ReplaceAll(a.File, `\`, "/")
		if err := project.CheckRelPath(file); err != nil {
			return errResult("The file must be a path inside the project: " + cli.OneLine(err.Error(), 200))
		}
		// A breakpoint kept "as given" (the file did not exist then) is
		// found by the same argument, whatever files exist now.
		inProject := true
		if _, asGiven := ctl.Breakpoints.Get(file, a.Line); asGiven {
			// file stays as given
		} else if rel, found, err := findProjectFile(ws.Project(), file); err != nil {
			return errResult(cli.OneLine(err.Error(), 600) + ".")
		} else if found {
			file = rel
		} else {
			inProject = false
			note = "No file " + cli.OneLine(file, 100) + " in the project (a path is from the project root, or from the source folder, or a file name only one file has); the breakpoint is kept as given."
		}
		_, exists = ctl.Breakpoints.Get(file, a.Line)
		if !exists && inProject {
			use, n := mapLineBP(ctl, ws.Project(), file, a.Line)
			switch {
			case want && use != a.Line:
				requested, a.Line = a.Line, use
				note = strings.TrimSpace(note + " " + n)
				_, exists = ctl.Breakpoints.Get(file, a.Line)
			case want && n != "":
				note = strings.TrimSpace(note + " " + n)
			case !want && use != a.Line:
				if _, there := ctl.Breakpoints.Get(file, use); there {
					requested, a.Line, exists = a.Line, use, true
					note = strings.TrimSpace(note + " " + n)
				}
			}
		}
		toggle = func() bool { return ctl.ToggleBreakpoint(file, a.Line) }
		where = fmt.Sprintf("%s:%d", file, a.Line)
	default:
		return errResult("Give an address, or a file and a line (not both).")
	}
	if want && !exists && ctl.Breakpoints.Len() >= maxBreakpoints {
		return errResult(fmt.Sprintf("Too many breakpoints (the limit is %d). Clear some with clear_breakpoint first.", maxBreakpoints))
	}
	if exists != want {
		toggle()
	}
	out := map[string]any{"location": where, "set": want, "breakpoints": ctl.Breakpoints.Len()}
	if requested != 0 {
		out["requested_line"], out["line"] = requested, a.Line
	}
	if note != "" {
		out["warning"] = note
	}
	return okResult(out)
}

var toolSetBreakpoint = &tool{
	name: "set_breakpoint", title: "Set a breakpoint",
	description: "Set a breakpoint on an address or on a source line (file and line). It works before run too: it is kept and applied when the program starts. Setting an existing one changes nothing. After a build, a .sbas line without code (a sub line, a comment) moves to the next line with code in the same SUB (line and requested_line say so); other lines are set as given, with a warning when the build shows no code there. Files the build did not contain, or that changed since, are not checked. It never refuses a line.",
	schema:      bpSchema,
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		return s.setBreakpoint(args, true)
	},
}

var toolClearBreakpoint = &tool{
	name: "clear_breakpoint", title: "Clear a breakpoint",
	description: "Remove the breakpoint on an address or on a source line. Clearing one that is not set changes nothing.",
	schema:      bpSchema,
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		return s.setBreakpoint(args, false)
	},
}

var toolStep = &tool{
	name: "step", title: "Step the program",
	description: "Run one step of the stopped program: into (one instruction or line, entering calls), over (a call as a whole) or out " +
		"(until the routine returns). Returns the new stop with registers and source line.",
	schema: obj(map[string]any{"mode": enumProp("Kind of step. Default over.", "into", "over", "out")}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Mode string `json:"mode"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		if !d.Status().Stopped() {
			return errResult("The program is running. Call pause first, or wait_stop.")
		}
		prev := stopSeq(d)
		switch a.Mode {
		case "into":
			d.StepInto()
		case "", "over":
			d.StepOver()
		case "out":
			d.StepOut()
		default:
			return errResult("mode is into, over or out.")
		}
		s.wait(ctx, 10*time.Second, func() bool { return d.Status().Stopped() && stopSeq(d) != prev })
		return okResult(s.stateJSON(ctx, d))
	},
}

var toolWaitStop = &tool{
	name: "wait_stop", title: "Wait for the program to stop", readOnly: true,
	description: "Wait until the running program stops (a breakpoint, a run time error) or the timeout passes (at most 30 s). " +
		"Returns the state; timed_out says the program still runs. A stop or pause call ends the wait early (interrupted). " +
		"With until_ready (or after run with stop_at_ready) a BASIC program that ends is let on to READY: the result has " +
		"reason \"BASIC ready\", ended (END, BREAK or error), basic_line and error. If BASIC is at READY already, it returns at " +
		"once (already_ready true). On timeout a stop at READY that this wait armed is removed (ready_stop_disarmed true); one armed by run stays.",
	schema: obj(map[string]any{
		"timeout_seconds": intProp("How long to wait, 1 to 30. Default 10.", 1, 30),
		"until_ready": boolProp("BASIC V2 programs on the C64 only: also stop when the program ends and BASIC is back " +
			"at READY (as run's stop_at_ready; arm it at run when the program may end quickly)."),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Timeout    int  `json:"timeout_seconds"`
			UntilReady bool `json:"until_ready"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Timeout < 0 || a.Timeout > 30 {
			return errResult("timeout_seconds is 1 to 30.")
		}
		if a.Timeout == 0 {
			a.Timeout = 10
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		// A stop at READY that run's stop_at_ready armed belongs to the run:
		// a timeout of this wait must leave it.
		s.cmu.Lock()
		runArmed := s.readyByRun
		s.cmu.Unlock()
		if a.UntilReady {
			ws, r := s.open("")
			if r != nil {
				return r
			}
			if r := s.armReady(ws); r != nil {
				return r
			}
			// A program that ended before the stop was armed is at READY
			// already: answer at once, and leave nothing armed.
			if !d.Status().Stopped() && s.atReadyNow() {
				s.disarmReady()
				m := s.stateJSON(ctx, d)
				m["reason"], m["ready"], m["already_ready"], m["timed_out"] = "BASIC ready", true, true, false
				m["message"] = "BASIC was at READY already (the program had ended before the stop was armed), so there was nothing to wait for."
				return okResult(m)
			}
		}
		seen := s.intr.Load()
		interrupted := false
		got := s.wait(ctx, time.Duration(a.Timeout)*time.Second, func() bool {
			st := d.Status()
			if s.intr.Load() != seen { // stop or pause came: give the answer now
				interrupted = true
				return true
			}
			return st.Stopped() || !st.Active || st.State == debugger.Exited
		})
		var ready map[string]any
		if got && !interrupted {
			ready, _ = s.settleReady(ctx, d)
		}
		m := s.stateJSON(ctx, d)
		for k, v := range ready {
			m[k] = v
		}
		if ready != nil {
			m["reason"] = "BASIC ready"
		}
		m["timed_out"] = !got
		if a.UntilReady && !runArmed {
			// armed by this wait: left armed it would fire on the END of a
			// later RUN, or be taken for run's stop by a later wait.
			s.disarmReady()
		}
		if a.UntilReady && !got {
			if runArmed {
				// armed by run with stop_at_ready: it stays, for the run
				m["ready_stop_disarmed"] = false
				m["message"] = "The program did not end in time. The stop at READY that run armed (stop_at_ready) stays armed."
			} else {
				m["ready_stop_disarmed"] = true
				m["message"] = "The program did not end in time. The stop at READY was removed; call wait_stop with until_ready again, or run with stop_at_ready, to arm it."
			}
		}
		if interrupted {
			m["interrupted"] = true
		}
		return okResult(m)
	},
}
