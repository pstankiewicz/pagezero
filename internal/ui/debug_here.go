package ui

import (
	"pagezero/internal/ide"
)

// Debug to Here: from a cold start, a one-shot breakpoint on a line and a
// debug session. The breakpoint goes away when the program stops on it, when
// the session ends, or when the session could not start.

// oneShotBP is the breakpoint of a Debug to Here.
type oneShotBP struct {
	file    string
	line    int
	created bool // PageZero set it; a breakpoint the user had stays
	sawBusy bool // the build or launch was seen running
	sawLive bool // the session was seen
}

// canDebugToHere says a session can start now: none runs and no build is on.
func (s *state) canDebugToHere() bool {
	return s.ctl.Debug() == nil && !s.dbgStatus.Active && !s.ctl.Status().Busy &&
		s.wsLoaded && s.ws.Project != nil
}

// debugToCursor is the command: Debug to Here at the caret line.
func (s *state) debugToCursor() {
	line, _ := s.ed.Caret()
	s.debugToHere(s.cur, line+1)
}

// debugToHere starts a debug session that stops at a 1-based line of a
// document. A session that already runs is not touched.
func (s *state) debugToHere(od *openDoc, line int) {
	rel := s.relPath(od)
	if rel == "" {
		s.status = s.tr.T("status_bp_no_file")
		return
	}
	if !s.canDebugToHere() {
		s.status = s.tr.T("status_debug_to_busy")
		return
	}
	s.dropOneShot() // an older one that was never cleaned up
	one := &oneShotBP{file: rel, line: line}
	if _, ok := s.ctl.Breakpoints.Get(rel, line); !ok {
		s.ctl.ToggleBreakpoint(rel, line)
		one.created = true
	}
	s.oneShot = one
	s.startJob(jobDebug)
	if st := s.ctl.Status(); !st.Busy && s.ctl.Debug() == nil {
		s.dropOneShot() // the start was refused (no project, a save failed)
	}
}

// dropOneShot takes the one-shot breakpoint away when PageZero set it.
func (s *state) dropOneShot() {
	one := s.oneShot
	s.oneShot = nil
	if one == nil || !one.created {
		return
	}
	if _, ok := s.ctl.Breakpoints.Get(one.file, one.line); ok {
		s.ctl.ToggleBreakpoint(one.file, one.line)
	}
}

// followOneShot runs every frame while a Debug to Here waits: it removes the
// breakpoint at the first stop (on its line or on another breakpoint), or when the session
// never came or is over.
func (s *state) followOneShot(ds ide.DebugStatus, busy bool) {
	one := s.oneShot
	if one == nil {
		return
	}
	switch {
	case ds.Active:
		if !one.sawLive {
			// The build is done: a line that gave no code is never reached,
			// the program just runs. Say so.
			if bp, ok := s.ctl.Breakpoints.Get(one.file, one.line); ok && !bp.Resolved {
				// poll writes the status of the controller after this; it
				// keeps this text over it (see state.oneShotNote).
				s.oneShotNote = s.tr.TF("status_debug_to_nocode", map[string]any{"Line": one.line})
				s.status = s.oneShotNote
			}
		}
		one.sawLive = true
		if ds.Stopped() {
			// The first stop of any kind ends the one-shot: on its own
			// line it did its job, on another breakpoint it must not stay
			// behind in the gutter and the saved session.
			s.dropOneShot()
		}
	case one.sawLive:
		s.dropOneShot() // the session ended
	case busy:
		one.sawBusy = true
	case one.sawBusy:
		s.dropOneShot() // the build failed or was cancelled
	}
}
