package dapserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/mcp"
	"pagezero/internal/project"
)

const threadID = 1

// session is what launch set up: the project, and what to run.
type session struct {
	root        string
	ws          *cli.Workspace
	debug       bool
	stopOnEntry bool
	started     bool // configurationDone was handled: the program was started
	// Breakpoints the client asked for, with the message of the ones that
	// could not be accepted, by breakpoint id.
	notes   map[int]string
	notesMu sync.Mutex
	built   atomic.Bool // the build is done and the program runs: breakpoints are resolved
}

func (s *Server) session() *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ses
}

func (s *Server) controller() *ide.Controller {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctl == nil {
		wake := func() {
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
		if s.cfg.Env.NewController != nil {
			s.ctl = s.cfg.Env.NewController(wake)
		} else {
			s.ctl = ide.NewController(ide.DefaultDeps(), wake)
		}
	}
	return s.ctl
}

// debugSession returns the debug session when the program is stopped.
func (s *Server) stopped() (*ide.Debug, error) {
	d := s.debugOrNil()
	if d == nil {
		return nil, errors.New("there is no debug session (launch the program first)")
	}
	if !d.Status().Stopped() {
		return nil, errors.New("the program is running: pause it first")
	}
	return d, nil
}

func (s *Server) debugOrNil() *ide.Debug {
	if s.session() == nil {
		return nil
	}
	s.mu.Lock()
	ctl := s.ctl
	s.mu.Unlock()
	if ctl == nil {
		return nil
	}
	d := ctl.Debug()
	if d == nil || !d.Status().Active {
		return nil
	}
	return d
}

func trustText(root string) string {
	return "The project folder " + quoteShort(root) + " is not trusted, so the program is not built or started. " +
		"Open the folder in PageZero and choose File > Trust Project Folder, then start the debug session again."
}

func (s *Server) launch(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Project     string `json:"project"`
		Target      string `json:"target"`
		Machine     string `json:"machine"`
		StopOnEntry bool   `json:"stopOnEntry"`
		NoDebug     bool   `json:"noDebug"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad launch arguments: " + cli.OneLine(err.Error(), 200))
	}
	if s.session() != nil {
		return result{}, errors.New("a program was already launched in this session")
	}
	if strings.TrimSpace(a.Target) != a.Target || len(a.Target) > 100 || len(a.Machine) > 100 {
		return result{}, errors.New("bad target or machine name")
	}
	dir := s.cfg.Dir
	if a.Project != "" {
		dir = a.Project
		if !filepath.IsAbs(dir) {
			base, err := mcp.Root(s.cfg.Dir)
			if err != nil {
				return result{}, errors.New("cannot tell the project folder: " + cli.OneLine(err.Error(), 200))
			}
			dir = filepath.Join(base, dir)
		}
	}
	root, err := mcp.Root(dir)
	if err != nil {
		return result{}, errors.New("cannot tell the project folder: " + cli.OneLine(err.Error(), 200))
	}
	if _, err := os.Stat(filepath.Join(root, project.FileName)); err != nil {
		return result{}, fmt.Errorf("there is no %s in %s: set \"project\" to the project folder", project.FileName, quoteShort(root))
	}
	set, err := s.cfg.Env.LoadSettings()
	if err != nil {
		return result{}, errors.New("PageZero's settings file cannot be read: " + cli.OneLine(err.Error(), 300))
	}
	if !set.Trusts(root) {
		return result{}, errors.New(trustText(root))
	}
	env := s.cfg.Env
	env.Ctx = ctx
	ws, probs := cli.Open(root, a.Target, env)
	if ws == nil {
		var b strings.Builder
		b.WriteString("The project cannot be used:")
		for i, p := range probs {
			if i == 10 {
				b.WriteString(" ...")
				break
			}
			b.WriteString(" " + p.String() + ";")
		}
		return result{}, errors.New(b.String())
	}
	id := ws.Project().Machine
	if id == "" {
		id = machine.C64.ID
	}
	if a.Machine != "" && !strings.EqualFold(a.Machine, id) {
		return result{}, fmt.Errorf("the project's machine is %s, not %s: change it in %s", id, quoteShort(a.Machine), project.FileName)
	}
	ctl := s.controller()
	ctl.Breakpoints.SetProject(ws.Project())
	s.mu.Lock()
	s.ses = &session{root: root, ws: ws, debug: !a.NoDebug, stopOnEntry: a.StopOnEntry, notes: map[int]string{}}
	s.mu.Unlock()
	// The client sends its breakpoints once it sees initialized.
	return result{after: []func(){func() { s.out.event("initialized", nil) }}}, nil
}

func (s *Server) attach(ctx context.Context, args json.RawMessage) (result, error) {
	return result{}, errors.New("attach is not supported: use launch, which builds and starts the program in VICE")
}

// configurationDone builds the target and starts it under the debugger, in
// the background; the answer comes at once and the program's events follow.
func (s *Server) configurationDone(ctx context.Context, args json.RawMessage) (result, error) {
	ses := s.session()
	if ses == nil {
		return result{}, errors.New("launch first")
	}
	if ses.started {
		return result{}, nil
	}
	ses.started = true
	ctl := s.controller()
	job := ide.Job{Project: ses.ws.Project(), Target: ses.ws.Target(), Run: true, Debug: ses.debug, Trusted: ses.ws.Trusted()}
	if err := ctl.Start(job); err != nil {
		return result{}, errors.New("cannot start: " + cli.OneLine(err.Error(), 300))
	}
	mctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.mu.Lock()
	s.monStop, s.monDone = cancel, done
	s.mu.Unlock()
	go func() {
		defer close(done)
		s.runMonitor(mctx, ctl, ses)
	}()
	return result{}, nil
}

// runMonitor runs monitor and turns a panic in it into an end of the
// session the client sees, instead of a crash of the whole adapter: the
// panic goes to the log, the client gets the error on its console and the
// end of the program, and the emulator is stopped. A disconnect from the
// client then ends the server as usual.
func (s *Server) runMonitor(ctx context.Context, ctl *ide.Controller, ses *session) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		s.logf("monitor: panic: %v\n%s", r, debug.Stack())
		s.output("stderr", "Internal error in the debug adapter: the program was ended. Start the debug session again.")
		if ctl != nil {
			ctl.Stop()
		}
		s.programEnded(1)
	}()
	s.monitor(ctx, ctl, ses)
}

// output sends text to the client's debug console.
func (s *Server) output(category, text string) {
	if text == "" {
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	s.out.event("output", map[string]any{"category": category, "output": text})
}

// terminated tells the client the program ended, once. code is the exit code
// of the "exited" event: 0 for a normal end, 1 when the build failed or the
// program did not start.
func (s *Server) terminated(code int) {
	s.termOnce.Do(func() {
		s.out.event("exited", map[string]any{"exitCode": code})
		s.out.event("terminated", nil)
	})
}

// programEnded reports the end of a program the client did not ask to end.
func (s *Server) programEnded(code int) {
	if !s.ending.Load() {
		s.terminated(code)
	}
}

// monitor watches the controller: it reports the build, the stops, the
// logpoint lines and the end of the program as events.
func (s *Server) monitor(ctx context.Context, ctl *ide.Controller, ses *session) {
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	next := func() bool {
		select {
		case <-ctx.Done():
			return false
		case <-s.wake:
		case <-tick.C:
		}
		return true
	}
	for ctl.Status().Busy {
		if !next() {
			return
		}
	}
	st := ctl.Status()
	if st.Result != nil {
		for _, p := range cli.ProblemsOf(st.Result.Diagnostics) {
			cat := "console"
			if p.Severity == "error" {
				cat = "stderr"
			}
			s.output(cat, p.String())
		}
	}
	if st.Kind != ide.KindRunning || !st.Running {
		msg := ses.ws.DescribeRun(st)
		if msg == "" {
			msg = "The program did not start."
		}
		s.output("stderr", msg)
		s.programEnded(1)
		return
	}
	ses.built.Store(true)
	var seq, logs uint64
	refusals := map[int]string{} // the last refusal told to the client, by breakpoint
	s.reportBreakpoints(ctl, ses, refusals)
	if ses.stopOnEntry && ses.debug {
		if d := ctl.Debug(); d != nil {
			d.Pause()
		}
	}
	for {
		st := ctl.Status()
		d := ctl.Debug()
		s.reportRefusals(ctl, ses, refusals)
		if d != nil {
			lines, total := d.LogsSince(logs)
			logs = total
			for _, l := range lines {
				s.output("console", l)
			}
			ds := d.Status()
			if ds.Stopped() && ds.Stop != nil && ds.Stop.Seq != seq {
				seq = ds.Stop.Seq
				reason, text := stopReason(ds.Stop, ses.stopOnEntry)
				ses.stopOnEntry = false
				body := map[string]any{"reason": reason, "threadId": threadID, "allThreadsStopped": true}
				if text != "" {
					body["text"] = text
					body["description"] = text
				}
				s.out.event("stopped", body)
			}
		}
		if !st.Running || (ses.debug && (d == nil || !d.Status().Active)) {
			code := 0
			if st.Err != nil {
				s.output("stderr", cli.OneLine(st.Err.Error(), 300))
				code = 1
			}
			s.programEnded(code)
			return
		}
		if !next() {
			return
		}
	}
}

// stopReason maps a stop of the debugger to the DAP reason and a text.
func stopReason(sp *debugger.Stop, entry bool) (reason, text string) {
	switch sp.Reason {
	case debugger.ReasonBreakpoint:
		return "breakpoint", ""
	case debugger.ReasonStep, debugger.ReasonRunTo, debugger.ReasonBasicLine:
		return "step", ""
	case debugger.ReasonWatchpoint, debugger.ReasonBasicVar:
		return "data breakpoint", ""
	case debugger.ReasonBRK:
		return "exception", fmt.Sprintf("BRK at $%04X", sp.InterruptedPC)
	case debugger.ReasonJAM:
		return "exception", fmt.Sprintf("The CPU jammed at $%04X (illegal opcode)", sp.PC)
	case debugger.ReasonBasicError:
		return "exception", cli.OneLine(fmt.Sprintf("BASIC error %d in line %d: %s", sp.BasicError, sp.BasicLine, sp.BasicText), 200)
	case debugger.ReasonStart:
		return "entry", ""
	case debugger.ReasonPause:
		if entry {
			return "entry", ""
		}
		return "pause", ""
	}
	return "pause", ""
}

// endProgram stops the emulator and waits for it to end.
func (s *Server) endProgram(ctx context.Context) {
	s.ending.Store(true)
	s.mu.Lock()
	ctl := s.ctl
	s.mu.Unlock()
	if ctl == nil {
		return
	}
	if ctl.Stop() {
		s.wait(ctx, 10*time.Second, func() bool { st := ctl.Status(); return !st.Busy && !st.Running && !st.Debug.Active })
	}
}

func (s *Server) terminate(ctx context.Context, args json.RawMessage) (result, error) {
	s.endProgram(ctx)
	return result{after: []func(){func() { s.terminated(0) }}}, nil
}

func (s *Server) disconnect(ctx context.Context, args json.RawMessage) (result, error) {
	// VICE always ends with the session, whatever terminateDebuggee says.
	s.endProgram(ctx)
	return result{exit: true}, nil
}

func (s *Server) threads(ctx context.Context, args json.RawMessage) (result, error) {
	return result{body: map[string]any{"threads": []any{map[string]any{"id": threadID, "name": "6510"}}}}, nil
}

func (s *Server) setExceptionBreakpoints(ctx context.Context, args json.RawMessage) (result, error) {
	return result{body: map[string]any{"breakpoints": []any{}}}, nil
}

func (s *Server) sourceReq(ctx context.Context, args json.RawMessage) (result, error) {
	return result{}, errors.New("sources are files of the project: open them from the project folder")
}

// ---- running ----

func (s *Server) continueReq(ctx context.Context, args json.RawMessage) (result, error) {
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	d.Continue()
	return result{body: map[string]any{"allThreadsContinued": true}}, nil
}

type stepArgs struct {
	ThreadID    int    `json:"threadId"`
	Granularity string `json:"granularity"`
}

func (s *Server) step(args json.RawMessage, f func(d *ide.Debug, instr bool)) (result, error) {
	var a stepArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad step arguments")
	}
	if a.ThreadID != 0 && a.ThreadID != threadID {
		return result{}, errors.New("there is one thread, 1")
	}
	d, err := s.stopped()
	if err != nil {
		return result{}, err
	}
	f(d, a.Granularity == "instruction")
	return result{}, nil
}

func (s *Server) next(ctx context.Context, args json.RawMessage) (result, error) {
	return s.step(args, func(d *ide.Debug, instr bool) {
		if instr {
			d.StepInstruction(true)
		} else {
			d.StepOver()
		}
	})
}

func (s *Server) stepIn(ctx context.Context, args json.RawMessage) (result, error) {
	return s.step(args, func(d *ide.Debug, instr bool) {
		if instr {
			d.StepInstruction(false)
		} else {
			d.StepInto()
		}
	})
}

func (s *Server) stepOut(ctx context.Context, args json.RawMessage) (result, error) {
	return s.step(args, func(d *ide.Debug, _ bool) { d.StepOut() })
}

func (s *Server) pause(ctx context.Context, args json.RawMessage) (result, error) {
	d := s.debugOrNil()
	if d == nil {
		return result{}, errors.New("there is no debug session (launch the program first)")
	}
	if !d.Status().Stopped() {
		d.Pause()
	}
	return result{}, nil
}

// setNote remembers why a breakpoint could not be had as asked (nil clears it).
func (ses *session) setNote(id int, err error) {
	ses.notesMu.Lock()
	defer ses.notesMu.Unlock()
	if err == nil {
		delete(ses.notes, id)
		return
	}
	ses.notes[id] = err.Error()
}

// note is the reason set by setNote, as an error, or nil.
func (ses *session) note(id int) error {
	ses.notesMu.Lock()
	defer ses.notesMu.Unlock()
	if m, ok := ses.notes[id]; ok {
		return errors.New(m)
	}
	return nil
}
