package mcp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// Why the emulator is gone: the first call that finds it ended says by whom,
// with what exit status, with its last output and where the program last was.
// Later calls give the reason briefly (vice_log keeps the output). The reason
// stays available until a new run starts.

// Who ended the emulator, when this server did.
const (
	endedByIdle = "this server closed it after the idle timeout (no tool call for a long time)"
	endedByStop = "the stop tool ended it"
)

// noteEnd records who is about to end the emulator.
func (s *Server) noteEnd(by string) {
	s.cmu.Lock()
	s.endedBy, s.goneTold = by, false
	s.cmu.Unlock()
}

// noteStop remembers where the program last stood, for goneNote.
func (s *Server) noteStop(pc uint16) {
	s.cmu.Lock()
	s.lastPC, s.hasLastPC = pc, true
	s.cmu.Unlock()
}

// forgetEnd clears the notes of the previous emulator at a new run.
func (s *Server) forgetEnd() {
	s.cmu.Lock()
	s.endedBy, s.hasLastPC, s.goneTold = "", false, false
	s.cmu.Unlock()
}

// exitReason says how a process ended: its exit code, or the signal that
// killed it. A kill by SIGKILL with no exit code gets the macOS hint.
func exitReason(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			sig := ws.Signal()
			name := signalName(sig)
			r := "it was killed by signal " + name
			if sig == syscall.SIGKILL {
				r += " with no exit code (macOS kills processes under memory pressure this way, and so can another program or the user)"
			}
			return r
		}
		return fmt.Sprintf("it exited with exit code %d", ee.ExitCode())
	}
	return "it failed (" + cli.OneLine(err.Error(), 160) + ")"
}

func signalName(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGKILL:
		return "SIGKILL"
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGSEGV:
		return "SIGSEGV"
	case syscall.SIGABRT:
		return "SIGABRT"
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGHUP:
		return "SIGHUP"
	case syscall.SIGILL:
		return "SIGILL"
	case syscall.SIGBUS:
		return "SIGBUS"
	case syscall.SIGPIPE:
		return "SIGPIPE"
	case syscall.SIGQUIT:
		return "SIGQUIT"
	}
	return fmt.Sprintf("%d (%s)", int(sig), sig.String())
}

// endReason says how the emulator ended, without a full stop.
func (s *Server) endReason(ctl *ide.Controller, st ide.Status) string {
	s.cmu.Lock()
	by := s.endedBy
	s.cmu.Unlock()
	end := ctl.EmulatorEnd()
	switch {
	case by != "":
		return by
	case end.MonitorLost:
		return "PageZero closed it because its monitor connection broke"
	case end.ByUs && st.Kind == ide.KindCrashed && st.Err != nil:
		// A start that failed after the process began: the cause is the
		// start error, not the stop that followed.
		return "its start failed (" + cli.OneLine(st.Err.Error(), 160) + ")"
	case end.ByUs:
		return "PageZero stopped it (a stop or a new run)"
	case end.Err != nil:
		return exitReason(end.Err)
	case st.Kind == ide.KindCrashed && st.Err != nil:
		return "it failed (" + cli.OneLine(st.Err.Error(), 160) + ")"
	case st.Kind == ide.KindStopped:
		return "it was stopped"
	case end.Ended:
		return "it exited with exit code 0 (the program or VICE quit, or the user closed the window)"
	}
	return "the reason is not known"
}

// goneNote says why the emulator of this server is not running, or "" when it
// runs or none was started in this session. The first call after the end
// gets the full note, later ones a short one with the same reason.
func (s *Server) goneNote(ctl *ide.Controller) string {
	st := ctl.Status()
	if st.Running || st.Busy {
		return ""
	}
	raw, started := ctl.EmulatorOutput()
	if !started {
		return ""
	}
	reason := s.endReason(ctl, st)
	s.cmu.Lock()
	pc, hasPC, told := s.lastPC, s.hasLastPC, s.goneTold
	s.goneTold = true
	s.cmu.Unlock()
	if told {
		return "The emulator ended earlier: " + reason + ". Call run to start it again."
	}
	var b strings.Builder
	b.WriteString("The emulator has ended: " + reason + ".")
	if hasPC {
		fmt.Fprintf(&b, " Last known pc $%04X.", pc)
	}
	if text, _ := tailLog(raw, 6); strings.TrimSpace(text) != "" {
		b.WriteString(" Last output of VICE: " + cli.OneLine(strings.ReplaceAll(text, "\n", " | "), 600) + " (vice_log has more.)")
	} else {
		b.WriteString(" VICE printed nothing.")
	}
	return b.String()
}

// goneMarkers are the texts of a refusal that says no emulator runs.
var goneMarkers = []string{"no emulator is running", "No program is running", "There is no debug session", "the emulator has exited"}

// explainGone adds the reason the emulator ended to an error result that
// says none runs, when it ran earlier in this session and has no reason yet.
func (s *Server) explainGone(res *toolResult) {
	if res == nil || !res.isError || strings.Contains(res.text, "The emulator has ended") || strings.Contains(res.text, "The emulator ended earlier") {
		return
	}
	for _, m := range goneMarkers {
		if strings.Contains(res.text, m) {
			if n := s.goneNote(s.controller()); n != "" {
				res.text += " " + n
			}
			return
		}
	}
}

// withGone appends the reason the emulator is gone to a refusal text.
func (s *Server) withGone(msg string) string {
	if n := s.goneNote(s.controller()); n != "" {
		return msg + " " + n
	}
	return msg
}

// readFailed is the refusal of a read that failed: the reason, and what to do
// (nothing to pause when the emulator is gone; explainGone adds why).
func readFailed(what string, err error) *toolResult {
	text := "Cannot read " + what + ": " + cli.OneLine(err.Error(), 200) + "."
	if errors.Is(err, ide.ErrNoSession) || errors.Is(err, debugger.ErrExited) {
		return errResult(text + " Call run to start the program again.")
	}
	if errors.Is(err, ide.ErrRunning) {
		return errResult("Cannot read " + what + ": the program is running. Call pause first.")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errResult(text + " VICE answered too slowly; try again.")
	}
	return errResult(text + " Pause the program first.")
}
