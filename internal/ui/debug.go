package ui

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"gioui.org/op/paint"

	"pagezero/internal/debugger"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
)

// This file connects the debugger to the window: the commands, the
// breakpoints in the editor, the stop line, and the life of the dock.

func (s *state) registerDebugCommands() {
	s.disp.On(ide.CmdDebug, s.debugOrContinue)
	s.disp.On(ide.CmdContinue, s.withDebug((*ide.Debug).Continue))
	s.disp.On(ide.CmdPause, s.withDebug((*ide.Debug).Pause))
	s.disp.On(ide.CmdStepOver, s.withDebug((*ide.Debug).StepOver))
	s.disp.On(ide.CmdStepInto, s.withDebug((*ide.Debug).StepInto))
	s.disp.On(ide.CmdStepOut, s.withDebug((*ide.Debug).StepOut))
	s.disp.On(ide.CmdRunToCursor, s.runToCursor)
	s.disp.On(ide.CmdDebugToCursor, s.debugToCursor)
	s.disp.On(ide.CmdStepFrame, s.withDebug((*ide.Debug).StepFrame))
	s.disp.On(ide.CmdRunToRaster, s.askRaster)
	s.disp.On(ide.CmdStopOnBRK, func() { s.toggleStopOn(ide.InterruptBRK) })
	s.disp.On(ide.CmdStopOnIRQ, func() { s.toggleStopOn(ide.InterruptIRQ) })
	s.disp.On(ide.CmdStopOnNMI, func() { s.toggleStopOn(ide.InterruptNMI) })
	s.disp.On(ide.CmdToggleBreakpoint, s.toggleBreakpointAtCaret)
	s.disp.On(ide.CmdToggleDebugDock, s.toggleDock)
	s.disp.On(ide.CmdDebugSwitchTarget, s.switchDebugTarget)
	s.registerViceCommands()
	s.registerMeasureCommands()
	s.registerProfileCommands()
	s.registerRewindCommands()
	s.registerPanelCommands()
}

// toggleStopOn turns the stop at BRK, IRQ or NMI on or off.
func (s *state) toggleStopOn(k ide.InterruptKind) {
	if d := s.ctl.Debug(); d != nil {
		d.ToggleStopOn(k)
	}
}

// askRaster asks for a raster line and runs to it.
func (s *state) askRaster() {
	d := s.ctl.Debug()
	if d == nil || s.dbg == nil {
		return
	}
	s.dbg.hidden = false
	s.dbg.ask(s.tr.T("dbg_prompt_raster"), "", func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		v, err := ide.ParseAddr(nil, text)
		if err != nil || v > 0x1FF {
			s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": text})
			return
		}
		s.dbg.note = ""
		d.RunToRaster(int(v))
	})
}

// withDebug runs a command of the debug session; without one it does nothing.
func (s *state) withDebug(f func(*ide.Debug)) func() {
	return func() {
		if d := s.ctl.Debug(); d != nil {
			f(d)
		}
	}
}

// debugOrContinue is F5: it starts a debug session, or lets a stopped
// program run.
func (s *state) debugOrContinue() {
	if d := s.ctl.Debug(); d != nil {
		if d.Status().Stopped() {
			d.Continue()
		} else if d.Status().State == debugger.Running {
			s.status = s.tutKeys(s.tr.T("status_already_running"))
		}
		return
	}
	if s.userSettings().Emulator.RunBuiltin() && s.wsLoaded && s.ws.Project != nil && s.machineProfile().IsC64() {
		s.emuDebugBuiltin(true) // Debug follows the run target; VICE takes the rest
		return
	}
	s.startJob(jobDebug)
}

func (s *state) toggleDock() {
	if s.dbg == nil {
		return
	}
	s.dbg.hidden = !s.dbg.hidden
	if !s.dbg.hidden {
		s.refreshDebug()
	}
}

// runToCursor runs to the line of the caret in the file being shown.
func (s *state) runToCursor() {
	d := s.ctl.Debug()
	if d == nil {
		return
	}
	rel := s.relPath(s.cur)
	if rel == "" {
		s.status = s.tr.T("status_cursor_no_file")
		return
	}
	line, _ := s.ed.Caret()
	d.RunToLine(rel, line+1)
}

// ---- breakpoints in the editor ----

// relPath is the project-relative path of a document, or "" when it has no
// file or lies outside the project.
func (s *state) relPath(od *openDoc) string {
	if od == nil || od.doc.Path == "" || s.ws.Project == nil {
		return ""
	}
	if od.relProj != s.ws.Project || od.relPath != od.doc.Path {
		od.relProj, od.relPath = s.ws.Project, od.doc.Path
		od.rel, _ = s.ws.Project.Rel(od.doc.Path)
	}
	return od.rel
}

func (s *state) toggleBreakpointAtCaret() {
	line, _ := s.ed.Caret()
	s.toggleBreakpoint(s.cur, line+1)
}

// toggleBreakpoint toggles the breakpoint on a 1-based line of a document.
func (s *state) toggleBreakpoint(od *openDoc, line int) {
	rel := s.relPath(od)
	if rel == "" {
		s.status = s.tr.T("status_bp_no_file")
		return
	}
	s.ctl.ToggleBreakpoint(rel, line)
}

// shiftBreakpoints moves the breakpoints of a document with its text and
// returns those the edit dropped.
func (s *state) shiftBreakpoints(od *openDoc, e buffer.Edit) []ide.Breakpoint {
	if rel := s.relPath(od); rel != "" && s.ctl.Breakpoints.Len() > 0 {
		return s.ctl.Breakpoints.ShiftDropped(rel, e)
	}
	return nil
}

// refreshMarks reads the breakpoints of the files being shown when they
// changed. It runs once per frame and does little: a version number check.
func (s *state) refreshMarks() {
	seq := s.ctl.Breakpoints.Seq()
	rel := s.relPath(s.cur)
	if seq != s.markSeq && s.wsLoaded {
		s.touch() // the breakpoints are part of the session
	}
	if rel != s.markFile || seq != s.markSeq {
		s.markFile, s.markSeq = rel, seq
		s.marks = s.ctl.Breakpoints.InFile(rel, s.marks)
	}
	// Other groups may show other files.
	if s.groupCount() < 2 {
		return
	}
	for _, g := range s.groups() {
		t := g.cur()
		if t == nil || t.od == nil || t.od == s.cur {
			continue
		}
		od := t.od
		if r := s.relPath(od); r != od.markRel || seq != od.markSeq {
			od.markRel, od.markSeq = r, seq
			od.marks = s.ctl.Breakpoints.InFile(r, od.marks)
		}
	}
}

// mark says what the breakpoint column shows for a 0-based line of the
// document being edited.
func (s *state) mark(line int) view.Mark { return s.markFor(s.cur, line) }

// markFor says what the breakpoint column of a document shows for a 0-based
// line.
func (s *state) markFor(od *openDoc, line int) view.Mark {
	marks := s.marks
	if od != s.cur {
		marks = od.marks
	}
	bp, ok := marks[line+1]
	if !ok {
		return s.testMarkAt(od, line)
	}
	hollow := bp.Disabled || !bp.Resolved
	var drive view.Mark
	if bp.Unit != 0 {
		drive = view.MarkDrive // a breakpoint in a drive's CPU: square
	}
	switch {
	case bp.Log != "" && hollow:
		return view.MarkLogOff | drive
	case bp.Log != "":
		return view.MarkLog | drive
	case bp.Conditional() && hollow:
		return view.MarkCondOff | drive
	case bp.Conditional():
		return view.MarkCond | drive
	case hollow:
		return view.MarkBreakOff | drive
	}
	return view.MarkBreak | drive
}

// ---- the debug session in the window ----

// pollDebug follows the debug session: it creates the dock when one starts,
// takes in what a background read produced, shows the stop line, and drops
// the dock when the session ends. It runs every frame and reads nothing from
// VICE itself.
func (s *state) pollDebug() {
	st := s.ctl.Status()
	ds := st.Debug
	s.dbgStatus = ds
	s.followOneShot(ds, st.Busy)
	if ds.Active && !s.wasActive {
		s.wasActive = true
		s.sessionN++
		s.captureView()
		s.dbg = nil // a new session gets a new dock
	}
	s.keepSync(ds, st.Result)
	if !ds.Active {
		s.wasActive = false
		s.inlineEnd()
		if s.dbg != nil {
			s.clearExec()
			if !s.keep.any() && !s.dbg.idle {
				s.captureView()
				s.dbg = nil
			} else if !s.dbg.retained {
				// The profiler results stay in a dock of their own.
				s.dbg.retained = true
				if s.dbg.tab != tabProfile && s.dbg.tab != tabTimeline && s.dbg.tab != tabCoverage {
					s.dbg.tab = tabProfile
				}
			}
		}
		return
	}
	if s.dbg == nil {
		s.dbg = newDebugUI()
		s.dbg.tab = s.groupPanel(grpCPU)
		if ds.Basic && !s.plainBasicDock {
			// A BASIC program has no use for the interpreter's registers: it
			// opens on its variables, whatever the CPU group showed last.
			s.dbg.tab = tabVars
		}
		s.dbg.gen = ds.Gen
		s.dbg.liveHz = s.liveHz()
		if s.view != nil {
			s.dbg.hg.apply(*s.view)
		}
	}
	d := s.dbg
	if ds.Restarts != d.restarts {
		// A restarted program is not the one the memory edits were made in:
		// Undo would write the old run's bytes into it.
		d.restarts = ds.Restarts
		d.me.stale()
	}
	s.updateChangeWatch(ds)
	if snap := d.take(); snap != nil {
		d.busy = false
		if snap.Live {
			// A read of the running program: the memory and screen tabs only.
			if ds.State == debugger.Running && !ds.Measure.Running {
				d.snap, d.have, d.liveSnap = *snap, true, true
				d.me.pend = nil
				d.regs.invalidate()
				if snap.Screen != nil && snap.Screen != d.screenImg {
					d.screenImg = snap.Screen
					d.screenOp = paint.NewImageOp(snap.Screen)
				}
			}
		} else if snap.Gen == ds.Gen && ds.Stopped() {
			d.liveSnap = false
			s.setExecNote(snap)
			s.fillInline(snap)
			d.snap, d.have = *snap, true
			d.me.pend = nil // the memory was read after the writes
			d.regs.invalidate()
			d.takeHeatGfx(snap)
			if snap.Screen != nil && snap.Screen != d.screenImg {
				d.screenImg = snap.Screen
				d.screenOp = paint.NewImageOp(snap.Screen)
			}
		} else if ds.Stopped() {
			d.again = true
		}
		if d.again {
			d.again = false
			s.refreshDebug()
		}
	}
	state := int(ds.State)
	if ds.Measure.Running {
		// The program stops and goes again many times by itself; the panels
		// catch up when the measurement ends.
		return
	}
	if ds.Gen != d.gen || state != d.state {
		wasStopped := d.state == int(debugger.Stopped)
		d.gen, d.state = ds.Gen, state
		if ds.Stopped() {
			d.note = ""
			d.disAt = false // the disassembly follows PC again
			// Only a stop that is new moves the editor and takes the
			// keyboard. A refresh of the same stop (a register or memory
			// edit bumps the generation) leaves both where they are.
			if ds.Stop != nil && (!wasStopped || ds.Stop.Seq != d.stopSeq) {
				d.me.stale()
				s.showStop(ds.Stop)
				d.stopSeq = ds.Stop.Seq
			}
			s.refreshDebug()
		} else {
			d.have = d.have && d.liveSnap && s.liveTab()
			d.me.stale()
			s.clearExec()
			s.inlineHide()
		}
	}
	s.liveTick()
	s.pollHover()
	if d.memMoved {
		d.memMoved = false
		s.refreshDebug()
	}
}

// liveTab reports whether the shown tab has a live view. The All scope of the
// Variables panel has one for its Watch section, and only while there are
// watch expressions.
func (s *state) liveTab() bool {
	if s.dbg == nil {
		return false
	}
	switch s.dbg.tab {
	case tabMemory, tabScreen, tabWatch:
		return true
	case tabVariables:
		return s.ctl.Watches.Len() > 0
	}
	return false
}

// liveRate is the number of live reads per second: 0 while the live preview
// is off in the settings, whatever tab is shown.
func (s *state) liveRate() int {
	if s.dbg == nil {
		return 0
	}
	return max(s.dbg.liveHz, 0)
}

// liveOn reports whether the live preview should be read now: it is on in
// the settings, the program runs, and the memory, screen or watch tab is
// visible. Without a session nothing is read.
func (s *state) liveOn() bool {
	d := s.dbg
	return d != nil && s.liveRate() > 0 && !d.hidden && !d.retained && s.liveTab() &&
		s.dbgStatus.Active && s.dbgStatus.State == debugger.Running && !s.dbgStatus.Measure.Running
}

// liveTick asks for the next live read when it is due. Nothing is read while
// the preview is off, the program is stopped, or the tab is not shown.
func (s *state) liveTick() {
	d := s.dbg
	if !s.liveOn() || d.busy {
		return
	}
	period := time.Second / time.Duration(s.liveRate())
	if time.Since(d.liveAt) < period {
		return
	}
	dbg := s.ctl.Debug()
	if dbg == nil {
		return
	}
	d.liveAt = time.Now()
	d.busy = true
	req := s.request()
	req.Live = true
	if d.tab != tabWatch && d.tab != tabVariables {
		req.Want &^= ide.WantWatch // the watches are read live on their own tab and in All only
	}
	wake := s.wake
	go func() {
		var snap ide.Snapshot
		defer func() {
			if r := recover(); r != nil {
				snap = ide.Snapshot{}
			}
			d.deliver(snap)
			wake()
		}()
		snap = dbg.Fetch(context.Background(), req)
	}()
}

// showStop opens the file and marks the line the program stopped on. Without
// a source line the disassembly is shown at PC. A stop shown for a disk drive
// marks the drive's line in the drive's colour and, in a file that is open,
// the computer's line with a hollow arrow.
func (s *state) showStop(st *debugger.Stop) {
	if st == nil {
		return
	}
	s.raiseForStop(st)
	if st.HasLine && s.showSource(st.File, st.Line) {
		s.setExec(st.File, st.Line, st.HasDrive)
	} else {
		s.clearExec()
		s.inlineHide()
		s.dbg.tab = tabDisasm
		s.dbg.hidden = false
	}
	if st.HasDrive && st.HasHostLine {
		s.setExecHost(st.HostFile, st.HostLine)
	}
}

// showSource opens a project file at a 1-based line. It reports whether the
// file could be shown.
func (s *state) showSource(file string, line int) bool {
	if s.ws.Project == nil {
		return false
	}
	if s.jump(problems.Problem{File: file, Line: line}) {
		return true
	}
	if abs, err := s.ws.Project.Resolve(file); err == nil {
		if _, err := os.Stat(abs); err != nil {
			// The map is older than the file system: say what to do.
			s.status = s.tr.TF("status_stop_file_gone", map[string]any{"Name": file})
		}
	}
	return false
}

// debugFollow makes the address maps name a renamed file or folder by its new
// path, so stops, breakpoints and the panels keep working until the next
// build.
func (s *state) debugFollow(from, to string) {
	if s.ws.Project == nil {
		return
	}
	rf, ok1 := s.ws.Project.Rel(from)
	rt, ok2 := s.ws.Project.Rel(to)
	if !ok1 || !ok2 || rf == "" || rt == "" {
		return
	}
	s.ctl.RenameDebugFile(rf, rt)
	if s.infoOverride != nil {
		s.infoOverride.RenameFile(rf, rt)
	}
}

// setExec marks the stop line in the document of file; drive says that it is
// a disk drive's position.
func (s *state) setExec(file string, line int, drive bool) {
	// The values of the previous stop stay until the new ones replace them (no
	// flicker while stepping), unless the stop is in another file.
	defer func() {
		if s.execDoc == nil || s.inl.segsOD != s.execDoc {
			s.inlineHide()
		}
	}()
	s.clearExec()
	if s.ws.Project == nil {
		return
	}
	abs, err := s.ws.Project.Resolve(file)
	if err != nil {
		return
	}
	od, err := s.openFile(abs)
	if err != nil {
		return
	}
	od.ed.Exec, od.ed.ExecDrive = line, drive
	s.execDoc = od
	// A view of the file with the stop line inside a fold opens the fold.
	od.ed.RevealLine(line - 1)
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od {
				t.ed.RevealLine(line - 1)
			}
		}
	}
}

// setExecHost marks the computer's line while a drive is the target, when
// its file is open; no file is opened for it.
func (s *state) setExecHost(file string, line int) {
	for _, od := range s.docs {
		if s.relPath(od) == file {
			od.ed.ExecHost = line
			s.execHostDoc = od
			return
		}
	}
}

func (s *state) clearExec() {
	if s.execDoc != nil {
		s.execDoc.ed.Exec, s.execDoc.ed.ExecDrive, s.execDoc.ed.ExecNote = 0, false, ""
		s.execDoc = nil
	}
	if s.execHostDoc != nil {
		s.execHostDoc.ed.ExecHost = 0
		s.execHostDoc = nil
	}
}

// sourceText returns the text of a line of a file that is open in the
// editor, trimmed; "" when it is not open.
func (s *state) sourceText(file string, line int) string {
	for _, od := range s.docs {
		if s.relPath(od) != file || line < 1 || line > od.doc.Buf.Lines() {
			continue
		}
		return strings.TrimSpace(string(od.doc.Buf.Line(line-1, nil)))
	}
	return ""
}

// stopText describes a stop for the registers pane.
func (s *state) stopText(st *debugger.Stop) string {
	return s.reasonText(st.Reason)
}

func (s *state) reasonText(r debugger.Reason) string {
	switch r {
	case debugger.ReasonPause:
		return s.tr.T("dbg_reason_pause")
	case debugger.ReasonBreakpoint:
		return s.tr.T("dbg_reason_breakpoint")
	case debugger.ReasonWatchpoint:
		return s.tr.T("dbg_reason_watchpoint")
	case debugger.ReasonStep:
		return s.tr.T("dbg_reason_step")
	case debugger.ReasonRunTo:
		return s.tr.T("dbg_reason_runto")
	case debugger.ReasonBRK:
		return s.tr.T("dbg_reason_brk")
	case debugger.ReasonIRQ:
		return s.tr.T("dbg_reason_irq")
	case debugger.ReasonNMI:
		return s.tr.T("dbg_reason_nmi")
	case debugger.ReasonJAM:
		return s.tr.T("dbg_reason_jam")
	case debugger.ReasonRaster:
		return s.tr.T("dbg_reason_raster")
	case debugger.ReasonBasicLine:
		return s.tr.T("dbg_reason_basicline")
	case debugger.ReasonBasicError:
		return s.tr.T("dbg_reason_basicerror")
	case debugger.ReasonStart:
		return s.tr.T("dbg_reason_start")
	case debugger.ReasonBasicVar:
		return s.tr.T("dbg_reason_basicvar")
	case debugger.ReasonRewind:
		return s.tr.T("dbg_reason_rewind")
	}
	return s.tr.T("dbg_reason_other")
}

// describeDebug is the status bar text of a debug session.
func (s *state) describeDebug(ds ide.DebugStatus) string {
	if m := s.measureText(ds, false); m != "" {
		return m
	}
	switch ds.State {
	case debugger.Running:
		return s.tr.T("status_debug_running")
	case debugger.Stopped:
		st := ds.Stop
		if st == nil {
			return s.tr.T("status_debug_stopped_plain")
		}
		where := ""
		if st.HasLine {
			where = " " + st.File + ":" + strconv.Itoa(st.Line)
		}
		if st.Reason == debugger.ReasonBasicError {
			return s.tr.TF("status_debug_basic_error", map[string]any{"Text": st.BasicText, "Line": st.BasicLine})
		}
		// The keys of Continue and the steps are in the toolbar's tooltips
		// and the Debug menu, not in this message.
		m := map[string]any{"Reason": s.reasonText(st.Reason), "PC": hex4(st.PC), "Where": where + s.deltaText(ds)}
		if st.HasDrive {
			// The line is the drive's, and so is the PC shown with it.
			m["PC"], m["Unit"] = hex4(st.Drive.PC), debugger.DriveUnit(st.Space)
			return s.tr.TF("status_debug_stopped_drive", m)
		}
		return s.tr.TF("status_debug_stopped", m)
	}
	return s.tr.T("status_vice_exited")
}

func hex4(v uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>12], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

// captureView keeps the Heat map and Graphics settings of the dock that is
// about to go, for the next one and for the saved session.
func (s *state) captureView() {
	if s.dbg != nil {
		v := s.dbg.hg.export()
		s.view = &v
	}
	if p := s.exportPanels(); p != nil {
		v := ide.DebugViewState{}
		if s.view != nil {
			v = *s.view
		}
		v.Panels = p
		s.view = &v
	}
}

// raiseForStop brings the window to the front when the program stopped at a
// breakpoint, a watchpoint or an error (setting raise_on_stop, on by
// default): the emulator has the keyboard at that moment. Steps, pauses and
// the start stop do not raise: the user is in the IDE already.
func (s *state) raiseForStop(st *debugger.Stop) {
	if s.raiseWindow == nil {
		return
	}
	switch st.Reason {
	case debugger.ReasonBreakpoint, debugger.ReasonWatchpoint, debugger.ReasonBRK, debugger.ReasonJAM, debugger.ReasonBasicError:
	default:
		return
	}
	if s.userSettings().Debug.RaiseOnStop {
		s.raiseWindow()
	}
}
