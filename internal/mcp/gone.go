package mcp

import (
	"fmt"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
)

// Why the emulator is gone: the first call that finds it ended says by whom,
// with what exit status, with its last output and where the program last was.
// Later calls give their short refusal only (vice_log keeps the output).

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

// goneNote says why the emulator of this server is not running, or "" when it
// runs, none was started, or a call was told already since it ended (the
// note is given once).
func (s *Server) goneNote(ctl *ide.Controller) string {
	st := ctl.Status()
	if st.Running || st.Busy {
		return ""
	}
	raw, started := ctl.EmulatorOutput()
	if !started {
		return ""
	}
	s.cmu.Lock()
	by, pc, hasPC, told := s.endedBy, s.lastPC, s.hasLastPC, s.goneTold
	s.goneTold = true
	s.cmu.Unlock()
	if told {
		return ""
	}
	var b strings.Builder
	b.WriteString("The emulator has ended: ")
	switch {
	case by != "":
		b.WriteString(by)
	case st.Kind == ide.KindCrashed && st.Err != nil:
		b.WriteString("it failed (" + cli.OneLine(st.Err.Error(), 160) + ")")
	case st.Kind == ide.KindExited:
		b.WriteString("it exited by itself with no error (exit status 0; the program or VICE quit, or the window was closed)")
	case st.Kind == ide.KindStopped:
		b.WriteString("it was stopped")
	default:
		b.WriteString("the reason is not known")
	}
	b.WriteString(".")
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

// withGone appends the reason the emulator is gone to a refusal text.
func (s *Server) withGone(msg string) string {
	if n := s.goneNote(s.controller()); n != "" {
		return msg + " " + n
	}
	return msg
}
